package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/flexbox"
	"github.com/tangoui/tango/ui/layout"
)

func TestNoSolveOrRectWriteInMeasureOrPaint(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		switch name {
		case "runner.go", "overlay.go", "layout_subtree.go", "layout_shadow_dev.go":
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch expr := n.(type) {
			case *ast.SelectorExpr:
				pkg, ok := expr.X.(*ast.Ident)
				if ok && pkg.Name == "flexbox" && strings.HasPrefix(expr.Sel.Name, "Solve") {
					t.Errorf("%s calls flexbox.%s outside layout", fset.Position(expr.Pos()), expr.Sel.Name)
				}
			case *ast.AssignStmt:
				for _, lhs := range expr.Lhs {
					for dot, ok := lhs.(*ast.SelectorExpr); ok; dot, ok = dot.X.(*ast.SelectorExpr) {
						if dot.Sel.Name == "Rect" && isLayoutNodeExpr(dot.X) {
							t.Errorf("%s writes a layout rect outside the layout helpers", fset.Position(lhs.Pos()))
							break
						}
					}
				}
			}
			return true
		})
	}
}

func isLayoutNodeExpr(expr ast.Expr) bool {
	switch x := expr.(type) {
	case *ast.SelectorExpr:
		return x.Sel.Name == "ln"
	case *ast.Ident:
		return x.Name == "ln"
	}
	return false
}

func TestMeasureSubtreeDirtiesHost(t *testing.T) {
	s := NewSignal(float32(15))
	var host, root, child *node
	d := NewDriver(func(c *Context) {
		host = Div(c).n
		root = Overlay(c, OverlayOptions{Place: ScreenCenter}, func() {
			child = Div(c).n
			child.ln.Measure = func(_, _ float32) geom.Size { return geom.Size{W: 18, H: s.Get(c)} }
		}).n
		host.ln.Measure = func(w, _ float32) geom.Size {
			return c.measureSubtree(host, root, w, geom.Inf, false, false)
		}
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	old := child.ln.Rect
	r.c.measureSubtree(host, root, 11, 20, true, true)
	if child.ln.Rect != old {
		t.Fatalf("measurement changed final child rect from %v to %v", old, child.ln.Rect)
	}
	s.Set(32)
	r.walkRound()
	r.c.syncLayoutSubtrees()
	if self, _ := host.ln.Dirty(); !self {
		t.Fatal("dirty measured subtree did not invalidate host measurement")
	}
	flexbox.SolveIncremental(&r.c.root.ln, r.c.size.W, r.c.size.H)
	if host.ln.Rect.H != 32 {
		t.Fatalf("host height = %v, want 32", host.ln.Rect.H)
	}
}

func TestOverlayShiftNotCumulative(t *testing.T) {
	var n *node
	d := NewDriver(func(c *Context) {
		n = Overlay(c, OverlayOptions{Place: ScreenCenter, ShiftX: 11, ShiftY: -7}, nil, layout.W(36), layout.H(20)).n
	}, DriverOptions{Width: 200, Height: 100})
	t.Cleanup(d.Runner().Close)
	for frame := range 10 {
		d.Frame()
		if got, want := n.ln.Rect, (geom.Rect{X: 93, Y: 33, W: 36, H: 20}); got != want {
			t.Fatalf("frame %d overlay rect = %v, want %v", frame, got, want)
		}
	}
}

func TestBeforeLayoutDeclaredNodesCompared(t *testing.T) {
	var leaf, parent *node
	var margin float32
	d := NewDriver(func(c *Context) {
		Column(c, func() {
			leaf = Div(c).n
			c.beforeLayout(func() { leaf.ln.Margin.Left = margin }, leaf)
		})
		parent = leaf.parent
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	margin = 3
	r.c.runLayoutUpdates()
	if dirty, _ := parent.ln.Dirty(); !dirty {
		t.Fatal("dynamic margin changed outside build without invalidating its parent")
	}
	if x := leaf.ln.Margin.Left; math.Float32bits(x) != math.Float32bits(margin) {
		t.Fatalf("margin = %v, want %v", x, margin)
	}
}

func TestLayoutHooksMatchRebuiltComponents(t *testing.T) {
	for _, component := range []string{"affix", "footer-toolbar", "dropdown", "notification", "splitter"} {
		t.Run(component, func(t *testing.T) {
			content := NewSignal("short")
			var action geom.Point
			var scrollTarget ID
			var oldMessage string
			d := NewDriver(func(c *Context) {
				label := func() { Text(c, content.Get(c)) }
				switch component {
				case "affix":
					sb := Scroll(c, func() {
						Gap(c, 60)
						Affix(c).Target(scrollTarget).Body(label)
						Gap(c, 1500)
					}, layout.H(250))
					scrollTarget = sb.ID()
					action = geom.Pt(100, 100)
				case "footer-toolbar":
					FooterToolbar(c).Body(label)
				case "dropdown":
					Dropdown(c, []MenuItem{{Key: "item", Label: content.Get(c)}}).
						Trigger(TriggerContextMenu).Body(func() { Div(c, layout.W(210), layout.H(170)) })
					action = geom.Pt(160, 120)
				case "notification":
					message := content.Get(c)
					if message != oldMessage {
						oldMessage = message
						Notification(c, "info", message).Duration(0).Placement(NotifyBottomRight)
					}
				case "splitter":
					Splitter(c).Style(layout.W(430), layout.H(130)).Body(func() {
						SplitterPanel(c).Collapsible().Body(label)
						SplitterPanel(c).Body(func() { Text(c, "other pane") })
					})
				}
			}, DriverOptions{Width: 500, Height: 320})
			r := d.Runner()
			t.Cleanup(r.Close)
			d.Settle()
			switch component {
			case "affix":
				d.Scroll(action, 160)
			case "dropdown":
				d.RightClick(action)
			}
			d.Settle()
			content.Set("layout changes to show a much longer updated label")
			d.Settle()
			before := componentLayoutBits(r.c)
			r.Invalidate()
			d.Settle()
			after := componentLayoutBits(r.c)
			if len(before) != len(after) {
				t.Fatalf("retained and rebuilt trees have %d and %d boxes", len(before), len(after))
			}
			for i := range before {
				if before[i] != after[i] {
					t.Fatalf("node %d geometry differs after fresh layout: retained=%v rebuilt=%v", i, before[i], after[i])
				}
			}
		})
	}
}

func componentLayoutBits(c *Context) [][6]uint32 {
	var boxes [][6]uint32
	var collect func(*node)
	collect = func(n *node) {
		r, s := n.ln.Rect, n.ln.Content
		boxes = append(boxes, [6]uint32{math.Float32bits(r.X), math.Float32bits(r.Y),
			math.Float32bits(r.W), math.Float32bits(r.H), math.Float32bits(s.W), math.Float32bits(s.H)})
		for _, child := range n.kids {
			collect(child)
		}
	}
	collect(c.root)
	for _, o := range c.overlays {
		collect(o.root)
	}
	return boxes
}
