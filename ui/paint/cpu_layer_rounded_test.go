package paint

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func TestRoundedLayerCopiesInterior(t *testing.T) {
	cpu, ref := NewCPU(), NewCPU()
	view := geom.R(0, 0, 96, 80)
	for _, y := range []float32{0, 5, 9, 2} {
		l := List{Background: color.NRGBA{R: 32, A: 255}}
		l.Clip(view, geom.Rad(8))
		l.PushLayer(PushLayer{ID: 1, Viewport: view, Offset: geom.Pt(0, -y), Opacity: 1, Clear: l.Background})
		l.Fill(geom.R(0, 0, 96, 100), geom.Radii{}, color.NRGBA{B: 220, A: 255})
		l.Fill(geom.R(0, 0, 48, 100), geom.Radii{}, color.NRGBA{G: 110, A: 150})
		l.Add(Damage{})
		l.PopLayer()
		l.Pop()
		if _, err := cpu.RenderDamage(&l, view.Size(), 1, []image.Rectangle{image.Rect(0, 0, 96, 80)}); err != nil {
			t.Fatal(err)
		}
		var flat List
		FlattenLayers(&flat, &l, nil)
		if err := ref.Render(&flat, view.Size(), 1); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(cpu.Image().Pix, ref.Image().Pix) {
			t.Fatalf("scroll %g: corner mismatch", y)
		}
		if y != 0 && (!cpu.scrollLayers[1].usable || cpu.repaintPixels >= 96*80) {
			t.Fatalf("scroll %g: interior not retained, repainted %d pixels", y, cpu.repaintPixels)
		}
	}
}
