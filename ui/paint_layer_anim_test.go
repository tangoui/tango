package ui

import (
	"bytes"
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

func TestAnimLayerPromotesAfterTwoFrames(t *testing.T) {
	alpha := NewSignal(float32(1))
	var id ID
	paints := 0
	r := NewRunner(func(c *Context) {
		box := Column(c, func() {
			child := Div(c, layout.Size(24, 24))
			child.n.paint = func(l *paint.List, rect geom.Rect) {
				paints++
				l.Fill(rect, geom.Radii{}, color.NRGBA{G: 75, A: 255})
			}
			child.n.paintKey, child.n.translationInvariantPaint = true, true
		}, layout.Size(50, 50)).Opacity(alpha.Get(c))
		id = box.ID()
	}, RunnerOptions{Renderer: &flattenedTestLayerRenderer{cpu: paint.NewCPU()}})
	defer r.Close()
	r.Attach(&damageWin{size: geom.Size{W: 100, H: 100}, scale: 1})
	frame := func(a float32) {
		t.Helper()
		alpha.Set(a)
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range []float32{1, .9, .8} {
		frame(a)
	}
	if layers := r.layers(); len(layers) != 1 || layers[0].ID != id {
		t.Fatalf("opacity did not promote after two changes: %+v", layers)
	}
	paints = 0
	frame(.7)
	if paints != 0 {
		t.Fatalf("promoted subtree painted %d times on an opacity-only frame", paints)
	}
	for range 30 {
		frame(.7)
	}
	if layers := r.layers(); len(layers) != 0 {
		t.Fatalf("idle animation remained promoted: %+v", layers)
	}
}

func TestAnimLayerFlattenMatchesLegacy(t *testing.T) {
	for _, mode := range []string{"opacity", "translate", "scale", "shadow"} {
		t.Run(mode, func(t *testing.T) {
			at := NewSignal(float32(0))
			renderer := &flattenedTestLayerRenderer{cpu: paint.NewCPU()}
			r := NewRunner(func(c *Context) {
				box := Column(c, func() {
					Div(c, layout.Size(18, 18)).Bg(color.NRGBA{R: 170, B: 100, A: 255})
				}, layout.Size(40, 40)).Bg(color.NRGBA{R: 50, G: 70, A: 255})
				x := at.Get(c)
				switch mode {
				case "opacity":
					box.Opacity(1 - x/10)
				case "translate":
					box.Transform(geom.Translate(x, 0))
				case "scale":
					box.Transform(geom.Scale(1+x/10, 1+x/10))
				case "shadow":
					box.Transform(geom.Translate(x, 0))
					box.Shadow([]paint.Shadow{{X: 5, Blur: 4, Color: color.NRGBA{A: 100}}})
				}
			}, RunnerOptions{Renderer: renderer})
			defer r.Close()
			size := geom.Size{W: 100, H: 100}
			r.Attach(&damageWin{size: size, scale: 1})
			for _, value := range []float32{0, 1, 2, 3} {
				at.Set(value)
				if err := r.Frame(); err != nil {
					t.Fatal(err)
				}
				ref := paint.NewCPU()
				if err := ref.Render(&r.list, size, 1); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(renderer.cpu.Image().Pix, ref.Image().Pix) {
					t.Fatalf("frame %g differs from legacy", value)
				}
			}
			want := 0
			if mode == "opacity" || mode == "translate" {
				want = 1
			}
			if n := len(r.layers()); n != want {
				t.Fatalf("got %d layers, want %d", n, want)
			}
		})
	}
}
