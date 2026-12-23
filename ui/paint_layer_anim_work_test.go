package ui

import (
	"bytes"
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

func TestAnimationLayerScanVisitsCandidatesOnly(t *testing.T) {
	for _, count := range []int{100, 1000} {
		alpha := NewSignal(float32(.5))
		d := NewDriver(func(c *Context) {
			Column(c, func() {
				for range count {
					Div(c, layout.Size(4, 1)).Bg(color.NRGBA{A: 255})
				}
				Scope(c, "fade", func() {
					Div(c, layout.Size(40, 20)).Bg(color.NRGBA{G: 200, A: 255}).Opacity(alpha.Get(c))
				})
			})
		}, DriverOptions{Width: 80, Height: float32(count + 30)})
		for _, value := range []float32{.5, .6, .7, 1, 1, .5} {
			alpha.Set(value)
			image := d.Frame()
			if d.r.animationRecordsVisited > 1 {
				t.Errorf("%d unrelated nodes, examined %d animation records", count, d.r.animationRecordsVisited)
			}
			// Replaying the absolute list proves that allowing a retained
			// animation candidate to be rediscovered did not change pixels.
			ref := paint.NewCPU()
			if err := ref.Render(&d.r.list, d.r.renderSize, d.r.renderScale); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(image.Pix, ref.Image().Pix) {
				t.Fatalf("%d unrelated nodes, opacity %v differed from absolute replay", count, value)
			}
		}
		d.Runner().Close()
	}
}
