package ui

import (
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/internal/paintstate"
	"github.com/tangoui/tango/ui/layout"
)

type paintFixedCostWork struct {
	visited, recordsCopied, indexWrites, inheritanceChecks int
}

func TestPreferFullPaintAlternation(t *testing.T) {
	label := NewSignal("first")
	page := func(c *Context) {
		Comp(c, func(c *Context, _ struct{}) {
			Div(c, layout.Size(20, 20)).Bg(color.NRGBA{R: 80, A: 255})
		}, struct{}{})
		Comp(c, buildAlternatingPaintLabels, label)
	}
	makeRig := func() *damageRig {
		g := newDamageRig(t, page, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
		t.Cleanup(g.r.Close)
		g.frame(t)
		return g
	}
	adaptive, reference := makeRig(), makeRig()
	setLabel := func(frame int) {
		if frame%2 == 0 {
			label.Set("second")
		} else {
			label.Set("first")
		}
	}
	for frame := range paintReuseWindow {
		setLabel(frame)
		adaptive.frame(t)
		if adaptive.r.c.repaintAll {
			t.Fatalf("warm-up frame %d repainted the whole tree", frame)
		}
	}
	for frame := range 40 {
		setLabel(frame)
		adaptive.frame(t)
		reference.r.Invalidate()
		reference.frame(t)
		got, want := adaptive.r.List().Ops, reference.r.List().Ops
		if len(got) != len(want) {
			t.Fatalf("frame %d emitted %d commands, want %d", frame, len(got), len(want))
		}
		for i := range got {
			if !paintstate.EqualOp(got[i], want[i]) {
				t.Fatalf("frame %d command %d differs from full traversal", frame, i)
			}
		}
		checkPaintFrameMatch(t, frame, adaptive.r, reference.r)
		full := frame%(paintReuseWindow+1) < paintReuseWindow
		if got := adaptive.r.c.repaintAll; got != full {
			t.Fatalf("frame %d repaintAll=%v, want %v", frame, got, full)
		}
		if !full && adaptive.r.c.paintSubtrees.reused == 0 {
			t.Fatalf("probe frame %d had no baseline to reuse", frame)
		}
	}
}

func buildAlternatingPaintLabels(c *Context, label *Signal[string]) {
	value := label.Get(c)
	for range maxFullPaintNodes - 2 {
		Text(c, value).Layout(layout.Size(100, 24))
	}
}

func TestPaintFixedCostIndependentOfShell(t *testing.T) {
	for _, name := range []string{"Tabs", "OTP", "Switch", "Button"} {
		t.Run(name, func(t *testing.T) {
			var results [2]paintFixedCostWork
			for i, shell := range []int{1000, 10000} {
				g, interact := newPaintFixedCostRig(t, name, shell)
				for frame := range 8 {
					interact(frame%2 == 0)
					g.frame(t)
				}
				for frame := range 32 {
					interact(frame%2 == 0)
					g.frame(t)
					s := &g.r.c.paintSubtrees
					results[i].visited += s.visited
					results[i].recordsCopied += s.recordsCopied
					results[i].indexWrites += s.indexWrites
					results[i].inheritanceChecks += s.inheritanceChecks
				}
				t.Logf("shell=%d frames=32 work=%+v", shell, results[i])
				g.r.Close()
			}
			if results[0] != results[1] {
				t.Errorf("paint work grew with the static shell: 1000=%+v 10000=%+v", results[0], results[1])
			}
		})
	}
}

func TestPaintSmallPageVisitsBounded(t *testing.T) {
	for _, target := range []struct{ component, kind, label string }{
		{"Tabs", "tab", "Beta"},
		{"OTP", "otp-cell", "otp-0"},
		{"Switch", "switch", ""},
	} {
		t.Run(target.component, func(t *testing.T) {
			g, _ := newPaintFixedCostRig(t, target.component, 0)
			c := g.r.c
			var rect geom.Rect
			var findTarget func(*node)
			findTarget = func(n *node) {
				if n.kind == target.kind && n.label == target.label {
					rect, _ = c.RectOf(n.id)
					return
				}
				for _, child := range n.kids {
					findTarget(child)
				}
			}
			findTarget(c.root)
			if rect.Empty() {
				t.Fatal("missing hover target")
			}
			g.r.HandleEvent(input.Pointer{Kind: input.Move, Pos: geom.Pt(rect.X+rect.W/2, rect.Y+rect.H/2)})
			g.frame(t)

			marked := 0
			var countMarked func(*node)
			countMarked = func(n *node) {
				if n.paintBranch == c.paintEpoch {
					marked++
				}
				for _, child := range n.kids {
					countMarked(child)
				}
			}
			countMarked(c.root)
			const allowance = 4
			t.Logf("visited=%d marked=%d allowance=%d", c.paintSubtrees.visited, marked, allowance)
			if got := c.paintSubtrees.visited; got > marked+allowance {
				t.Errorf("visited %d nodes, want at most %d dirty nodes and ancestors plus %d", got, marked, allowance)
			}
		})
	}
}

func newPaintFixedCostRig(t *testing.T, component string, shell int) (*damageRig, func(bool)) {
	t.Helper()
	var g *damageRig
	var page func(*Context)
	var interact func(bool)
	switch component {
	case "Tabs":
		active := NewSignal("a")
		items := []TabItem{{Key: "a", Label: "Alpha"}, {Key: "b", Label: "Beta"}, {Key: "c", Label: "Gamma"}}
		page = func(c *Context) {
			Tabs(c, active, items).Show().Panel(func() {
				Text(c, active.Get(c)).Layout(layout.Size(40, 24))
			})
		}
		interact = func(on bool) {
			if on {
				active.Set("b")
			} else {
				active.Set("a")
			}
		}
	case "OTP":
		code := NewSignal("")
		page = func(c *Context) { OTP(c, code, 6) }
		interact = func(on bool) {
			if on {
				code.Set("1")
			} else {
				code.Set("")
			}
		}
	case "Switch":
		on := NewSignal(false)
		page = func(c *Context) { Switch(c, on) }
		interact = func(next bool) { on.Set(next) }
	case "Button":
		var target ID
		page = func(c *Context) { target = Button(c, "Hover").n.id }
		interact = func(on bool) {
			pos := geom.Pt(390, 280)
			if on {
				rect, ok := g.r.c.RectOf(target)
				if !ok || rect.Empty() {
					t.Fatal("missing button rectangle")
				}
				pos = geom.Pt(rect.X+rect.W/2, rect.Y+rect.H/2)
			}
			g.r.HandleEvent(input.Pointer{Kind: input.Move, Pos: pos})
		}
	default:
		t.Fatalf("unknown component %q", component)
	}
	g = newDamageRig(t, func(c *Context) {
		page(c)
		if shell != 0 {
			Comp(c, buildPaintFixedCostShell, shell)
		}
	}, &damageWin{size: geom.Size{W: 400, H: float32(300 + shell*2)}, scale: 1}, RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)
	g.frame(t)
	return g, interact
}

func buildPaintFixedCostShell(c *Context, size int) {
	Column(c, func() {
		for range size {
			Div(c, layout.Size(2, 2)).Bg(color.NRGBA{R: 80, A: 255}).n.paintKey = true
		}
	}).n.paintKey = true
}
