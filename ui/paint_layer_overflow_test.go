package ui

import (
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

func TestScrollLayerRequiresScrollableContent(t *testing.T) {
	rows := NewSignal(2)
	r := NewRunner(func(c *Context) {
		Scroll(c, func() {
			for range rows.Get(c) {
				Div(c, layout.H(20), layout.Shrink(0)).Bg(color.NRGBA{G: 90, A: 255})
			}
		}, layout.H(60)).Bg(color.NRGBA{A: 255})
	}, RunnerOptions{Renderer: paint.NewCPU()})
	t.Cleanup(r.Close)
	r.Attach(&damageWin{size: geom.Size{W: 160, H: 120}, scale: 1})
	for _, sample := range []struct {
		rows, layers int
	}{{2, 0}, {20, 1}, {2, 0}} {
		rows.Set(sample.rows)
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
		if got := len(r.layers()); got != sample.layers {
			t.Fatalf("%d rows produced %d scroll layers, want %d", sample.rows, got, sample.layers)
		}
	}
}
