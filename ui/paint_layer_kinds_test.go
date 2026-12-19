package ui

import (
	"bytes"
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

type scrollOnlyRenderer struct{ flattenedTestLayerRenderer }

func (*scrollOnlyRenderer) SupportsLayerKind(kind paint.LayerKind) bool {
	return kind == paint.LayerScroll
}

func TestRunnerKeepsOnlySupportedLayerKinds(t *testing.T) {
	alpha := NewSignal(float32(1))
	renderer := &scrollOnlyRenderer{flattenedTestLayerRenderer{cpu: paint.NewCPU()}}
	size := geom.Size{W: 120, H: 120}
	r := NewRunner(func(c *Context) {
		Scroll(c, func() {
			for range 20 {
				Div(c, layout.H(20), layout.Shrink(0)).Bg(color.NRGBA{G: 90, A: 255})
			}
		}, layout.H(50)).Bg(color.NRGBA{A: 255})
		Div(c, layout.Size(40, 40)).Bg(color.NRGBA{R: 200, A: 255}).Opacity(alpha.Get(c))
	}, RunnerOptions{Renderer: renderer})
	defer r.Close()
	r.Attach(&damageWin{size: size, scale: 1})
	for _, a := range []float32{1, .9, .8, .7} {
		alpha.Set(a)
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	if len(r.layers()) != 2 {
		t.Fatalf("expected two eligible layers: %+v", r.layers())
	}
	count := 0
	for _, op := range r.List().Ops {
		if layer, ok := op.(paint.PushLayer); ok {
			if layer.Kind != paint.LayerScroll {
				t.Fatalf("unsupported layer published: %+v", layer)
			}
			count++
		}
	}
	if count != 1 {
		t.Fatalf("got %d retained layers", count)
	}
	ref := paint.NewCPU()
	if err := ref.Render(&r.list, size, 1); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ref.Image().Pix, renderer.cpu.Image().Pix) {
		t.Fatal("pixels differ")
	}
}
