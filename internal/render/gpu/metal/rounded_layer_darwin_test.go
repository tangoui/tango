package metal

import (
	"image/color"
	"math"
	"testing"

	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/internal/render/gpu/internal/gputest"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

func TestRoundedScrollViewportLayer(t *testing.T) {
	dev := newDevice(t)
	ref := newDevice(t)
	r, flat := gpu.NewRenderer(dev), gpu.NewRenderer(ref)
	r.SetVerify(false)
	size := geom.Size{W: 128, H: 104}
	bg := color.NRGBA{R: 17, G: 29, B: 44, A: 255}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, radius := range []float32{4, 8, 12} {
			for _, x := range []float32{0, 32, 1} {
				for _, dy := range []float32{0, 8, 16.5, 4} {
					view := geom.R(x, 0, 96, 80)
					if x == 1 {
						view.W = 95
					}
					l := paint.List{Background: bg}
					l.Clip(view, geom.Rad(radius))
					aligned := float32(math.Round(float64(dy)))
					local := (aligned - dy) / scale
					l.PushLayer(paint.PushLayer{ID: 1, Opacity: 1, Viewport: view, Offset: geom.Pt(0, -aligned/scale), Clear: bg})
					for i := range 10 {
						l.Fill(geom.R(x, float32(i*16)+local, 96, 16), geom.Radii{}, color.NRGBA{R: uint8(i * 33), B: 180, A: 255})
					}
					l.Fill(geom.R(x, local, 48, 160), geom.Radii{}, color.NRGBA{G: 135, A: 140})
					l.PopLayer()
					l.Pop()
					var f paint.List
					paint.FlattenLayers(&f, &l, nil)
					if err := r.Render(&l, size, scale); err != nil {
						t.Fatal(err)
					}
					if r.ResourceStats().RetainedBytes == 0 {
						t.Fatal("rounded layer was flattened")
					}
					if err := flat.Render(&f, size, scale); err != nil {
						t.Fatal(err)
					}
					got, err := dev.ReadPixels()
					if err != nil {
						t.Fatal(err)
					}
					want, err := ref.ReadPixels()
					if err != nil {
						t.Fatal(err)
					}
					if diff := gputest.Compare(got, want, 1); diff.Over > 0 {
						t.Fatalf("scale=%g radius=%g x=%g dy=%g: %+v", scale, radius, x, dy, diff)
					}
				}
			}
		}
	}
}
