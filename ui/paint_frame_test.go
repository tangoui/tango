package ui

import (
	"fmt"
	"testing"
	"time"
	"unsafe"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

type paintFrameInput struct {
	text   *Signal[bool]
	target *ID
	calls  *int
}

// Match the layout fixture's 100-row block. A text edit changes the first
// row's paint without changing its layout constraints.
func buildPaintFrameBlock(c *Context, inputs paintFrameInput) {
	scroll := Scroll(c, nil, layout.Size(640, 400))
	scroll.inline(func() {
		for row := range 100 {
			Key(c, row, func() {
				widget := Row(c, nil, layout.Size(640, 20))
				widget.inline(func() {
					label := "A"
					if row == 0 && inputs.text != nil && inputs.text.Get(c) {
						label = "B"
					}
					text := Text(c, label).Layout(layout.Size(60, 20))
					button := Button(c, "Hover").Layout(layout.Size(80, 20))
					if row == 0 && inputs.target != nil {
						*inputs.target = button.n.id
					}
					count := func(n *node) {
						painter := n.paint
						if label := n.labelPainter(); label != nil {
							painter = label.paint
						}
						n.paint = func(list *paint.List, rect geom.Rect) {
							(*inputs.calls)++
							painter(list, rect)
						}
					}
					count(text.n)
					count(button.n)
				})
			})
		}
	})
}

type paintFrameRig struct {
	r      *Runner
	text   *Signal[bool]
	target ID
	calls  int
}

func newPaintFrameRig(tb testing.TB, size int) *paintFrameRig {
	tb.Helper()
	tb.Setenv("TANGO_LAYOUT_SHADOW", "0")
	tb.Setenv("TANGO_PAINT_SHADOW", "0")
	f := &paintFrameRig{text: NewSignal(false)}
	active := paintFrameInput{f.text, &f.target, &f.calls}
	stable := paintFrameInput{calls: &f.calls}
	f.r = NewRunner(func(c *Context) {
		Comp(c, buildPaintFrameBlock, active)
		for range max(0, (size-1)/301-1) {
			Comp(c, buildPaintFrameBlock, stable)
		}
	}, RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true, Clock: func() time.Time { return time.Unix(1000, 0) }})
	f.r.Attach(&damageWin{size: geom.Size{W: 640, H: 480}, scale: 1})
	tb.Cleanup(f.r.Close)
	if err := f.r.Frame(); err != nil {
		tb.Fatal(err)
	}
	return f
}

func (f *paintFrameRig) step(tb testing.TB, operation string, on bool) [6]int {
	tb.Helper()
	f.calls = 0
	switch operation {
	case "EditText":
		f.text.Set(on)
	case "HoverButton":
		at := geom.Pt(600, 450)
		if on {
			rect, ok := f.r.c.RectOf(f.target)
			if !ok || rect.Empty() {
				tb.Fatalf("missing hover target %v", f.target)
			}
			at = geom.Pt(rect.X+rect.W/2, rect.Y+rect.H/2)
		}
		f.r.HandleEvent(input.Pointer{Kind: input.Move, Pos: at})
	case "ScrollList":
		dy := float32(-40)
		if on {
			dy = 40
		}
		f.r.HandleEvent(input.Scroll{Pos: geom.Pt(120, 120), DY: dy})
	}
	if err := f.r.Frame(); err != nil {
		tb.Fatal(err)
	}
	b := &f.r.paintBuffer
	return [6]int{f.calls, f.r.c.paintSubtrees.visited, b.overwrites, b.splices, b.movedBytes, len(f.r.lastDirty)}
}

func TestPaintFrameWorkIsLocal(t *testing.T) {
	for _, operation := range []string{"EditText", "HoverButton"} {
		t.Run(operation, func(t *testing.T) {
			var want [2]int
			for i, size := range []int{1000, 10000, 100000} {
				f := newPaintFrameRig(t, size)
				sample := f.step(t, operation, true)
				got := [2]int{sample[0], sample[1]}
				t.Logf("size=%d callbacks=%d visits=%d overwrites=%d splices=%d moved=%d damage=%d", size,
					sample[0], sample[1], sample[2], sample[3], sample[4], sample[5])
				if i == 0 {
					want = got
				}
				if got != want || got[0] == 0 {
					t.Errorf("size=%d work %v, expected %v with real paint", size, got, want)
				}
				f.r.Close()
			}
		})
	}
}

func BenchmarkPaintFrame(b *testing.B) {
	for _, operation := range []string{"EditText", "HoverButton", "ScrollList"} {
		for _, size := range []int{1000, 10000, 100000} {
			b.Run(fmt.Sprintf("%s/%d", operation, size), func(b *testing.B) {
				f := newPaintFrameRig(b, size)
				on := true
				var sum [6]int
				for b.Loop() {
					sample := f.step(b, operation, on)
					for i, value := range sample {
						sum[i] += value
					}
					on = !on
				}
				for i, metric := range []string{"callbacks/op", "visits/op", "overwrite/op", "splice/op", "moved-B/op", "damage-rects/op"} {
					b.ReportMetric(float64(sum[i])/float64(b.N), metric)
				}
			})
		}
	}
}

func TestPaintFrameNodeBytes(t *testing.T) {
	t.Logf("node=%d key=%d geometry=%d fp=%d span=%d rect=%d owner=%d op=%d",
		unsafe.Sizeof(node{}), unsafe.Sizeof(node{}.paintKey), unsafe.Sizeof(paintGeometry{}),
		unsafe.Sizeof(fpNode{}), unsafe.Sizeof(paintSubtreeSpan{}),
		unsafe.Sizeof(paintRectEntry{}), unsafe.Sizeof(paintOwnerEntry{}), unsafe.Sizeof(paint.Op(nil)))
}

func TestCulledPaintTailKeepsSemanticRectsCurrent(t *testing.T) {
	show := NewSignal(true)
	lead := NewSignal(float32(200))
	var scroll *ScrollBox
	var label *Label
	g := newDamageRig(t, func(c *Context) {
		Div(c, layout.H(lead.Get(c)))
		if show.Get(c) {
			scroll = Scroll(c, func() {
				Div(c, layout.H(80))
				label = Text(c, "offscreen")
			}, layout.Size(200, 40))
		}
	}, &damageWin{size: geom.Size{W: 240, H: 120}, scale: 1}, RunnerOptions{Renderer: nopRenderer{}})
	t.Cleanup(g.r.Close)
	for range 3 {
		g.frame(t)
	}
	if !g.r.c.paintSubtrees.preserveTail {
		t.Fatal("both frame maps should hold the culled tail")
	}
	id := label.n.id
	before := g.r.c.rects[id]
	scroll.s.off.Y = 20
	g.frame(t)
	if got := g.r.c.rects[id]; got.Y != before.Y-20 {
		t.Fatalf("offscreen scroll changed rect %v to %v, want Y=%v", before, got, before.Y-20)
	}
	lead.Set(240)
	g.frame(t)
	if got := g.r.c.rects[id]; got.Y != before.Y+20 {
		t.Fatalf("layout change left stale rect %v, want Y=%v", got, before.Y+20)
	}
	show.Set(false)
	g.frame(t)
	if _, exists := g.r.c.rects[id]; exists {
		t.Fatal("unmounted offscreen label remained in the semantic rectangle map")
	}
}

func TestNestedScrollTailKeepsOffscreenGeometryWithoutRecording(t *testing.T) {
	value := NewSignal("first")
	var scroll *ScrollBox
	var far, first ID
	g := newDamageRig(t, func(c *Context) {
		scroll = Scroll(c, func() {
			Column(c, func() {
				for i := range 1000 {
					Row(c, func() {
						s := "row"
						if i == 0 {
							s = value.Get(c)
						}
						label := Text(c, s).NoWrap()
						if i == 0 {
							first = label.ID()
						}
						if i == 999 {
							far = label.ID()
						}
					}, layout.H(30), layout.Shrink(0))
				}
			}, layout.Shrink(0))
		}, layout.Size(240, 120))
	}, &damageWin{size: geom.Size{W: 240, H: 120}, scale: 1}, RunnerOptions{Renderer: nopRenderer{}})
	t.Cleanup(g.r.Close)
	g.frame(t)
	g.frame(t)
	prior, ok := g.r.c.RectOf(far)
	if !ok {
		t.Fatal("offscreen geometry missing")
	}
	value.Set("changed")
	g.frame(t)
	if got, ok := g.r.c.RectOf(far); !ok || got != prior {
		t.Fatalf("offscreen geometry changed: %v, want %v", got, prior)
	}
	if got := len(g.r.c.paintSubtrees.rects); got > 100 {
		t.Fatalf("recorded %d rectangles for a local edit", got)
	}
	if _, ok := g.r.c.RectOf(first); !ok {
		t.Fatal("visible geometry missing")
	}
	scroll.s.off.Y = 300
	g.frame(t)
	if got, ok := g.r.c.RectOf(far); !ok || got.Y != prior.Y-300 {
		t.Fatalf("scroll left stale offscreen geometry %v", got)
	}
}
