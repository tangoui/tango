package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
)

func TestListToolBarSearchLeavesPageScopeClean(t *testing.T) {
	search := NewSignal("")
	d := NewDriver(func(c *Context) {
		Text(c, "Sibling")
		ListToolBar(c).Title("People").Search(search).Show()
	}, DriverOptions{Width: 640, Height: 280, Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	input, ok := d.A11yFind(a11y.RoleSearchbox, ZhCN.Search)
	if !ok {
		t.Fatal("search field missing")
	}
	d.Click(geom.R(input.Bounds.X, input.Bounds.Y, input.Bounds.W, input.Bounds.H).Center())
	root := d.r.c.rootScope
	before := root.runs
	d.Type("a")
	if got := search.Peek(); got != "a" {
		t.Fatalf("search = %q, want a", got)
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("search ran the page scope %d times, want 0", runs)
	}
}
