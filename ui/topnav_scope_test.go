package ui

import "testing"

func TestTopNavSelectionLeavesPageScopeClean(t *testing.T) {
	selected := NewSignal("home")
	d := driver(func(c *Context) {
		Text(c, "Sibling")
		TopNavHeader(c, []MenuItem{{Key: "home", Label: "Home"}, {Key: "projects", Label: "Projects"}}, selected).Title("Workspace").Show()
	})
	defer d.Runner().Close()
	d.Frame()
	root := d.r.c.rootScope
	before := root.runs
	if err := d.ClickLabel("Projects"); err != nil {
		t.Fatal(err)
	}
	if got := selected.Peek(); got != "projects" {
		t.Fatalf("selection = %q, want projects", got)
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("selecting navigation ran the page scope %d times, want 0", runs)
	}
}
