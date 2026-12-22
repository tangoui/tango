package arco

import (
	"encoding/json"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/paint"
)

func iconCatalog(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile("testdata/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Outline, Fill, Color []string
		Slugs                map[string]string
	}
	if err := json.Unmarshal(data, &catalog); err != nil {
		t.Fatal(err)
	}
	if len(catalog.Outline) != 240 || len(catalog.Fill) != 33 || len(catalog.Color) != 4 {
		t.Fatalf("unexpected upstream catalog sizes: %d outline, %d fill, %d color",
			len(catalog.Outline), len(catalog.Fill), len(catalog.Color))
	}
	expected := make(map[string]string, 273)
	for _, name := range append(catalog.Outline, catalog.Fill...) {
		slug := catalog.Slugs[name]
		if slug == "" || expected["arco:"+slug] != "" {
			t.Fatalf("invalid catalog name %s", name)
		}
		expected["arco:"+slug] = name
	}
	return expected
}

func TestArcoIconsComplete(t *testing.T) {
	expected := iconCatalog(t)
	for _, glyph := range All() {
		if glyph == nil || expected[glyph.Name] == "" || len(glyph.Parts) == 0 {
			t.Fatalf("missing, duplicate, or unexpected icon %+v", glyph)
		}
		delete(expected, glyph.Name)
		if glyph.Box != [4]float32{0, 0, 48, 48} {
			t.Errorf("%s box %v, want 48 × 48", glyph.Name, glyph.Box)
		}
		for _, part := range glyph.Parts {
			if part.D == "" || part.Stroke {
				t.Errorf("%s has an empty or live stroke part", glyph.Name)
			}
		}
	}
	if len(expected) != 0 {
		t.Fatalf("missing upstream icons %v", expected)
	}
}

func TestArcoIconStrokeOutlined(t *testing.T) {
	files, err := filepath.Glob("testdata/*.png")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 20 {
		t.Fatalf("%d stroke fixtures, want 20", len(files))
	}
	expected := iconCatalog(t)
	byComponent := make(map[string]*icon.Icon, len(expected))
	for _, glyph := range All() {
		byComponent[expected[glyph.Name]] = glyph
	}
	for _, fixture := range files {
		name := strings.TrimSuffix(filepath.Base(fixture), ".png")
		t.Run(name, func(t *testing.T) {
			glyph := byComponent[name]
			if glyph == nil {
				t.Fatal("missing generated icon")
			}
			f, err := os.Open(fixture)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			want, err := png.Decode(f)
			if err != nil {
				t.Fatal(err)
			}

			var list paint.List
			icon.Draw(&list, glyph, geom.Rect{W: 48, H: 48}, color.NRGBA{A: 255}, 0)
			cpu := paint.NewCPU()
			if err := cpu.Render(&list, geom.Size{W: 48, H: 48}, 3); err != nil {
				t.Fatal(err)
			}
			got := cpu.Image()
			if got.Bounds() != want.Bounds() {
				t.Fatalf("raster bounds %v / %v", got.Bounds(), want.Bounds())
			}
			var covered, difference float64
			for y := range want.Bounds().Dy() {
				for x := range want.Bounds().Dx() {
					_, _, _, a := want.At(x, y).RGBA()
					_, _, _, b := got.At(x, y).RGBA()
					covered += float64(a)
					difference += math.Abs(float64(a) - float64(b))
				}
			}
			if covered == 0 {
				t.Fatal("empty reference raster")
			}
			errorRatio := difference / covered
			t.Logf("outline coverage error %.2f%%", 100*errorRatio)
			if errorRatio > .04 {
				t.Errorf("outline coverage error %.2f%% exceeds 4%%", 100*errorRatio)
			}

			var wider paint.List
			icon.DrawWith(&wider, glyph, geom.Rect{W: 48, H: 48}, color.NRGBA{A: 255}, icon.DrawOpts{StrokeWidth: 6})
			overridden := paint.NewCPU()
			if err := overridden.Render(&wider, geom.Size{W: 48, H: 48}, 3); err != nil {
				t.Fatal(err)
			}
			for y := range got.Bounds().Dy() {
				for x := range got.Bounds().Dx() {
					if got.At(x, y) != overridden.Image().At(x, y) {
						t.Fatal("stroke width override changed a filled outline")
					}
				}
			}
		})
	}
}
