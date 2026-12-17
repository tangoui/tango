package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
)

func TestBubbleListOfBottomButtonFollowsViewport(t *testing.T) {
	items := NewCollection(widgetEntries(100, float32(40))...)
	var list *BubbleListW
	d := NewDriver(func(c *Context) {
		list = BubbleListOf(c, items, func(_ int, height float32) { Div(c, layout.H(height)) }, layout.H(200))
	}, DriverOptions{Width: 320, Height: 210, Accessibility: true})
	defer d.Runner().Close()
	d.Settle()
	list.sb.ScrollTo(0, 1000)
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleButton, list.loc.Chat.ScrollToBottom); !ok {
		t.Fatal("back-to-bottom control is missing after scrolling up")
	}
	for range 4 {
		first, end := list.Range()
		items.Update((first+end)/2, 50)
		d.Settle()
	}
	buttons := d.A11yFindAll(a11y.RoleButton, list.loc.Chat.ScrollToBottom)
	if len(buttons) != 1 {
		t.Fatalf("back-to-bottom controls = %d, want one", len(buttons))
	}
	r := buttons[0].Bounds
	d.Click(geom.Pt(r.X+r.W/2, r.Y+r.H/2))
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleButton, list.loc.Chat.ScrollToBottom); ok || !list.Following() {
		t.Fatal("back-to-bottom control remains after following")
	}
}

func TestTransferOfTreeSourceMovesCheckedLeaf(t *testing.T) {
	items := NewCollection(Entry[string, TransferItem]{"a", TransferItem{Title: "A"}}, Entry[string, TransferItem]{"b", TransferItem{Title: "B"}})
	target := NewCollection[string, struct{}]()
	nodes := []TreeNode{{Key: "root", Title: "Root", Children: []TreeNode{{Key: "a", Title: "Leaf A"}, {Key: "b", Title: "Leaf B"}}}}
	d := NewDriver(func(c *Context) {
		TransferOf(c, items, target).TreeSource(nodes).Actions("Move to right", "Move to left")
	}, DriverOptions{Width: 600, Height: 300})
	defer d.Runner().Close()
	d.Settle()
	if err := d.ClickLabel("Leaf A"); err != nil {
		t.Fatal(err)
	}
	if err := d.ClickLabel("Move to right"); err != nil {
		t.Fatal(err)
	}
	if got := target.Peek(); len(got) != 1 || got[0].Key != "a" {
		t.Fatalf("target = %v, want only a", got)
	}
}

func TestTreeViewKeyReleaseDoesNotExpand(t *testing.T) {
	tree := treeNodeView([]TreeNode{{Key: "root", Title: "Root", Children: []TreeNode{{Key: "child", Title: "Child"}}}})
	for _, virtual := range []bool{false, true} {
		expanded := NewCollection[string, struct{}]()
		d := NewDriver(func(c *Context) {
			if virtual {
				VirtualTreeOf(c, tree, expanded).ExpandOnClick(false).Height(200).Show()
			} else {
				TreeOf(c, tree, expanded).ExpandOnClick(false).Height(200).Show()
			}
		}, DriverOptions{Width: 300, Height: 240})
		d.Settle()
		if err := d.ClickLabel("Root"); err != nil {
			t.Fatal(err)
		}
		d.Inject(input.KeyEvent{Key: input.KeyRight, Down: false})
		d.Settle()
		d.Runner().Close()
		if got := expanded.Peek(); len(got) != 0 {
			t.Fatalf("virtual %v: release expanded %v", virtual, got)
		}
	}
}

func TestListOfInsertBeforeViewportKeepsAnchor(t *testing.T) {
	items := NewCollection(widgetEntries(500, struct{}{})...)
	jump := NewSignal(true)
	d := NewDriver(func(c *Context) {
		w := ListOf(c, items, func(key int, _ struct{}) { Text(c, widgetRowLabel(key)) }).Height(240).ItemHeight(40).Virtual()
		if jump.Get(c) {
			w.ScrollToKey(40, AlignTop, 0)
		}
		w.Show()
	}, DriverOptions{Width: 320, Height: 280})
	defer d.Runner().Close()
	d.Settle()
	jump.Set(false)
	d.Settle()
	want, ok := d.FindText("row 40")
	if !ok {
		t.Fatal("anchor row missing")
	}
	items.Insert(0, -1, struct{}{})
	d.Settle()
	got, ok := d.FindText("row 40")
	if !ok || got.Y != want.Y {
		t.Fatalf("row moved %v → %v", want, got)
	}
}

func TestTransferOfDropsChecksForUnavailableKeys(t *testing.T) {
	data := NewCollection(Entry[string, TransferItem]{"a", TransferItem{Title: "A"}}, Entry[string, TransferItem]{"b", TransferItem{Title: "B"}})
	target := NewCollection[string, struct{}]()
	var transfer *TransferW
	d := NewDriver(func(c *Context) {
		transfer = TransferOf(c, data, target)
		transfer.Changed()
	}, DriverOptions{Width: 600, Height: 400})
	defer d.Runner().Close()
	d.Settle()
	if err := d.ClickLabel("A"); err != nil {
		t.Fatal(err)
	}
	if len(transfer.Checked(0)) != 1 {
		t.Fatal("expected a checked item")
	}
	data.Remove("a")
	d.Settle()
	data.Insert(0, "a", TransferItem{Title: "A"})
	d.Settle()
	if got := transfer.Checked(0); len(got) != 0 {
		t.Fatalf("removed item returned with stale checks %v", got)
	}
}

func TestVirtualSelectOfDisplaysOptionGroups(t *testing.T) {
	data := NewCollection(Entry[string, Option]{"a", Option{Label: "Alpha", Value: "a", Group: "Letters"}})
	d := NewDriver(func(c *Context) {
		VirtualSelectOf(c, nil, data).Open()
	}, DriverOptions{Width: 400, Height: 300, Accessibility: true})
	defer d.Runner().Close()
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleGroup, "Letters"); !ok {
		t.Fatal("Letters group missing from the dropdown")
	}
}

func TestMasonryOfTracksHeightSignal(t *testing.T) {
	items := NewCollection(widgetEntries(8, struct{}{})...)
	height := NewSignal(float32(30))
	d := NewDriver(func(c *Context) {
		MasonryOf(c, items, func(key int, _ struct{}) { Text(c, widgetRowLabel(key)) }).
			Columns(1).ItemHeight(func(int) float32 { return height.Get(c) }).Show()
	}, DriverOptions{Width: 300, Height: 240})
	defer d.Runner().Close()
	d.Settle()
	before, ok := d.FindText("row 1")
	if !ok {
		t.Fatal("second item missing")
	}
	height.Set(60)
	d.Settle()
	after, ok := d.FindText("row 1")
	if !ok || after.Y-before.Y != 30 {
		t.Fatalf("row position %v → %v after height grows 30 px", before, after)
	}
}

func TestGroupedListyOfInsertBeforeViewportKeepsAnchor(t *testing.T) {
	items := NewCollection(widgetEntries(200, struct{}{})...)
	jump := NewSignal(true)
	d := NewDriver(func(c *Context) {
		list := ListyOf(c, items, func(key int, _ struct{}) { Text(c, widgetRowLabel(key)) }).
			Group(func(int) string { return "Group" }, nil).Height(240).Virtual().ItemHeight(40)
		if jump.Get(c) {
			list.ScrollToKey(50, AlignTop, 0)
		}
		list.Show()
	}, DriverOptions{Width: 320, Height: 280})
	defer d.Runner().Close()
	d.Settle()
	jump.Set(false)
	d.Settle()
	before, ok := d.FindText("row 50")
	if !ok {
		t.Fatal("anchor row missing")
	}
	items.Insert(0, -1, struct{}{})
	d.Settle()
	after, ok := d.FindText("row 50")
	if !ok || before.Y != after.Y {
		t.Fatalf("grouped row moved %v → %v", before, after)
	}
}
