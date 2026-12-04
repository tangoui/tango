package paint

import (
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func TestTextStrokePixels(t *testing.T) {
	var list List
	ink := color.NRGBA{R: 255, A: 255}
	stroke := color.NRGBA{B: 255, A: 255}
	list.GlyphsWithStroke(geom.Pt(12, 22), []Glyph{{Src: squareGlyphs{}, Size: 10}}, ink, TextStroke{Width: 3, Color: stroke})

	r := NewCPU()
	if err := r.Render(&list, geom.Size{W: 36, H: 36}, 1); err != nil {
		t.Fatal(err)
	}
	verify := func(x, y int, want color.NRGBA) {
		t.Helper()
		if got := color.NRGBAModel.Convert(r.Image().At(x, y)); got != want {
			t.Errorf("(%d,%d) = %v, want %v", x, y, got, want)
		}
	}
	verify(16, 16, ink)
	verify(10, 16, stroke)
	verify(16, 10, stroke)
	verify(23, 16, stroke)
	verify(16, 23, stroke)
	verify(6, 16, color.NRGBA{})
}
