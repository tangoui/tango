package ui

import "testing"

func TestTourNextLeavesPageScopeClean(t *testing.T) {
	open, current := NewSignal(true), NewSignal(0)
	d := driver(func(c *Context) {
		Text(c, "Sibling")
		Tour(c, open, current, []TourStep{
			{Title: "First", NextText: "Continue"},
			{Title: "Second"},
		}).Show()
	})
	defer d.Runner().Close()
	d.Frame()
	root := d.r.c.rootScope
	before := root.runs
	if err := d.ClickLabel("Continue"); err != nil {
		t.Fatal(err)
	}
	if got := current.Peek(); got != 1 {
		t.Fatalf("current step = %d, want 1", got)
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("advancing the tour ran the page scope %d times, want 0", runs)
	}
}
