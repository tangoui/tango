package ui

import "testing"

func TestPaginationPickLeavesPageScopeClean(t *testing.T) {
	page := NewSignal(1)
	d := driver(func(c *Context) {
		Text(c, "Sibling")
		Pagination(c, page, 50, 10).Show()
	})
	defer d.Runner().Close()
	d.Frame()
	root := d.r.c.rootScope
	before := root.runs
	if err := d.ClickLabel("2"); err != nil {
		t.Fatal(err)
	}
	if got := page.Peek(); got != 2 {
		t.Fatalf("page = %d, want 2", got)
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("picking a page ran the page scope %d times, want 0", runs)
	}
}
