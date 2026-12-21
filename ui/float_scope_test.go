package ui

import "testing"

func TestFloatButtonHoverLeavesPageScopeClean(t *testing.T) {
	d := driver(func(c *Context) {
		Text(c, "Sibling")
		FloatButton(c).Tooltip("Help")
	})
	defer d.Runner().Close()
	d.Frame()
	button, ok := d.Find("Help")
	if !ok {
		t.Fatal("floating button missing")
	}
	root := d.r.c.rootScope
	before := root.runs
	d.Move(button.Center())
	d.Frame()
	if runs := root.runs - before; runs != 0 {
		t.Errorf("hovering ran the page scope %d times, want 0", runs)
	}
}
