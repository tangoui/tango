package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
)

func TestRebuildKeepsLayoutCache(t *testing.T) {
	var n *node
	d := NewDriver(func(c *Context) {
		n = Div(c, layout.W(32), layout.H(12)).n
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	old := n
	r.build()
	r.c.linkTouched()
	if n != old || n.ln.Rect != (geom.Rect{W: 32, H: 12}) || n.ln.Parent() != &r.c.root.ln {
		t.Fatalf("rebuilt node lost cached layout: reused=%v rect=%+v parent=%p", n == old, n.ln.Rect, n.ln.Parent())
	}
	if self, desc := n.ln.Dirty(); self || desc {
		t.Fatalf("equal rebuild marked dirty: self=%v descendants=%v", self, desc)
	}
}

func TestRebuildStyleChangeMarksDirty(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		style                layout.Option
		wantSelf, wantParent bool
	}{
		{"padding", layout.Padding(geom.Insets{Left: 3}), true, false},
		{"margin", layout.Margin(geom.Insets{Left: 3}), false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var style []layout.Option
			var child, parent *node
			d := NewDriver(func(c *Context) {
				box := Div(c)
				parent = box.n
				box.Body(func() { child = Div(c, style...).n })
			}, DriverOptions{})
			r := d.Runner()
			t.Cleanup(r.Close)
			d.Frame()
			style = []layout.Option{tc.style}
			r.build()
			r.c.linkTouched()
			self, _ := child.ln.Dirty()
			parentSelf, _ := parent.ln.Dirty()
			if self != tc.wantSelf || parentSelf != tc.wantParent {
				t.Fatalf("self/parent dirty = %v/%v, want %v/%v", self, parentSelf, tc.wantSelf, tc.wantParent)
			}
		})
	}
}

func layoutTouchComponent(c *Context, value *Signal[bool]) {
	Div(c).Body(func() {
		Div(c)
		if value.Get(c) {
			Div(c)
		}
	})
}

func TestSkippedScopeNodesNotTouched(t *testing.T) {
	values := make([]*Signal[bool], 1000)
	for i := range values {
		values[i] = NewSignal(false)
	}
	d := NewDriver(func(c *Context) {
		for _, value := range values {
			Comp(c, layoutTouchComponent, value)
		}
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	skipped := r.c.root.kids[999]
	skippedChild := skipped.ln.Children[0]
	for _, value := range []bool{true, false} {
		values[0].Set(value)
		if !r.walkRound() {
			t.Fatal("updated scope did not build")
		}
		if got := len(r.c.layoutTouchInputs); got == 0 || got > 4 {
			t.Fatalf("touched %d nodes for one two-child scope", got)
		}
		d.Frame()
		if skipped != r.c.root.kids[999] || len(skipped.ln.Children) != 1 || skipped.ln.Children[0] != skippedChild {
			t.Fatal("skipped scope lost its linked child")
		}
		if self, desc := r.c.root.kids[0].ln.Dirty(); self || desc {
			t.Fatal("updated scope retained dirty flags after solving")
		}
	}
}

func TestScopeOutputSpliceTouchesHost(t *testing.T) {
	show := NewSignal(true)
	var host *node
	d := NewDriver(func(c *Context) {
		box := Div(c)
		host = box.n
		box.Body(func() {
			Scope(c, "optional", func() {
				if show.Get(c) {
					Div(c)
				}
			})
		})
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	child := host.ln.Children[0]
	show.Set(false)
	if !r.walkRound() {
		t.Fatal("optional scope did not build")
	}
	r.c.linkTouched()
	self, _ := host.ln.Dirty()
	if len(host.ln.Children) != 0 || child.Parent() != nil || !self {
		t.Fatalf("host children=%d child parent=%p host dirty=%v", len(host.ln.Children), child.Parent(), self)
	}
}
