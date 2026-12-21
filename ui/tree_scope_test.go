package ui

import (
	"slices"
	"testing"
)

func TestViewportTreeSelectionLeavesPageScopeClean(t *testing.T) {
	selected := NewSignal([]string(nil))
	d := driver(func(c *Context) {
		Text(c, "Sibling")
		Tree(c, []TreeNode{{Key: "a", Title: "Alpha"}, {Key: "b", Title: "Beta"}}).
			Height(220).Checkable(nil).Selected(selected).Show()
	})
	defer d.Runner().Close()
	d.Frame()
	d.Frame()
	root := d.r.c.rootScope
	before := root.runs
	if err := d.ClickLabel("Alpha"); err != nil {
		t.Fatal(err)
	}
	if got := selected.Peek(); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("selection = %v, want [a]", got)
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("selecting a tree row ran the page scope %d times, want 0", runs)
	}
}
