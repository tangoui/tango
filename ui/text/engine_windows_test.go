//go:build windows && amd64

package text

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"os"
	"runtime"
	"testing"

	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/tangoui/tango/internal/gotext/font"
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

// directWritePixelReference enables the pixel comparison against the
// independent-parse reference. It is opt-in: on GitHub's Windows Server
// runner the reference itself differs from the released v0.8.0 output by
// one fallback glyph (the shipped code matches v0.8.0 there), so it is not a
// valid oracle on every font set. Run it on a known host, e.g. via xtest.
var directWritePixelReference = flag.Bool("directwrite-pixel-reference", false, "compare DirectWrite pixels with the independent-parse reference")

// DirectWrite writes results through pointers into the caller's frame, so a
// call that grows the goroutine stack must not move them. Fresh goroutines
// load a family from many stack depths to make some call do that.
func TestDirectWriteLoadSurvivesStackGrowth(t *testing.T) {
	e, _ := openDirectWrite().(*dwEngine)
	if e == nil {
		t.Skip("DirectWrite unavailable")
	}
	want := len(e.load("Segoe UI"))
	if want == 0 {
		t.Skip("requires Segoe UI")
	}
	for depth := range 256 {
		done := make(chan int)
		go func() { done <- loadAtDepth(e, depth) }()
		if got := <-done; got != want {
			t.Fatalf("depth %d loaded %d faces, want %d", depth, got, want)
		}
	}
}

//go:noinline
func loadAtDepth(e *dwEngine, depth int) int {
	if depth == 0 {
		return len(e.load("Segoe UI"))
	}
	return loadAtDepth(e, depth-1)
}

func TestDirectWritePixels(t *testing.T) {
	if !*directWritePixelReference {
		t.Skip("set -directwrite-pixel-reference")
	}
	e := openDirectWrite()
	if e == nil {
		t.Skip("DirectWrite unavailable")
	}
	withEngine(t, true)
	clearCache()
	t.Cleanup(clearCache)
	got := fontPixels(t, Shape)
	clearCache()
	ref := registry{engineOn: true, engImpl: uncachedDirectWrite{sysEngine: e, t: t}, engOpened: true}
	refShape := func(s string, st Style, opt Options) *Layout {
		st = st.norm()
		chain, preferred := ref.chainFor(st)
		mu.Lock()
		defer mu.Unlock()
		return layoutRuns(s, []runStyle{{st: st, chain: chain, preferred: preferred, lang: resolveLang(st)}}, nil, nil, opt)
	}
	want := fontPixels(t, refShape)
	if got.Rect != want.Rect || !bytes.Equal(got.Pix, want.Pix) {
		if got.Rect == want.Rect {
			diff := 0
			for i := range got.Pix {
				if got.Pix[i] != want.Pix[i] {
					if diff == 0 {
						px := i / 4
						t.Logf("first differing pixel at x=%d y=%d", px%got.Rect.Dx(), px/got.Rect.Dx())
					}
					diff++
				}
			}
			t.Logf("%d differing bytes of %d", diff, len(got.Pix))
		} else {
			t.Logf("rect %v vs %v", got.Rect, want.Rect)
		}
		// Render first so faces record native raster failures, then list.
		clearCache()
		fontPixels(t, Shape)
		a := fontRowFaces(Shape)
		clearCache()
		fontPixels(t, refShape)
		b := fontRowFaces(refShape)
		shown := 0
		for i := range a {
			if a[i] != b[i] && shown < 6 {
				t.Logf("faces differ:\n  got  %s\n  want %s", a[i], b[i])
				shown++
			}
		}
		if shown == 0 {
			t.Log("faces, glyph IDs and outlines match; the difference is in rasterization")
		}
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
