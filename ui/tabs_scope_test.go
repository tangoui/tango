package ui

import "testing"

func TestTabsPickLeavesPageScopeClean(t *testing.T) {
	active := NewSignal("overview")
	d := driver(func(c *Context) {
		Text(c, "Sibling")
		Tabs(c, active, []TabItem{
			{Key: "overview", Label: "Overview"},
			{Key: "details", Label: "Details"},
		}).Show()
	})
	defer d.Runner().Close()
	d.Frame()
	root := d.r.c.rootScope
	before := root.runs
	if err := d.ClickLabel("Details"); err != nil {
		t.Fatal(err)
	}
	if got := active.Peek(); got != "details" {
		t.Fatalf("active tab = %q, want details", got)
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("picking a tab ran the page scope %d times, want 0", runs)
	}
}
