package ui

import "testing"

func TestMenuSubmenuHoverLeavesPageScopeClean(t *testing.T) {
	d := driver(func(c *Context) {
		Text(c, "Sibling")
		Menu(c, []MenuItem{{Key: "parent", Label: "Parent", Children: []MenuItem{{Key: "child", Label: "Child"}}}}, nil).
			Mode(MenuHorizontal).Show()
	})
	defer d.Runner().Close()
	d.Frame()
	root := d.r.c.rootScope
	before := root.runs
	d.Move(mustFind(t, d, "Parent").Center())
	d.Frame()
	if _, ok := d.Find("Child"); !ok {
		t.Fatal("submenu did not open")
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("submenu hover ran the page scope %d times, want 0", runs)
	}
}
