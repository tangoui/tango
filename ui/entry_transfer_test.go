package ui

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
)

// perfDebtFrame records deterministic raster, accessibility, and component
// state. Node IDs are process-local, so compare relations by reading order.
func componentFrame(d *Driver, state ...any) string {
	tree := d.AccessibilityTree()
	nodes := tree.Nodes()
	ids := make(map[a11y.NodeID]a11y.NodeID, len(nodes))
	for i, n := range nodes {
		ids[n.ID] = a11y.NodeID(i + 1)
	}
	h := sha256.New()
	fmt.Fprintln(h, ids[tree.Root], ids[tree.Focus], tree.RTL, tree.Announcements)
	for _, original := range nodes {
		n := *original
		n.ID, n.Parent = ids[n.ID], ids[n.Parent]
		n.LabelledBy, n.DescribedBy = ids[n.LabelledBy], ids[n.DescribedBy]
		n.Controls, n.ActiveDescendant = ids[n.Controls], ids[n.ActiveDescendant]
		n.Children = make([]a11y.NodeID, len(original.Children))
		for i, id := range original.Children {
			n.Children[i] = ids[id]
		}
		fmt.Fprintf(h, "%#v\n", n)
	}
	return fmt.Sprintf("pixels=%x a11y=%x state=%v", sha256.Sum256(d.Image().Pix), h.Sum(nil), state)
}

func perfDebtFrame(t *testing.T, d *Driver, step string, state ...any) {
	t.Helper()
	t.Logf("PERF_FRAME %s %s", step, componentFrame(d, state...))
}

func TestTransferSignalVersion(t *testing.T) {
	type fixture struct {
		d      *Driver
		w      *TransferW
		items  []TransferItem
		target *Signal[[]string]
		order  string
		source *Signal[[]TransferItem]
		update *Signal[int]
	}
	makeFixture := func(versioned bool) *fixture {
		f := &fixture{items: perfCollTransferLarge(150), target: NewSignal[[]string]([]string{"k150", "k150", "unknown"}), order: "push", update: NewSignal(0)}
		f.items[1].Disabled = true
		f.items[147] = TransferItem{Key: "k1", Title: "duplicate key"}
		f.source = NewSignal(f.items)
		f.d = NewDriver(func(c *Context) {
			_ = f.update.Get(c)
			items := f.items
			if versioned {
				items = f.source.Get(c)
			}
			f.w = Transfer(c, items, f.target).Actions("right", "left").Searchable().ListSize(250, 300).TargetOrder(f.order)
			f.w.Changed()
		}, DriverOptions{Width: 580, Height: 320, Accessibility: true})
		return f
	}
	plain, cached := makeFixture(false), makeFixture(true)
	snap := func(f *fixture) string {
		return componentFrame(f.d, f.target.Peek(), f.w.Checked(0), f.w.Checked(1), f.w.Changed())
	}
	step := func(name string, act func(*fixture)) {
		t.Helper()
		act(plain)
		act(cached)
		if a, b := snap(plain), snap(cached); a != b {
			t.Fatalf("%s\nplain: %s\ncached: %s", name, a, b)
		}
	}
	step("initial", func(f *fixture) { f.d.Settle() })
	step("check duplicate key", func(f *fixture) { f.d.ClickLabel(f.items[0].Title) })
	step("disabled item", func(f *fixture) { f.d.ClickLabel(f.items[1].Title) })
	step("move checked key", func(f *fixture) { f.d.ClickLabel("right") })
	step("search target", func(f *fixture) { f.w.st.query[1] = "duplicate"; f.update.Set(f.update.Peek() + 1); f.d.Settle() })
	step("target order", func(f *fixture) { f.order = "original"; f.update.Set(f.update.Peek() + 1); f.d.Settle() })
	step("target keys edited in place", func(f *fixture) {
		target := append([]string(nil), f.target.Peek()...)
		target[0] = "k3"
		f.target.Set(target)
		f.d.Settle()
	})
	step("replace same-length slice", func(f *fixture) {
		f.items = append([]TransferItem(nil), f.items...)
		f.items[147].Title = "duplicate replacement"
		f.source.Set(f.items)
		f.update.Set(f.update.Peek() + 1)
		f.d.Settle()
	})
	if _, ok := cached.d.Find("duplicate replacement"); !ok {
		t.Fatal("replacement slice did not refresh search")
	}
	before := snap(cached)
	cached.items[147].Title = "renamed"
	cached.items[147].Disabled = true
	cached.update.Set(cached.update.Peek() + 1)
	cached.d.Settle()
	if got := snap(cached); got != before {
		t.Fatal("in-place edit changed cached data")
	}
	step("bump version", func(f *fixture) {
		f.items[147].Title = "renamed"
		f.items[147].Disabled = true
		f.source.Notify()
		f.update.Set(f.update.Peek() + 1)
		f.d.Settle()
	})
	if snap(cached) == before {
		t.Fatal("version bump did not refresh search")
	}
}

func TestTransferFrameSequence(t *testing.T) {
	items := perfCollTransferLarge(150)
	items[1].Disabled = true
	items[147].Key = items[0].Key // all matching source rows move to the right
	items[147].Title = "duplicate key"
	data := NewSignal(items)
	target := NewSignal[[]string]([]string{"k150", "unknown", "k150"})
	var w *TransferW
	d := NewDriver(func(c *Context) {
		w = Transfer(c, data.Get(c), target).Titles("source", "target").Actions("move right", "move left").
			Searchable().ListSize(250, 300)
		w.Changed()
	}, DriverOptions{Width: 580, Height: 320})
	d.EnableAccessibility()
	snap := func(name string) {
		perfDebtFrame(t, d, name, target.Peek(), w.Checked(0), w.Checked(1), w.Changed())
	}
	d.Settle()
	snap("initial")
	d.Click(mustFind(t, d, items[0].Title).Center())
	snap("mouse check")
	if got := w.Checked(0); len(got) != 2 || got[0] != "k1" || got[1] != "k1" {
		t.Fatalf("duplicate key selection = %v", got)
	}
	d.Key(input.KeyDown, 0)
	snap("arrow skips disabled")
	d.Key(input.KeySpace, 0)
	snap("keyboard check")
	if len(w.Checked(0)) == 0 {
		d.Click(mustFind(t, d, items[0].Title).Center())
	}
	d.Click(mustFind(t, d, "move right").Center())
	snap("move")
	if len(target.Peek()) < 4 || target.Peek()[0] != "k1" {
		t.Fatalf("unexpected target after move: %v", target.Peek())
	}
	w.st.query[1] = "DUPLICATE"
	data.Set(items)
	d.Settle()
	snap("filter keeps first item for duplicate keys")
	if _, ok := d.Find("duplicate key"); ok {
		t.Fatal("filter found the later duplicate")
	}
	items[0].Title = "duplicate renamed in place"
	data.Set(items)
	d.Settle()
	snap("rename")
	if _, ok := d.Find(items[0].Title); !ok {
		t.Fatal("filter did not see an in-place title edit")
	}
}

func TestTransferLiveSingleTarget(t *testing.T) {
	items := []TransferItem{
		{Key: "a", Title: "first duplicate", Disabled: true},
		{Key: "b", Title: "middle item"},
		{Key: "a", Title: "second duplicate"},
		{Key: "c", Title: "last item"},
	}
	target := NewSignal[[]string]([]string{"a"})
	order := NewSignal("unshift")
	var w *TransferW
	d := NewDriver(func(c *Context) {
		w = Transfer(c, items, target).DefaultChecked("a").TargetOrder(order.Get(c)).Actions("move right", "move left")
	}, DriverOptions{Width: 640, Height: 440})
	d.Settle()
	if _, ok := d.Find("second duplicate"); ok {
		t.Fatal("target order should show only the first matching row")
	}
	d.Click(mustFind(t, d, "move left").Center())
	if len(target.Peek()) != 1 {
		t.Fatal("a later enabled duplicate made the disabled first row movable")
	}
	order.Set("original")
	d.Settle()
	mustFind(t, d, "second duplicate")
	items[2].Disabled = true
	d.Settle()
	d.Click(mustFind(t, d, "move left").Center())
	if len(target.Peek()) != 1 {
		t.Fatal("move remained enabled after disabling the duplicate in place")
	}
	items[2].Disabled = false
	d.Settle()
	d.Click(mustFind(t, d, "move left").Center())
	if len(target.Peek()) != 0 || len(w.Checked(1)) != 0 {
		t.Fatalf("moving the enabled duplicate left: target %v, checked %v", target.Peek(), w.Checked(1))
	}
}

func TestEntryTransferCheckMoveAndButtons(t *testing.T) {
	items := []TransferItem{{Key: "a", Title: "甲"}, {Key: "b", Title: "乙"}, {Key: "c", Title: "丙", Disabled: true}, {Key: "d", Title: "丁"}}
	var target = NewSignal[[]string](nil)
	moved := 0
	var w *TransferW
	d := NewDriver(func(c *Context) {
		w = Transfer(c, items, target).Operations("右移", "左移")
		if w.Changed() {
			moved++
		}
	}, DriverOptions{Width: 800, Height: 400})
	d.Frame()
	// Buttons are disabled while nothing is checked.
	d.ClickLabel("右移")
	if len(target.Peek()) != 0 || moved != 0 {
		t.Fatal("disabled move button acted")
	}
	d.ClickLabel("甲")
	d.ClickLabel("丙") // disabled item cannot be checked
	if got := w.Checked(0); len(got) != 1 || got[0] != "a" {
		t.Fatalf("checked = %v", got)
	}
	d.ClickLabel("右移")
	if len(target.Peek()) != 1 || target.Peek()[0] != "a" || moved != 1 {
		t.Fatalf("target = %v moved=%d", target.Peek(), moved)
	}
	if len(w.Checked(0)) != 0 {
		t.Fatal("check survived the move")
	}
	// Header check-all of the left list checks every enabled item.
	r := mustFind(t, d, "乙")
	d.Click(geom.Pt(r.X+12+8, r.Y-24))
	if got := w.Checked(0); len(got) != 2 {
		t.Fatalf("check all = %v", got)
	}
	d.Click(geom.Pt(r.X+12+8, r.Y-24))
	if got := w.Checked(0); len(got) != 0 {
		t.Fatalf("uncheck all = %v", got)
	}
	// Move back.
	d.ClickLabel("甲")
	d.ClickLabel("左移")
	if len(target.Peek()) != 0 {
		t.Fatalf("target = %v", target.Peek())
	}
}

func TestEntryTransferSearchAndDisabled(t *testing.T) {
	items := []TransferItem{{Key: "a", Title: "苹果"}, {Key: "b", Title: "香蕉"}}
	var target = NewSignal[[]string](nil)
	var w *TransferW
	dis := NewSignal(false)
	query := NewSignal("")
	d := NewDriver(func(c *Context) {
		w = Transfer(c, items, target).Searchable().Disabled(dis.Get(c))
		w.st.query[0] = query.Get(c)
	}, DriverOptions{Width: 800, Height: 500})
	d.Frame()
	query.Set("香")
	d.Frame()
	if _, ok := d.Find("苹果"); ok {
		t.Fatal("filter did not hide item")
	}
	if got := w.list(0, true); len(got) != 1 || got[0].Key != "b" {
		t.Fatalf("filtered = %v", got)
	}
	dis.Set(true)
	d.Frame()
	d.ClickLabel("香蕉")
	if len(w.Checked(0)) != 0 {
		t.Fatal("disabled transfer checked an item")
	}
}
