package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon/lucide"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/internal/paintstate"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

func TestPaintDirtyFromRebuildKey(t *testing.T) {
	tick := NewSignal(0)
	var changed, stable, unkeyed *node
	g := newDamageRig(t, func(c *Context) {
		v := tick.Get(c)
		changed = Text(c, []string{"A", "B"}[v]).n
		stable = Text(c, "A").n
		unkeyed = Div(c, layout.Size(20, 20)).n
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}})
	t.Cleanup(g.r.Close)
	g.frame(t)
	tick.Set(1)
	g.frame(t)
	if !changed.paintDirty || stable.paintDirty || !unkeyed.paintDirty {
		t.Errorf("changed=%v stable=%v unkeyed=%v", changed.paintDirty, stable.paintDirty, unkeyed.paintDirty)
	}
}

func TestPaintDirtyFromRectChange(t *testing.T) {
	w := newWin()
	var leaf *node
	g := newDamageRig(t, func(c *Context) {
		leaf = Div(c, layout.Size(20, 20), layout.Abs(layout.Unset, 0, 0, layout.Unset)).n
	}, w, RunnerOptions{Renderer: nopRenderer{}})
	t.Cleanup(g.r.Close)
	g.frame(t)
	old := leaf.abs
	w.size.W += 10
	g.frame(t)
	if leaf.abs.X != old.X+10 || !leaf.paintDirty {
		t.Errorf("rect changed %v -> %v, paint dirty=%v", old, leaf.abs, leaf.paintDirty)
	}
}

func TestPaintDirtyFromSignalRead(t *testing.T) {
	s, show := NewSignal(uint8(22)), NewSignal(true)
	var leaf, peer *node
	builds := 0
	g := newDamageRig(t, func(c *Context) {
		builds++
		if show.Get(c) {
			leaf = Div(c, layout.Size(20, 20)).Paint(func(l *paint.List, r geom.Rect) {
				l.Fill(r, geom.Radii{}, color.NRGBA{R: s.Get(c), A: 255})
			}).n
		}
		peer = Text(c, "peer").n
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}})
	t.Cleanup(g.r.Close)
	g.frame(t)
	done := make(chan struct{})
	go func() {
		s.Set(36)
		close(done)
	}()
	<-done
	g.frame(t)
	if builds != 1 || !leaf.paintDirty || peer.paintDirty {
		t.Errorf("builds=%d leaf=%v peer=%v", builds, leaf.paintDirty, peer.paintDirty)
	}
	show.Set(false)
	g.frame(t)
	if count := g.r.c.graph.ObserverCount(); count != 1 {
		t.Errorf("observers after unmount = %d, want 1", count)
	}
}

func TestPaintDirtyFromClockWake(t *testing.T) {
	for _, wake := range []bool{false, true} {
		name := "ordinary frame"
		if wake {
			name = "scheduled frame"
		}
		t.Run(name, func(t *testing.T) {
			const red = 197
			builds := 0
			var leaf, peer *node
			g := newDamageRig(t, func(c *Context) {
				builds++
				leaf = Div(c, layout.Size(20, 20)).Paint(func(l *paint.List, r geom.Rect) {
					now := c.Now()
					if wake {
						c.WakeAt(now.Add(time.Second))
					}
					l.Fill(r, geom.Radii{}, color.NRGBA{R: red, G: uint8(now.Unix() % 100), A: 255})
				}).n
				peer = Text(c, "peer").n
			}, newWin(), RunnerOptions{Renderer: nopRenderer{}})
			t.Cleanup(g.r.Close)
			green := func() uint8 {
				t.Helper()
				for _, op := range g.r.List().Ops {
					if fill, ok := op.(paint.FillRect); ok && fill.Color.R == red {
						return fill.Color.G
					}
				}
				t.Fatal("clock paint command missing")
				return 0
			}
			g.frame(t)
			before := green()
			g.now = g.now.Add(time.Second)
			g.frame(t)
			if after := green(); before != 0 || after != 1 || builds != 1 || !leaf.paintDirty || peer.paintDirty {
				t.Errorf("color=%d -> %d builds=%d leaf=%v peer=%v", before, after, builds, leaf.paintDirty, peer.paintDirty)
			}
			if !wake && !g.r.NextWake().IsZero() {
				t.Error("ordinary frame unexpectedly scheduled a wake")
			}
		})
	}
}

func TestPaintDirtyFromHover(t *testing.T) {
	var hovered, peer *node
	g := newDamageRig(t, func(c *Context) {
		hovered = Button(c, "Hover me").n
		peer = Button(c, "Peer").n
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}})
	t.Cleanup(g.r.Close)
	g.frame(t)
	r := hovered.abs
	g.r.HandleEvent(input.Pointer{Kind: input.Move, Pos: geom.Pt(r.X+r.W/2, r.Y+r.H/2)})
	g.frame(t)
	if !hovered.paintDirty || peer.paintDirty {
		t.Errorf("hovered=%v peer=%v", hovered.paintDirty, peer.paintDirty)
	}
}

func TestWidgetPaintKeys(t *testing.T) {
	value := NewSignal("example")
	for _, test := range []struct {
		name   string
		widget func(*Context) *node
	}{
		{"text", func(c *Context) *node { return Text(c, "Some text").n }},
		{"icon", func(c *Context) *node { return Icon(c, lucide.Plus).Size(17).n }},
		{"button", func(c *Context) *node { return Button(c, "Open").Icon(lucide.Plus).n }},
		{"input frame", func(c *Context) *node { return Input(c, value).box }},
		{"input text", func(c *Context) *node { return Input(c, value).ed }},
		{"tag", func(c *Context) *node { return Tag(c, "Feature").n }},
		{"badge", func(c *Context) *node { return Badge(c).Count(42).n }},
		{"divider", func(c *Context) *node { return Divider(c, "Title").n }},
		{"card", func(c *Context) *node {
			Card(c, "Title").Body(func() { Text(c, "Content") })
			return c.root.kids[0]
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			rebuild := NewSignal(0)
			var n *node
			g := newDamageRig(t, func(c *Context) {
				rebuild.Get(c)
				n = test.widget(c)
			}, newWin(), RunnerOptions{Renderer: nopRenderer{}})
			t.Cleanup(g.r.Close)
			g.frame(t)
			key := n.paintKey
			before := drawingCommands(g.r.List().Ops)
			rebuild.Set(1)
			g.frame(t)
			if key == nil || !reactiveEqual(key, n.paintKey) {
				t.Fatalf("equal rebuild has inconsistent paint keys %v and %v", key, n.paintKey)
			}
			after := drawingCommands(g.r.List().Ops)
			if len(before) != len(after) {
				t.Fatalf("equal paint keys recorded %d and %d commands", len(before), len(after))
			}
			for i, command := range before {
				if !paintstate.EqualOp(command, after[i]) {
					t.Errorf("command %d differs: %v and %v", i, command, after[i])
				}
			}
		})
	}
}

func drawingCommands(ops []paint.Op) []paint.Op {
	draw := make([]paint.Op, 0, len(ops))
	for _, op := range ops {
		switch op.(type) {
		case paint.Damage, paint.ScrollRegion:
		default:
			draw = append(draw, op)
		}
	}
	return draw
}

func TestPaintCallbacksDoNotReadOps(t *testing.T) {
	files := []string{"data_image.go"}
	editorFiles, err := filepath.Glob("editor/*.go")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, editorFiles...)
	set := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(set, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if ok && sel.Sel.Name == "Ops" {
				t.Errorf("%s reads the display list directly", set.Position(sel.Pos()))
			}
			return true
		})
	}
}
