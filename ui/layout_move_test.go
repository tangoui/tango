package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/internal/flexbox"
)

func TestLayoutNodeMovesFromParentScopeToClosure(t *testing.T) {
	var oldHost, newHost, child *node
	d := NewDriver(func(c *Context) {
		oldHost = Div(c).n
		newHost = Div(c).n
		c.inlineBody(oldHost, func() { child = Div(c).n })
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	c := r.c
	parent := c.rootScope
	parent.nodes = map[ID]*node{child.id: child}
	c.rs = &rscope{parent: parent, closure: true, nextNodes: make(map[ID]*node)}
	got := c.takeNode(child.id)
	c.rs = parent
	if got != child {
		t.Fatal("closure lost the parent scope's node")
	}
	oldHost.kids = nil
	newHost.kids = append(newHost.kids, child)
	child.parent = newHost
	c.touchLayout(oldHost)
	c.touchLayout(newHost)
	c.linkTouched()
	flexbox.SolveIncremental(&c.root.ln, c.size.W, c.size.H)
	if len(oldHost.ln.Children) != 0 || child.ln.Parent() != &newHost.ln ||
		len(newHost.ln.Children) != 1 || newHost.ln.Children[0] != &child.ln {
		t.Fatal("layout tree retained the old parent after the move")
	}
}
