package ui

import (
	"fmt"
	"slices"
	"testing"
)

// Items draws like Body with the same avatars, closed and with the "+k"
// popover open, but builds only the shown avatars while it is closed.
func TestAvatarGroupItems(t *testing.T) {
	labels := []string{"A", "B", "C", "D", "E", "F"}
	for _, tc := range []struct {
		name string
		max  int
	}{{"folded", 2}, {"no max", 0}, {"max above count", 9}} {
		t.Run(tc.name, func(t *testing.T) {
			built := 0
			mk := func(items bool) *Driver {
				return NewDriver(func(c *Context) {
					g := AvatarGroup(c).Max(tc.max)
					avatar := func(i int) {
						built++
						Avatar(c, labels[i]).A11yLabel("avatar " + labels[i])
					}
					if items {
						g.Items(len(labels), avatar)
					} else {
						g.Body(func() {
							for i := range labels {
								avatar(i)
							}
						})
					}
					Text(c, "after")
				}, DriverOptions{Width: 400, Height: 300, Accessibility: true})
			}
			body, items := mk(false), mk(true)
			body.Settle()
			items.Settle()
			want := len(labels)
			if tc.max > 0 && tc.max < len(labels) {
				want = tc.max
			}
			built = 0
			items.r.Invalidate()
			items.Frame()
			if built != want {
				t.Fatalf("Items built %d avatars in a frame, want %d", built, want)
			}
			if a, b := componentFrame(body), componentFrame(items); a != b {
				t.Fatalf("closed\nbody:  %s\nitems: %s", a, b)
			}
			if tc.max <= 0 || tc.max >= len(labels) {
				return
			}
			more := fmt.Sprintf("+%d", len(labels)-tc.max)
			for _, d := range []*Driver{body, items} {
				r, ok := d.FindText(more)
				if !ok {
					t.Fatalf("%s avatar missing", more)
				}
				d.Move(r.Center())
				d.Settle()
			}
			if _, ok := items.FindText("F"); !ok {
				t.Fatal("open popover does not list the folded avatars")
			}
			if a, b := componentFrame(body), componentFrame(items); a != b {
				t.Fatalf("open\nbody:  %s\nitems: %s", a, b)
			}
		})
	}
}

func TestLiveTreeRootExpansion(t *testing.T) {
	exp := NewSignal[[]string]([]string{"root"})
	tree := []TreeNode{{Key: "root", Children: []TreeNode{{Key: "child"}}}}
	selectTree := []TreeSelectNode{{Value: "root", Children: []TreeSelectNode{{Value: "child"}}}}
	for i := range 7 {
		key := fmt.Sprintf("root-%d", i)
		exp.Set(append(slices.Clone(exp.Peek()), key))
		tree = append(tree, TreeNode{Key: key})
		selectTree = append(selectTree, TreeSelectNode{Value: key})
	}
	value := NewSignal[string]("")
	var selectExp = NewSignal[[]string](nil)
	var w *TreeW
	var s *TreeSelectW
	d := newPerfDriver(perfPage(func(c *Context) {
		w = Tree(c, tree).Expanded(exp).Height(240).Show()
		s = TreeSelect(c, value, selectTree).ExpandedKeys(selectExp).Virtual(true).Open()
	}), false)
	check := func(want int) {
		t.Helper()
		selectExp.Set(append(slices.Clone(selectExp.Peek()[:0]), exp.Peek()...))
		d.r.Invalidate()
		d.Frame()
		sb := state[scrollState](s.c, scrollStateKey(s.box.listID), nil)
		if wantExtent := float64(want) * float64(s.rowH()); w.Built() != want || sb.extent.Y != wantExtent {
			t.Fatalf("tree built %d, dropdown extent %g, want %d rows and extent %g", w.Built(), sb.extent.Y, want, wantExtent)
		}
	}
	check(9)
	tree[0].Children = append(tree[0].Children, TreeNode{Key: "sibling"})
	selectTree[0].Children = append(selectTree[0].Children, TreeSelectNode{Value: "sibling"})
	check(10)
	tree[0].Children[0].Children = []TreeNode{{Key: "grandchild"}}
	selectTree[0].Children[0].Children = []TreeSelectNode{{Value: "grandchild"}}
	check(10)
	previous := exp.Peek()[len(exp.Peek())-1]
	exp.Peek()[len(exp.Peek())-1] = "child"
	check(11)
	exp.Peek()[len(exp.Peek())-1] = previous
	check(10)
}
