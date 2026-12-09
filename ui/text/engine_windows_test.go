//go:build windows && amd64

package text

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/color"
	"os"
	"runtime"
	"testing"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

func TestDirectWriteParsesOnlySelectedFace(t *testing.T) {
	engine := openDirectWrite()
	if engine == nil {
		t.Skip("DirectWrite unavailable")
	}
	family := &family{load: func() []*Face { return engine.load("Segoe UI") }}
	family.ensure()
	if len(family.faces) < 2 {
		t.Skip("requires multiple Segoe UI faces")
	}
	face, _ := family.pick(Regular, false)
	if face == nil || !face.hasRune('A') || !face.SystemRasterized() {
		t.Fatal("selected face could not shape and rasterize")
	}
	for _, other := range family.faces {
		if other != face && other.face != nil {
			t.Errorf("unselected face was parsed: weight=%d italic=%v", other.Weight, other.Italic)
		}
	}
}

func TestDirectWriteSkipsMissingFallbackBeforeParsing(t *testing.T) {
	engine := openDirectWrite()
	if engine == nil {
		t.Skip("DirectWrite unavailable")
	}
	segoe := &family{load: func() []*Face { return engine.load("Segoe UI") }}
	arial := &family{load: func() []*Face { return engine.load("Arial") }}
	segoe.ensure()
	arial.ensure()
	if len(segoe.faces) == 0 || len(arial.faces) == 0 {
		t.Skip("requires Segoe UI and Arial")
	}
	probe := &family{load: func() []*Face { return engine.load("Arial") }}
	if f, _ := probe.pick(Regular, false); f == nil || f.HasRune('中') {
		t.Skip("requires Arial without the test's CJK rune")
	}
	yahei := &family{load: func() []*Face { return engine.load("Microsoft YaHei") }}
	if f, _ := yahei.pick(Regular, false); f == nil || !f.HasRune('中') {
		t.Skip("requires Microsoft YaHei with CJK coverage")
	}
	fm := fontmap{chain: []*family{segoe, arial, yahei}, w: Regular, preferred: 3}
	if _, fam := fm.resolve('A'); fam != segoe {
		t.Fatal("Segoe UI did not resolve Latin text")
	}
	if _, fam := fm.resolve('中'); fam != yahei {
		t.Fatal("Microsoft YaHei did not resolve CJK text")
	}
	for _, f := range arial.faces {
		if f.face != nil {
			t.Errorf("missing fallback parsed: weight=%d italic=%v", f.Weight, f.Italic)
		}
	}
}

func TestDirectWriteSharesFontTables(t *testing.T) {
	e := openDirectWrite()
	if e == nil {
		t.Skip("DirectWrite unavailable")
	}
	fam := &family{load: func() []*Face { return e.load("Microsoft YaHei") }}
	f, _ := fam.pick(Regular, false)
	if f == nil {
		t.Skip("requires Microsoft YaHei")
	}
	raster := f.ras.(*dwRaster)
	path, ok := dwFacePath(raster.face)
	index := int(uint32(comCall(raster.face, vtFaceGetIndex)))
	if !ok {
		t.Fatal("could not find Microsoft YaHei file")
	}
	a := f.gt()
	engine := e.(*dwEngine)
	b, err := engine.fontData(dwFontKey{path, index}).goText()
	runtime.KeepAlive(f)
	if err != nil {
		t.Fatal(err)
	}
	if a == b || a.Font != b.Font {
		t.Fatal("matching file and index must share font tables and keep independent shaping faces")
	}
	a.SetPpem(12, 16)
	if x, y := b.Ppem(); x != 0 || y != 0 {
		t.Fatalf("second face inherited ppem from the first: %d,%d", x, y)
	}
	t.Run("distinct TTC index", func(t *testing.T) {
		otherIndex := 0
		if index == 0 {
			otherIndex = 1
		}
		other, err := engine.fontData(dwFontKey{path, otherIndex}).goText()
		if os.IsNotExist(err) {
			t.Skip("requires a collection with multiple faces")
		}
		if err != nil {
			t.Fatal(err)
		}
		if other.Font == a.Font {
			t.Fatal("different TTC indices shared the same font tables")
		}
	})
}

func TestDirectWritePixels(t *testing.T) {
	e := openDirectWrite()
	if e == nil {
		t.Skip("DirectWrite unavailable")
	}
	withEngine(t, true)
	clearCache()
	t.Cleanup(clearCache)
	got := directWritePixels(t, Shape)
	clearCache()
	ref := registry{engineOn: true, engImpl: uncachedDirectWrite{sysEngine: e, t: t}, engOpened: true}
	want := directWritePixels(t, func(s string, st Style, opt Options) *Layout {
		st = st.norm()
		chain, preferred := ref.chainFor(st)
		mu.Lock()
		defer mu.Unlock()
		return layoutRuns(s, []runStyle{{st: st, chain: chain, preferred: preferred, lang: resolveLang(st)}}, nil, nil, opt)
	})
	if got.Rect != want.Rect || !bytes.Equal(got.Pix, want.Pix) {
		t.Fatalf("DirectWrite pixels changed: got %x, want %x", sha256.Sum256(got.Pix), sha256.Sum256(want.Pix))
	}
	t.Logf("DirectWrite pixels SHA256: %x", sha256.Sum256(got.Pix))
}

// Use the same installed fonts with the legacy order and an independent
// parse per face, so the reference holds across OS font updates.
type uncachedDirectWrite struct {
	sysEngine
	t *testing.T
}

func (e uncachedDirectWrite) load(name string) []*Face {
	faces := e.sysEngine.load(name)
	for _, f := range faces {
		f.mightCover = nil
		build := f.build
		f.build = func() (*font.Face, glyphEngine, func(uint32) *paint.Path) {
			if gt, raster, _ := build(); gt != nil {
				r := raster.(*dwRaster)
				path, ok := dwFacePath(r.face)
				index := int(uint32(comCall(r.face, vtFaceGetIndex)))
				if !ok {
					e.t.Fatal("could not find reference font file")
				}
				return parseDirectWriteReference(e.t, path, index), r, nil
			}
			return nil, nil, nil
		}
	}
	return faces
}

func parseDirectWriteReference(t *testing.T, path string, index int) *font.Face {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	lds, err := ot.NewLoaders(f)
	if err != nil {
		t.Fatal(err)
	}
	fn, err := font.NewFont(lds[index])
	if err != nil {
		t.Fatal(err)
	}
	return font.NewFace(fn)
}

func directWritePixels(t *testing.T, shape func(string, Style, Options) *Layout) *image.RGBA {
	t.Helper()
	var list paint.List
	y := float32(4)
	for _, family := range fontMemoryFamilies {
		for _, weight := range fontMemoryWeights {
			for _, size := range fontMemorySizes {
				for _, italic := range []bool{false, true} {
					l := shape("GoOffice 中文表格样式 ✓ → © 😀 \U0010FFFF", Style{FontFamily: family.stack, Weight: weight, Size: size, Italic: italic}, Options{NoWrap: true})
					list.Glyphs(geom.Point{X: 5.25, Y: y}, l.Glyphs, color.NRGBA{A: 255})
					y += l.Height + 4
				}
			}
		}
	}
	cpu := paint.NewCPU()
	if err := cpu.Render(&list, geom.Size{W: 400, H: y}, 1); err != nil {
		t.Fatal(err)
	}
	img := cpu.Image()
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 {
			return img
		}
	}
	t.Fatal("rendered no glyph pixels")
	return nil
}
