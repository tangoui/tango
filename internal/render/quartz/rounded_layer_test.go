package quartz

import (
	"bytes"
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

func TestRoundedScrollViewportLayer(t *testing.T) {
	s := newScene(planGlyphs{})
	ref := paint.NewCPU()
	view := geom.R(0, 0, 96, 80)
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, radius := range []float32{4, 8, 12} {
			for _, dy := range []float32{0, 8, 17, 4} {
				l := paint.List{Background: color.NRGBA{R: 40, A: 255}}
				l.Clip(view, geom.Rad(radius))
				l.PushLayer(paint.PushLayer{ID: 1, Opacity: 1, Viewport: view, Offset: geom.Pt(0, -dy/scale), Clear: l.Background})
				for i := range 10 {
					l.Fill(geom.R(0, float32(i*16), 96, 16), geom.Radii{}, color.NRGBA{R: uint8(i * 33), B: 180, A: 255})
				}
				l.Add(paint.Damage{})
				l.PopLayer()
				l.Pop()
				var flat paint.List
				paint.FlattenLayers(&flat, &l, nil)
				if err := s.plan(&l, view.Size(), scale); err != nil {
					t.Fatal(err)
				}
				if err := ref.Render(&flat, view.Size(), scale); err != nil {
					t.Fatal(err)
				}
				if len(s.items) != 1 || !bytes.Equal(s.items[0].image.Pix, ref.Image().Pix) {
					t.Fatalf("scale=%g radius=%g dy=%g: rounded patch differs from flat", scale, radius, dy)
				}
			}
		}
	}
}
