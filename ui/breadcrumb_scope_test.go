package ui

import "testing"

func TestBreadcrumbClickLeavesPageScopeClean(t *testing.T) {
	clicked := 0
	d := driver(func(c *Context) {
		Text(c, "Sibling")
		BreadcrumbItems(c, []BreadcrumbItem{
			{Label: "Home", OnClick: func() { clicked++ }},
			{Label: "Details"},
		}).Show()
	})
	defer d.Runner().Close()
	d.Frame()
	root := d.r.c.rootScope
	before := root.runs
	if err := d.ClickLabel("Home"); err != nil {
		t.Fatal(err)
	}
	if clicked != 1 {
		t.Fatalf("click callback ran %d times, want 1", clicked)
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("clicking a crumb ran the page scope %d times, want 0", runs)
	}
}
