package ui

import (
	"bytes"
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

func assertCPUScrollPixels(t *testing.T, r *Runner, wantLayer bool) {
	t.Helper()
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	ref := paint.NewCPU()
	if err := ref.Render(&r.list, r.renderSize, r.renderScale); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ref.Image().Pix, r.cpu.Image().Pix) {
		for y := range ref.Image().Rect.Dy() {
			for x := range ref.Image().Rect.Dx() {
				if r.cpu.Image().RGBAAt(x, y) != ref.Image().RGBAAt(x, y) {
					t.Fatalf("pixel (%d,%d): got %v, want %v", x, y, r.cpu.Image().RGBAAt(x, y), ref.Image().RGBAAt(x, y))
				}
			}
		}
	}
	found := false
	for _, op := range r.renderList().Ops {
		if layer, ok := op.(paint.PushLayer); ok && layer.Kind == paint.LayerScroll {
			found = true
		}
	}
	if found != wantLayer {
		t.Fatalf("retained scroll layer=%v, want %v", found, wantLayer)
	}
}

func TestCPUScrollLayerStreamAppend(t *testing.T) {
	rows := NewSignal(10)
	var box *ScrollBox
	r := NewRunner(func(c *Context) {
		box = Scroll(c, func() {
			for row := range rows.Get(c) {
				b := Div(c, layout.Size(100, 20), layout.Shrink(0))
				if b.Hovered() {
					b.Bg(color.NRGBA{R: 230, A: 255})
				} else {
					b.Bg(color.NRGBA{G: uint8(row * 16), A: 160})
				}
			}
		}, layout.Size(110, 80))
		box.Bg(color.NRGBA{A: 255})
	}, RunnerOptions{NoAnimations: true})
	defer r.Close()
	r.Attach(&damageWin{size: geom.Size{W: 150, H: 120}, scale: 1})
	assertCPUScrollPixels(t, r, true)
	box.ScrollTo(0, 120)
	assertCPUScrollPixels(t, r, true)
	rows.Set(11)
	box.ScrollTo(0, 1000)
	r.HandleEvent(input.Pointer{Kind: input.Move, Pos: geom.Pt(10, 30)})
	assertCPUScrollPixels(t, r, true)
	box.ScrollTo(0, 100)
	assertCPUScrollPixels(t, r, true)
}

func TestCPUScrollLayerRebuildOnScaleThemeBg(t *testing.T) {
	gradient := NewSignal(false)
	var box *ScrollBox
	r := NewRunner(func(c *Context) {
		box = Scroll(c, func() {
			for row := range 30 {
				Div(c, layout.Size(100, 20), layout.Shrink(0)).Bg(color.NRGBA{B: uint8(row * 16), A: 130})
			}
		}, layout.Size(110, 80))
		if gradient.Get(c) {
			box.n.paint = func(l *paint.List, rect geom.Rect) {
				l.LinearStops(rect, geom.Radii{}, rect.Min(), geom.Pt(rect.Right(), rect.Bottom()), paint.Stop{Offset: 0, Color: color.NRGBA{R: 100, A: 255}}, paint.Stop{Offset: 1, Color: color.NRGBA{B: 100, A: 255}})
			}
		} else {
			box.Bg(color.NRGBA{A: 255})
		}
	}, RunnerOptions{NoAnimations: true})
	defer r.Close()
	win := &damageWin{size: geom.Size{W: 150, H: 120}, scale: 1}
	r.Attach(win)
	assertCPUScrollPixels(t, r, true)
	box.ScrollTo(0, 7)
	assertCPUScrollPixels(t, r, true)
	win.scale = 2
	assertCPUScrollPixels(t, r, true)
	box.ScrollTo(0, 14)
	assertCPUScrollPixels(t, r, true)
	r.SetTheme(theme.AntDesign(theme.Dark()))
	assertCPUScrollPixels(t, r, true)
	box.ScrollTo(0, 21)
	assertCPUScrollPixels(t, r, true)
	gradient.Set(true)
	assertCPUScrollPixels(t, r, false)
	box.ScrollTo(0, 28)
	assertCPUScrollPixels(t, r, false)
	gradient.Set(false)
	assertCPUScrollPixels(t, r, true)
	box.ScrollTo(0, 35)
	assertCPUScrollPixels(t, r, true)
}
