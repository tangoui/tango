package ui

import (
	"strconv"
	"testing"

	"github.com/tangoui/tango/ui/layout"
)

func TestTreeOfExpandWhileChildRemoved(t *testing.T) {
	nodes := NewCollection(
		Entry[string, TreeNode]{"parent", TreeNode{Title: "Parent"}},
		Entry[string, TreeNode]{"a", TreeNode{Title: "Removed"}},
		Entry[string, TreeNode]{"b", TreeNode{Title: "Remaining"}},
	)
	tree := Children(nodes, func(k string, _ TreeNode) (string, bool) { return "parent", k != "parent" })
	expanded := NewCollection[string, struct{}]()
	d := NewDriver(func(c *Context) {
		Column(c, func() { TreeOf(c, tree, expanded).Height(240).Show() }, layout.W(300))
	}, DriverOptions{Width: 320, Height: 250})
	defer d.Runner().Close()
	d.Settle()
	expanded.Insert(-1, "parent", struct{}{})
	nodes.Remove("a")
	d.Settle()
	if _, ok := d.FindText("Removed"); ok {
		t.Fatal("the deleted child is displayed")
	}
	if _, ok := d.FindText("Remaining"); !ok {
		t.Fatal("the surviving child is missing")
	}
}

func TestTreeSelectOfLabelWithoutWalk(t *testing.T) {
	items := make([]Entry[string, TreeSelectNode], 100_000)
	for i := range items {
		key := strconv.Itoa(i)
		items[i] = Entry[string, TreeSelectNode]{key, TreeSelectNode{Value: key, Label: "Node " + key}}
	}
	nodes := NewCollection(items...)
	parentCalls := 0
	tree := Children(nodes, func(k string, _ TreeSelectNode) (string, bool) {
		parentCalls++
		return "0", k != "0"
	})
	selected := NewSignal("0")
	var selector *TreeSelectW
	d := NewDriver(func(c *Context) {
		selector = TreeSelectOf(c, selected, tree, nil)
	}, DriverOptions{Width: 400, Height: 300})
	defer d.Runner().Close()
	d.Settle()
	parentCalls = 0
	selected.Set("99999")
	d.Settle()
	if got := selector.box.single; got != "Node 99999" {
		t.Fatalf("selection label = %q, want Node 99999", got)
	}
	if parentCalls != 0 {
		t.Fatalf("label lookup recomputed parents %d times", parentCalls)
	}
}

func TestVirtualTreeOfExpandCost(t *testing.T) {
	items := make([]Entry[string, TreeNode], 100_000)
	for i := range items {
		key := strconv.Itoa(i)
		items[i] = Entry[string, TreeNode]{key, TreeNode{Key: key, Title: "Node " + key}}
	}
	nodes := NewCollection(items...)
	tree := Children(nodes, func(k string, _ TreeNode) (string, bool) { return "0", k != "0" })
	expanded := NewCollection[string, struct{}]()
	rows := 0
	var widget *VirtualTreeW
	d := NewDriver(func(c *Context) {
		widget = VirtualTreeOf(c, tree, expanded).Height(240).NodeRender(func(node *TreeNode, _ int) {
			rows++
			Text(c, node.Title)
		}).Show()
	}, DriverOptions{Width: 400, Height: 250})
	defer d.Runner().Close()
	d.Settle()
	rows = 0
	expanded.Insert(-1, "0", struct{}{})
	d.Settle()
	if widget.VisibleCount() != len(items) || rows < 2 || rows > 48 {
		t.Fatalf("expanded visible count %d, rendered %d rows", widget.VisibleCount(), rows)
	}
}
