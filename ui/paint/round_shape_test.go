package paint

import (
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func TestRoundShapeBounds(t *testing.T) {
	source := geom.R(16.25, 16.25, 65.5, 38.5)
	want := geom.R(16, 16, 66, 39)
	ink := color.NRGBA{R: 255, G: 122, B: 61, A: 255}
	cpu := NewCPU()
	const scale = 2
	size := geom.Size{W: 100, H: 80}
	for _, test := range []struct {
		round bool
		rect  geom.Rect
	}{{false, source}, {true, want}} {
		list := &List{RoundShapeBounds: test.round}
		list.Shadows(source, geom.Rad(9), []Shadow{{Y: 6, Blur: 18, Color: ink}})
		list.Fill(source, geom.Rad(9), ink)
		if list.Ops[0].(ShadowRect).Rect != test.rect || list.Ops[1].(FillRect).Rect != test.rect {
			t.Fatalf("round=%v: wrong paint bounds: %v", test.round, list.Ops)
		}
		if err := cpu.Render(list, size, scale); err != nil {
			t.Fatal(err)
		}
		actual := cpu.Image().RGBAAt(100, 32)
		if test.round && actual.R != 255 || !test.round && actual.R == 255 {
			t.Fatalf("round=%v: wrong top-edge pixels: %v", test.round, actual)
		}
	}
}
