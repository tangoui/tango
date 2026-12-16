package ui

import (
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
)

func TestTreeSelectDataVersion(t *testing.T) {
	for _, mode := range []string{"single", "multiple", "checkable"} {
		t.Run(mode, func(t *testing.T) {
			type fixture struct {
				d        *Driver
				w        *TreeSelectW
				nodes    []TreeSelectNode
				val      *Signal[string]
				vals     *Signal[[]string]
				expanded *Signal[[]string]
				version  *Signal[int]
				changes  int
				update   *Signal[int]
			}
			makeFixture := func(versioned bool) *fixture {
				f := &fixture{nodes: []TreeSelectNode{
					{Label: "Parent", Value: "p", Children: []TreeSelectNode{{Label: "Alpha", Value: "a"}, {Label: "Beta", Value: "b"}, {Label: "Disabled", Value: "d", Disabled: true}}},
					{Label: "Other", Value: "o"},
				}, val: NewSignal(""), vals: NewSignal([]string(nil)), expanded: NewSignal([]string(nil)), version: NewSignal(0), update: NewSignal(0)}
				f.d = NewDriver(func(c *Context) {
					Column(c, func() {
						_ = f.update.Get(c)
						f.w = TreeSelect(c, f.val, f.nodes).ExpandedKeys(f.expanded).Searchable().Virtual(true).Width(240)
						if mode != "single" {
							f.w.Multiple(f.vals)
						}
						if mode == "checkable" {
							f.w.Checkable()
						}
						if versioned {
							f.w.DataVersion(f.version.Get(c))
						}
						if f.w.Changed() {
							f.changes++
						}
					})
				}, DriverOptions{Width: 600, Height: 500, Accessibility: true})
				return f
			}
			plain, cached := makeFixture(false), makeFixture(true)
			step := func(name string, act func(*fixture)) {
				t.Helper()
				act(plain)
				act(cached)
				snap := func(f *fixture) string {
					return componentFrame(f.d, f.val.Peek(), f.vals.Peek(), f.expanded.Peek(), f.w.Checked(), f.w.IsOpen(), f.w.st.active, f.changes, f.w.ExpandChanged())
				}
				if a, b := snap(plain), snap(cached); a != b {
					t.Fatalf("%s\nplain: %s\ncached: %s", name, a, b)
				}
			}
			step("mount", func(f *fixture) { f.d.Settle() })
			step("open", func(f *fixture) { f.d.Click(f.d.r.c.rects[f.w.n.id].Center()) })
			step("expand by keyboard", func(f *fixture) { f.d.Key(input.KeyRight, 0) })
			step("type search", func(f *fixture) { f.d.Type("Alp") })
			step("choose first leaf by keyboard", func(f *fixture) { f.d.Key(input.KeyDown, 0); f.d.Key(input.KeyEnter, 0) })
			if plain.changes != 1 {
				t.Fatalf("selection changes = %d", plain.changes)
			}
			step("reveal selection", func(f *fixture) {
				if !f.w.IsOpen() {
					f.d.Click(f.d.r.c.rects[f.w.n.id].Center())
				}
			})
			step("controlled collapse", func(f *fixture) { f.expanded.Set([]string{"o"}); f.d.Settle() })
			step("controlled expand in place", func(f *fixture) { f.expanded.Set([]string{"p"}); f.d.Settle() })
			step("live label and disabled", func(f *fixture) {
				f.nodes[0].Children[0].Label = "Alpine"
				f.nodes[0].Children[1].Disabled = true
				f.update.Set(f.update.Peek() + 1)
				f.d.Settle()
			})
			step("replace same-length slice", func(f *fixture) {
				f.nodes = slices.Clone(f.nodes)
				f.nodes[1] = TreeSelectNode{Label: "Replaced", Value: "r"}
				f.update.Set(f.update.Peek() + 1)
				f.d.Settle()
			})
			newChild := TreeSelectNode{Label: "Added", Value: "added"}
			cached.nodes[0].Children = append(cached.nodes[0].Children, newChild)
			cached.update.Set(cached.update.Peek() + 1)
			cached.d.Settle()
			if _, ok := cached.d.Find("Added"); ok {
				t.Fatal("in-place child changed cached rows")
			}
			step("version bump", func(f *fixture) {
				if f == plain {
					f.nodes[0].Children = append(f.nodes[0].Children, newChild)
				}
				f.version.Set(f.version.Peek() + 1)
				f.update.Set(f.update.Peek() + 1)
				f.d.Settle()
			})
			if _, ok := cached.d.Find("Added"); !ok {
				t.Fatal("version bump did not refresh rows")
			}
		})
	}
}

func TestTreeSelectDataVersionFilterAndLoad(t *testing.T) {
	nodes := NewSignal([]TreeSelectNode{{Label: "Parent", Value: "p"}})
	var value = NewSignal[string]("")
	version, calls := NewSignal(0), 0
	filter := NewSignal[func(string, TreeSelectNode) bool](nil)
	d, w := tsDriver(func(c *Context) *TreeSelectW {
		return TreeSelect(c, value, nodes.Get(c)).DataVersion(version.Get(c)).FilterTreeNode(filter.Get(c)).LoadData(func(v string) bool {
			calls++
			return true
		}).Open()
	})
	d.Key(input.KeyRight, 0)
	d.Frame()
	if calls == 0 {
		t.Fatal("LoadData was not polled")
	}
	nodes.Peek()[0].Children = []TreeSelectNode{{Label: "Child", Value: "c", IsLeaf: true}}
	nodes.Set(nodes.Peek())
	d.Frame()
	if _, ok := d.Find("Child"); ok {
		t.Fatal("unversioned load result became visible")
	}
	version.Set(version.Peek() + 1)
	d.Frame()
	if _, ok := d.Find("Child"); !ok {
		t.Fatal("versioned load result did not appear")
	}
	(*w).box.st.query = "Child"
	nodes.Set(nodes.Peek())
	d.Frame()
	nodes.Peek()[0].Children[0].Label = "Renamed"
	nodes.Set(nodes.Peek())
	d.Frame()
	if _, ok := d.Find("Renamed"); !ok {
		t.Fatal("cached search should keep the match and show its label live")
	}
	version.Set(version.Peek() + 1)
	d.Frame()
	if _, ok := d.Find("Renamed"); ok {
		t.Fatal("version bump did not refresh default search match")
	}
	filter.Set(func(_ string, _ TreeSelectNode) bool { return false })
	d.Frame()
	filter.Set(func(_ string, nd TreeSelectNode) bool { return nd.Value == "c" })
	d.Frame()
	if _, ok := d.Find("Renamed"); !ok {
		t.Fatal("custom predicate did not observe changed closure state")
	}
}

var tsTestTree = []TreeSelectNode{
	{Label: "浙江省", Value: "zj", Children: []TreeSelectNode{
		{Label: "杭州市", Value: "hz", Children: []TreeSelectNode{
			{Label: "西湖区", Value: "xh"}, {Label: "余杭区", Value: "yh"}, {Label: "滨江区", Value: "bj", Disabled: true},
		}},
		{Label: "宁波市", Value: "nb"},
	}},
	{Label: "北京市", Value: "bjs"},
}

func tsDriver(build func(c *Context) *TreeSelectW) (*Driver, **TreeSelectW) {
	var w *TreeSelectW
	d := NewDriver(func(c *Context) {
		Column(c, func() { w = build(c) })
	}, DriverOptions{Width: 600, Height: 500})
	d.Frame()
	return d, &w
}

func TestEntryTreeSelectExpandAndPick(t *testing.T) {
	v := NewSignal[string]("")
	changed := 0
	d, w := tsDriver(func(c *Context) *TreeSelectW {
		ts := TreeSelect(c, v, tsTestTree).Width(240)
		if ts.Changed() {
			changed++
		}
		return ts
	})
	d.Click(d.r.c.rects[(*w).n.id].Center())
	if !(*w).IsOpen() {
		t.Fatal("click did not open")
	}
	if _, ok := d.Find("杭州市"); ok {
		t.Fatal("collapsed child visible")
	}
	r := mustFind(t, d, "浙江省")
	d.Click(geom.Pt(r.X+12, r.Y+r.H/2))
	if _, ok := d.Find("杭州市"); !ok || v.Peek() != "" {
		t.Fatalf("switcher should expand without selecting (v=%q)", v.Peek())
	}
	d.ClickLabel("宁波市")
	if v.Peek() != "nb" || changed != 1 || (*w).IsOpen() {
		t.Fatalf("v=%q changed=%d open=%v", v.Peek(), changed, (*w).IsOpen())
	}
	// Reopening reveals the selected node; disabled nodes cannot be picked.
	d.Click(d.r.c.rects[(*w).n.id].Center())
	r = mustFind(t, d, "杭州市")
	d.Click(geom.Pt(r.X+30, r.Y+r.H/2))
	d.ClickLabel("滨江区")
	if v.Peek() != "nb" {
		t.Fatalf("disabled node selected: %q", v.Peek())
	}
}

func TestEntryTreeSelectKeyboard(t *testing.T) {
	v := NewSignal[string]("")
	d, w := tsDriver(func(c *Context) *TreeSelectW { return TreeSelect(c, v, tsTestTree) })
	d.EnableAccessibility()
	snap := func(step string) { perfDebtFrame(t, d, step, v.Peek(), (*w).IsOpen(), (*w).st.active) }
	d.Click(d.r.c.rects[(*w).n.id].Center()) // open + focus
	snap("mouse open")
	d.Key(input.KeyEscape, 0)
	snap("escape")
	if (*w).IsOpen() {
		t.Fatal("escape did not close")
	}
	d.Key(input.KeyDown, 0) // open, active = 浙江省
	snap("keyboard open")
	if !(*w).IsOpen() {
		t.Fatal("down did not open")
	}
	d.Key(input.KeyRight, 0) // expand 浙江省
	snap("expand root")
	d.Key(input.KeyRight, 0) // move to 杭州市
	snap("move to child")
	d.Key(input.KeyRight, 0) // expand 杭州市
	snap("expand child")
	d.Key(input.KeyDown, 0) // 西湖区
	snap("move to leaf")
	d.Key(input.KeyEnter, 0)
	snap("choose leaf")
	if v.Peek() != "xh" {
		t.Fatalf("v = %q", v.Peek())
	}
	d.Key(input.KeyDown, 0) // reopen on 西湖区
	d.Key(input.KeyLeft, 0) // to parent 杭州市
	d.Key(input.KeyLeft, 0) // collapse 杭州市
	snap("collapse parent")
	if _, ok := d.Find("西湖区"); ok {
		t.Fatal("left did not collapse")
	}
	d.Key(input.KeyEnter, 0)
	snap("choose parent")
	if v.Peek() != "hz" {
		t.Fatalf("v = %q", v.Peek())
	}
}

func TestEntryTreeSelectCheckable(t *testing.T) {
	v := NewSignal[string]("")
	var vals = NewSignal[[]string](nil)
	d, w := tsDriver(func(c *Context) *TreeSelectW {
		return TreeSelect(c, v, tsTestTree).Multiple(vals).Checkable().DefaultExpandAll().Width(400)
	})
	d.Click(d.r.c.rects[(*w).n.id].Center())
	d.ClickLabel("杭州市")
	if len(vals.Peek()) != 2 || !contains(vals.Peek(), "xh") || !contains(vals.Peek(), "yh") {
		t.Fatalf("parent check should check enabled leaves: %v", vals.Peek())
	}
	set := (*w).valueSet()
	if st := (*w).checkState(tsFind(tsTestTree, "zj"), set); st != tsHalf {
		t.Fatalf("province state = %d, want half", st)
	}
	if st := (*w).checkState(tsFind(tsTestTree, "hz"), set); st != tsOn {
		t.Fatalf("city state = %d, want on", st)
	}
	d.ClickLabel("宁波市")
	if st := (*w).checkState(tsFind(tsTestTree, "zj"), (*w).valueSet()); st != tsOn || !(*w).IsOpen() {
		t.Fatalf("province state = %d open=%v", st, (*w).IsOpen())
	}
	d.ClickLabel("浙江省") // fully checked -> uncheck all
	if len(vals.Peek()) != 0 {
		t.Fatalf("uncheck parent: %v", vals.Peek())
	}
}

func TestEntryTreeSelectSearchKeepsAncestors(t *testing.T) {
	v := NewSignal[string]("")
	d, w := tsDriver(func(c *Context) *TreeSelectW { return TreeSelect(c, v, tsTestTree).Searchable() })
	d.EnableAccessibility()
	d.Click(d.r.c.rects[(*w).n.id].Center())
	perfDebtFrame(t, d, "open searchable", v.Peek(), (*w).IsOpen())
	d.Type("西湖")
	perfDebtFrame(t, d, "filter", v.Peek(), (*w).IsOpen())
	rows := (*w).rows()
	if len(rows) != 3 || rows[0].nd.Value != "zj" || rows[1].nd.Value != "hz" || rows[2].nd.Value != "xh" || !rows[2].match {
		t.Fatalf("rows = %+v", rows)
	}
	if _, ok := d.Find("北京市"); ok {
		t.Fatal("non-matching node shown")
	}
	d.Key(input.KeyDown, 0)
	d.Key(input.KeyDown, 0)
	d.Key(input.KeyEnter, 0)
	if v.Peek() != "xh" {
		t.Fatalf("v = %q", v.Peek())
	}
}

func TestTreeSelectVirtualFrameSequence(t *testing.T) {
	nodes := NewSignal(perfCollTreeSelectNodes(300))
	value := NewSignal[string]("")
	var w *TreeSelectW
	d := NewDriver(func(c *Context) {
		w = TreeSelect(c, value, nodes.Get(c)).DefaultExpandAll().Virtual(true)
	}, DriverOptions{Width: 600, Height: 500, Accessibility: true})
	snap := func(step string) { perfDebtFrame(t, d, step, value.Peek(), w.IsOpen(), w.st.active) }
	d.Settle()
	d.Click(d.r.c.rects[w.n.id].Center())
	snap("open virtual tree")
	panel := d.r.c.rects[w.box.listID]
	d.Move(panel.Center())
	d.Scroll(panel.Center(), 1700)
	d.Settle()
	snap("scroll")
	d.Key(input.KeyEnd, 0)
	d.Settle()
	children := nodes.Peek()[2].Children
	last := &children[len(children)-1]
	last.Label = "renamed last item"
	nodes.Set(nodes.Peek())
	d.Frame()
	snap("end and rename")
	if _, ok := d.Find(last.Label); !ok {
		t.Fatal("last row did not show the changed label")
	}
	d.Key(input.KeyEnter, 0)
	snap("pick last row")
	if value.Peek() != last.Value || w.IsOpen() {
		t.Fatalf("value = %q, open = %v", value.Peek(), w.IsOpen())
	}
}

func TestEntryTreeSelectChipsAndDisabled(t *testing.T) {
	v := NewSignal[string]("")
	vals := NewSignal[[]string]([]string{"xh", "nb", "bjs"})
	d, w := tsDriver(func(c *Context) *TreeSelectW {
		return TreeSelect(c, v, tsTestTree).Multiple(vals).MaxTagCount(2).Width(400)
	})
	if _, ok := d.Find("+ 1 ..."); !ok {
		t.Fatal("collapsed chip missing")
	}
	r := mustFind(t, d, "西湖区")
	d.Click(geom.Pt(r.Right()-10, r.Y+r.H/2))
	if len(vals.Peek()) != 2 || vals.Peek()[0] != "nb" {
		t.Fatalf("chip close: %v", vals.Peek())
	}
	_ = w
	d2, w2 := tsDriver(func(c *Context) *TreeSelectW { return TreeSelect(c, v, tsTestTree).Disabled(true) })
	d2.Click(d2.r.c.rects[(*w2).n.id].Center())
	if (*w2).IsOpen() {
		t.Fatal("disabled tree select opened")
	}
}

// TreeSelect shares the selector shell: Backspace on an empty search
// removes the last tag like MultiSelect.
func TestEntryTreeSelectBackspaceRemovesTag(t *testing.T) {
	v := NewSignal[string]("")
	vals := NewSignal[[]string]([]string{"xh", "nb"})
	d, w := tsDriver(func(c *Context) *TreeSelectW {
		return TreeSelect(c, v, tsTestTree).Multiple(vals).Searchable().Width(400)
	})
	d.Click(d.r.c.rects[(*w).n.id].Center())
	if !(*w).IsOpen() {
		t.Fatal("click did not open")
	}
	d.Key(input.KeyBackspace, 0)
	if len(vals.Peek()) != 1 || vals.Peek()[0] != "xh" {
		t.Fatalf("backspace: %v", vals.Peek())
	}
	d.Type("宁")
	d.Key(input.KeyBackspace, 0) // deletes the typed text, not a tag
	if len(vals.Peek()) != 1 {
		t.Fatalf("backspace while typing removed a tag: %v", vals.Peek())
	}
}
