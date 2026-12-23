package ui

import (
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/geom"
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

func TestViewportTreeScrollLeavesChecksClean(t *testing.T) {
	for _, versioned := range []bool{false, true} {
		name := "plain"
		if versioned {
			name = "signal"
		}
		t.Run(name, func(t *testing.T) {
			nodes := treeCacheNodes(1000, 5)
			source := NewSignal(nodes)
			checked := NewSignal([]string{"g0-0"})
			expanded := NewSignal([]string{"g0", "g2"})
			var w *TreeW
			d := driver(func(c *Context) {
				data := nodes
				if versioned {
					data = source.Get(c)
				}
				w = Tree(c, data).Expanded(expanded).Checkable(checked).Height(320).Show()
			})
			defer d.Runner().Close()
			d.Settle()
			before, root := w.st.checkRefreshes, d.r.c.rootScope.runs
			for range 4 {
				d.Scroll(geom.Pt(50, 100), 120)
			}
			if w.sb.s.off.Y == 0 {
				t.Fatal("tree did not scroll")
			}
			if runs := d.r.c.rootScope.runs - root; runs != 0 {
				t.Errorf("scroll ran the page scope %d times, want 0", runs)
			}
			if n := w.st.checkRefreshes - before; n != 0 {
				t.Errorf("scroll refreshed checks %d times, want 0", n)
			}
			checked.Set([]string{"g2"})
			d.Settle()
			if !w.full["g2-0"] || w.full["g0-0"] || w.half["g0"] {
				t.Fatal("check states were not refreshed after checked keys changed")
			}
			// A host rebuild can mutate an ordinary slice in place. Signal
			// data carries the same edit through Notify.
			nodes[2].Children[0].DisableCheckbox = true
			if versioned {
				source.Notify()
			} else {
				d.Runner().Invalidate()
			}
			d.Settle()
			if w.full["g2-0"] {
				t.Fatal("check states were not refreshed after node data changed")
			}
		})
	}
}
