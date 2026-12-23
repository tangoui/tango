package ui

import (
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/geom"

	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/theme"
)

// fillTreeData builds 10 × 100 × 100 leaves (101,010 nodes).
func fillTreeData() []TreeNode {
	out := make([]TreeNode, 10)
	for a := range out {
		ka := fmt.Sprint(a)
		out[a] = TreeNode{Key: ka, Title: "Zone " + ka, Children: make([]TreeNode, 100)}
		for b := range out[a].Children {
			kb := fmt.Sprintf("%s-%d", ka, b)
			n := TreeNode{Key: kb, Title: "Shop " + kb, Children: make([]TreeNode, 100)}
			for c := range n.Children {
				kc := fmt.Sprintf("%s-%d", kb, c)
				n.Children[c] = TreeNode{Key: kc, Title: "Dev " + kc, Disabled: c == 99}
			}
			out[a].Children[b] = n
		}
	}
	return out
}

func TestVirtualTreeExpandCheckKeyboard(t *testing.T) {
	data := fillTreeData()
	fillThemes(t, func(t *testing.T, th func() *theme.Theme) {
		var exp = NewSignal[[]string](nil)
		var chk = NewSignal[[]string](nil)
		cur := NewSignal[string]("")
		var w *VirtualTreeW
		d := fillDriver(th, func(c *Context) {
			w = VirtualTree(c, data).Expanded(exp).Checkable(chk).Current(cur).ExpandOnClick(false).Height(300).Show()
		})
		if w.VisibleCount() != 10 {
			t.Fatalf("visible = %d", w.VisibleCount())
		}
		r := mustFind(t, d, "switch:0")
		d.Click(r.Center())
		if w.VisibleCount() != 110 || len(exp.Peek()) != 1 {
			t.Fatalf("after expand visible=%d exp=%v", w.VisibleCount(), exp.Peek())
		}
		d.Click(mustFind(t, d, "switch:0-0").Center())
		if _, ok := d.Find("Dev 0-0-0"); !ok {
			t.Fatal("child row missing")
		}
		if f, e := w.Range(); e-f > 30 {
			t.Fatalf("built %d rows", e-f)
		}
		// Check a leaf: the parents turn half-checked.
		d.Click(mustFind(t, d, "check:0-0-1").Center())
		if len(chk.Peek()) != 1 || chk.Peek()[0] != "0-0-1" {
			t.Fatalf("chk = %v", chk.Peek())
		}
		half := w.HalfChecked()
		if len(half) != 2 {
			t.Fatalf("half = %v", half)
		}
		// Check the shop: every checkable child (99) plus the shop.
		d.Click(mustFind(t, d, "check:0-0").Center())
		if len(chk.Peek()) != 100 {
			t.Fatalf("checked %d keys", len(chk.Peek()))
		}
		// Uncheck a child: the shop drops to half-checked.
		d.Click(mustFind(t, d, "check:0-0-2").Center())
		if contains(chk.Peek(), "0-0") || len(chk.Peek()) != 98 {
			t.Fatalf("after uncheck %d keys, has parent %v", len(chk.Peek()), contains(chk.Peek(), "0-0"))
		}
		// Keyboard: click a row, then move down and select with Enter.
		d.ClickLabel("Zone 0")
		if cur.Peek() != "0" {
			t.Fatalf("cur = %q", cur.Peek())
		}
		d.Key(input.KeyDown, 0)
		d.Key(input.KeyEnter, 0)
		if cur.Peek() != "0-0" {
			t.Fatalf("keyboard cur = %q", cur.Peek())
		}
		d.Key(input.KeyLeft, 0) // collapse 0-0
		if contains(exp.Peek(), "0-0") {
			t.Fatalf("Left did not collapse: %v", exp.Peek())
		}
		d.Key(input.KeyEnd, 0)
		d.Key(input.KeyEnter, 0)
		if cur.Peek() != "9" {
			t.Fatalf("End+Enter cur = %q", cur.Peek())
		}
	})
}

func TestVirtualTreeStrictFilterLazy(t *testing.T) {
	fillThemes(t, func(t *testing.T, th func() *theme.Theme) {
		data := fillTreeData()
		var chk = NewSignal[[]string](nil)
		var exp = NewSignal[[]string](nil)
		q := NewSignal("")
		var w *VirtualTreeW
		d := fillDriver(th, func(c *Context) {
			w = VirtualTree(c, data).Expanded(exp).Checkable(chk).CheckStrictly().Filter(q.Get(c)).Height(300).Show()
		})
		q.Set("dev 3-42-7")
		d.Settle()
		// Matches: Dev 3-42-7 and Dev 3-42-70..79 plus their two ancestors.
		if w.VisibleCount() != 13 {
			t.Fatalf("filtered rows = %d", w.VisibleCount())
		}
		d.Click(mustFind(t, d, "check:3-42").Center())
		if len(chk.Peek()) != 1 || chk.Peek()[0] != "3-42" {
			t.Fatalf("strict check = %v", chk.Peek())
		}
		q.Set("")
		d.Settle()

		// Lazy loading.
		lazy := []TreeNode{{Key: "a", Title: "A"}, {Key: "b", Title: "B", IsLeaf: true}}
		calls := 0
		var lexp = NewSignal[[]string](nil)
		var lw *VirtualTreeW
		d2 := fillDriver(th, func(c *Context) {
			lw = VirtualTree(c, lazy).Expanded(lexp).LoadData(func(key string) bool {
				calls++
				if calls < 3 {
					return true
				}
				lazy[0].Children = []TreeNode{{Key: "a1", Title: "A1", IsLeaf: true}}
				return false
			}).Height(200).Show()
		})
		if _, ok := d2.Find("switch:b"); ok {
			t.Fatal("leaf must have no switcher")
		}
		d2.Click(mustFind(t, d2, "switch:a").Center())
		d2.Settle()
		if lw.VisibleCount() != 3 {
			t.Fatalf("lazy rows = %d (calls %d)", lw.VisibleCount(), calls)
		}
		if _, ok := d2.Find("A1"); !ok {
			t.Fatal("loaded child missing")
		}
	})
}

// BenchmarkVirtualTree100k measures a frame of a fully expanded 101k-node
// tree while scrolling.
func BenchmarkVirtualTree100k(b *testing.B) {
	data := fillTreeData()
	var exp = NewSignal[[]string](nil)
	treeWalk(data, func(n *TreeNode, _ []string) {
		if len(n.Children) > 0 {
			exp.Set(append(slices.Clone(exp.Peek()), n.Key))
		}
	})
	var chk = NewSignal[[]string](nil)
	d := NewDriver(func(c *Context) {
		VirtualTree(c, data).Expanded(exp).Checkable(chk).Height(500).Show()
	}, DriverOptions{Width: 900, Height: 700})
	d.Settle()
	r := fillMustFindB(b, d, "Zone 0")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dy := float32(60)
		if i%200 >= 100 {
			dy = -60
		}
		d.Inject(input.Scroll{Pos: r.Center(), DY: dy})
		d.Frame()
	}
}

func fillMustFindB(b *testing.B, d *Driver, label string) geom.Rect {
	r, ok := d.Find(label)
	if !ok {
		b.Fatalf("no %q", label)
	}
	return r
}

// Scrolling unchanged input must neither pin a new collection per build nor
// allocate in proportion to the 10,000 nodes outside the viewport.
func TestVirtualTreeScrollBounded(t *testing.T) {
	nodes := make([]TreeNode, 100)
	keys := make([]string, len(nodes))
	for g := range nodes {
		keys[g] = strconv.Itoa(g * 100)
		nodes[g] = TreeNode{Key: keys[g], Title: fmt.Sprintf("Group %d", g+1), Children: make([]TreeNode, 99)}
		for j := 1; j < 100; j++ {
			nodes[g].Children[j-1] = TreeNode{Key: strconv.Itoa(g*100 + j), Title: fmt.Sprintf("Item %d.%d", g+1, j)}
		}
	}
	expanded := NewSignal(keys)
	frame, last := 0, 0
	var w *VirtualTreeW
	d := NewDriver(func(c *Context) {
		c.WakeAt(c.Now())
		w = VirtualTree(c, nodes).Expanded(expanded).Height(600)
		if frame != last {
			last = frame
			w.ScrollToKey(strconv.Itoa(50 + frame))
		}
		w.Show()
	}, DriverOptions{Width: 800, Height: 600})
	defer d.Runner().Close()
	var before, after runtime.MemStats
	var mirrors int
	for frame = 0; frame <= 600; frame++ {
		d.Advance(time.Second / 60)
		d.Frame()
		if frame == 10 {
			mirrors = d.r.c.graph.MirrorCount()
			runtime.ReadMemStats(&before)
		}
		if frame > 10 && frame%10 == 0 {
			if n := d.r.c.graph.MirrorCount(); n != mirrors {
				t.Fatalf("frame %d: source mirrors grew from %d to %d", frame, mirrors, n)
			}
		}
		if frame > 0 {
			first, end := w.Range()
			if first > 50+frame || end <= 50+frame || end-first > 40 {
				t.Fatalf("frame %d: unexpected viewport [%d,%d)", frame, first, end)
			}
		}
	}
	runtime.ReadMemStats(&after)
	if avg := (after.TotalAlloc - before.TotalAlloc) / 590; avg > 512<<10 {
		t.Fatalf("scroll allocated %d bytes/frame", avg)
	}
}

func TestVirtualTreeScrollAfterInPlaceEdit(t *testing.T) {
	nodes := []TreeNode{{Key: "root", Children: []TreeNode{{Key: "a", Title: "A"}}}}
	expanded := NewSignal([]string{"root"})
	target := NewSignal("a")
	var w *VirtualTreeW
	d := NewDriver(func(c *Context) {
		w = VirtualTree(c, nodes).Expanded(expanded).ScrollToKey(target.Get(c)).Show()
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	nodes[0].Children[0] = TreeNode{Key: "b", Title: "B"}
	target.Set("b")
	d.Frame()
	if w.st.cursor != "b" {
		t.Fatalf("cursor after key change = %q", w.st.cursor)
	}
	nodes[0].Children = []TreeNode{{Key: "c", Title: "C"}, {Key: "d", Title: "D"}}
	target.Set("d")
	d.Frame()
	if w.st.cursor != "d" || w.VisibleCount() != 3 {
		t.Fatalf("cursor %q, visible %d", w.st.cursor, w.VisibleCount())
	}
}
