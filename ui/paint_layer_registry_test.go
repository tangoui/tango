package ui

import (
	"image/color"
	"math/rand/v2"
	"testing"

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
		rec.n.paint(&before, rect)
		rec.n.paint(&after, rect.Offset(0, 20))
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

func TestControlPaintTranslation(t *testing.T) {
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
			var base paint.List
			rect := geom.R(0, 0, 120, 32)
			n.paint(&base, rect)
			if len(base.Ops) == 0 {
				t.Fatal("empty widget")
			}
			rng := rand.New(rand.NewPCG(17, 42))
			for _, frac := range []float32{0, .5} {
				dx, dy := float32(1+rng.IntN(32))+frac, float32(1+rng.IntN(32))+frac
				var moved paint.List
				n.paint(&moved, rect.Offset(dx, dy))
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
