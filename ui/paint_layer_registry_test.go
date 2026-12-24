package ui

import (
	"bytes"
	"image/color"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/internal/paintstate"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

func TestScrollLayerReusesAuditedLabelPainter(t *testing.T) {
	r := NewRunner(func(c *Context) {
		box := Scroll(c, func() {
			for range 25 {
				Text(c, "Label").NoWrap().Layout(layout.H(20), layout.Shrink(0))
			}
		}, layout.Size(100, 80))
		box.Bg(color.NRGBA{A: 255})
	}, RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	defer r.Close()
	r.Attach(&damageWin{size: geom.Size{W: 120, H: 100}, scale: 1})
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}

	for _, rec := range r.c.fp.previousSnapshot() {
		if rec.n.kind != "text" {
			continue
		}
		var before, after paint.List
		rect := geom.R(12, 20, 100, 20)
		rec.n.paintSelf(&before, rect)
		rec.n.paintSelf(&after, rect.Offset(0, 20))
		if len(before.Ops) != len(after.Ops) {
			t.Fatal("label translation changed its command count")
		}
		for i, op := range before.Ops {
			if !paintstate.EqualOp(paintstate.TranslateOp(op, 0, 20), after.Ops[i]) {
				t.Fatalf("label command %d does not translate", i)
			}
		}
		break
	}

	reused := 0
	r.observeScrollPainter = func(n *node, retained bool) {
		if n.kind == "text" && retained {
			reused++
		}
	}
	r.HandleEvent(input.Scroll{Pos: geom.Pt(50, 40), DY: 20})
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	if reused != 3 {
		t.Fatalf("reused %d overlapping labels, want 3", reused)
	}
}

func TestPaintRegistryTranslation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		build func(*Context) *node
	}{
		{"Button", func(c *Context) *node { return Button(c, "Apply").Primary().n }},
		{"ButtonIcon", func(c *Context) *node { return Button(c, "Search").Icon(icon.Search).n }},
		{"Checkbox", func(c *Context) *node { return Checkbox(c, "Agree", NewSignal(false)).n }},
		{"Checked", func(c *Context) *node { return Checkbox(c, "Agree", NewSignal(true)).n }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var n *node
			r := NewRunner(func(c *Context) { n = tc.build(c) }, RunnerOptions{NoAnimations: true})
			defer r.Close()
			r.Attach(&damageWin{size: geom.Size{W: 200, H: 100}, scale: 1})
			if err := r.Frame(); err != nil {
				t.Fatal(err)
			}
			if !scrollPaintRegistered(n, false, false) {
				t.Error("painter was not registered")
			}
			var base paint.List
			rect := geom.R(0, 0, 120, 32)
			n.paintSelf(&base, rect)
			if len(base.Ops) == 0 {
				t.Fatal("empty widget")
			}
			rng := rand.New(rand.NewPCG(17, 42))
			for _, frac := range []float32{0, .5} {
				dx, dy := float32(1+rng.IntN(32))+frac, float32(1+rng.IntN(32))+frac
				var moved paint.List
				n.paintSelf(&moved, rect.Offset(dx, dy))
				if len(base.Ops) != len(moved.Ops) {
					t.Fatal("command count changed")
				}
				var shift scrollPaintTranslation
				for i, op := range base.Ops {
					if !paintstate.EqualOp(shift.command(op, dx, dy), moved.Ops[i]) {
						t.Fatalf("command %d (%T) changed at %v,%v", i, op, dx, dy)
					}
				}
			}
		})
	}
}

func TestRegistryIgnoresReplacedPaint(t *testing.T) {
	r := NewRunner(func(c *Context) {
		label := Text(c, "custom")
		if !scrollPaintRegistered(label.n, false, false) {
			t.Fatal("built-in label missing")
		}
		label.n.paint = func(l *paint.List, rect geom.Rect) {
			l.Fill(rect, geom.Radii{}, color.NRGBA{R: uint8(rect.X), A: 255})
		}
		if scrollPaintRegistered(label.n, false, false) {
			t.Fatal("replacement painter registered")
		}
	}, RunnerOptions{})
	defer r.Close()
	r.Attach(&damageWin{size: geom.Size{W: 160, H: 100}, scale: 1})
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
}

func TestScrollLayerAnimatingControls(t *testing.T) {
	for _, kind := range []string{"button", "checkbox"} {
		t.Run(kind, func(t *testing.T) {
			now := time.Unix(1, 0)
			checked := NewSignal(false)
			var control *node
			makeRunner := func(flat bool) *Runner {
				r := NewRunner(func(c *Context) {
					Scroll(c, func() {
						Div(c, layout.H(24), layout.Shrink(0))
						var n *node
						if kind == "button" {
							n = Button(c, "Apply").Primary().n
						} else {
							n = Checkbox(c, "Agree", checked).n
						}
						if !flat {
							control = n
						}
						Div(c, layout.H(300), layout.Shrink(0))
					}, layout.Size(140, 100)).Bg(color.NRGBA{A: 255})
				}, RunnerOptions{Clock: func() time.Time { return now }})
				t.Cleanup(r.Close)
				r.noScrollLayers = flat
				r.Attach(&damageWin{size: geom.Size{W: 180, H: 120}, scale: 1})
				return r
			}
			r, flat := makeRunner(false), makeRunner(true)
			r.scrollPaint.coverage = &scrollCoverageStats{ByPainter: make(map[string]int)}
			frame := func(step string, scroll bool) {
				t.Helper()
				for _, runner := range []*Runner{r, flat} {
					if scroll {
						runner.HandleEvent(input.Scroll{Pos: geom.Pt(12, 34), DY: 2})
					}
					if err := runner.Frame(); err != nil {
						t.Fatal(err)
					}
				}
				if !bytes.Equal(r.cpu.Image().Pix, flat.cpu.Image().Pix) {
					t.Fatalf("%s pixels differ", step)
				}
			}
			frame("initial", false)
			if kind == "button" {
				for _, runner := range []*Runner{r, flat} {
					runner.HandleEvent(input.Pointer{Kind: input.Move, Pos: geom.Pt(12, 34)})
				}
			} else {
				checked.Set(true)
			}
			frame("start", false)
			if _, ok := r.c.paintClock[control]; !ok {
				t.Fatal("missing clock dependency")
			}
			reused := false
			r.observeScrollPainter = func(n *node, retained bool) {
				if n == control {
					reused = reused || retained
				}
			}
			before := bytes.Clone(r.cpu.Image().Pix)
			now = now.Add(30 * time.Millisecond)
			frame("intermediate", false)
			if bytes.Equal(before, r.cpu.Image().Pix) {
				t.Fatal("animation did not repaint on a clock tick")
			}
			now = now.Add(10 * time.Millisecond)
			frame("moving", true)
			stats := r.scrollCoverage()
			if reused || stats.Animating != 1 || stats.Fallback != 0 {
				t.Errorf("moving: reused=%v stats=%+v", reused, stats)
			}
			now = now.Add(time.Second)
			frame("end", false)
			if _, ok := r.c.paintClock[control]; ok {
				t.Error("settled control still subscribed to clock")
			}
			now = now.Add(time.Millisecond)
			frame("settled", true)
			stats = r.scrollCoverage()
			if !reused || stats.Layered != 1 || stats.Animating != 0 || r.scrollPaint.published == nil {
				t.Fatalf("settled: reused=%v stats=%+v", reused, stats)
			}
		})
	}
}
