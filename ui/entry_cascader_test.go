package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
)

var casTestOpts = []CascaderOption{
	{Label: "浙江", Value: "zj", Children: []CascaderOption{
		{Label: "杭州", Value: "hz", Children: []CascaderOption{{Label: "西湖", Value: "xh"}, {Label: "滨江", Value: "bj"}}},
		{Label: "宁波", Value: "nb"},
		{Label: "温州", Value: "wz", Disabled: true},
	}},
	{Label: "江苏", Value: "js", Children: []CascaderOption{{Label: "南京", Value: "nj"}}},
}

func TestEntryCascaderClickPath(t *testing.T) {
	var val = NewSignal[[]string](nil)
	var w *CascaderW
	d := driver(func(c *Context) {
		Column(c, func() {
			w = Cascader(c, val, casTestOpts).Placeholder("地区").Width(200)
		}, layout.Pad(20))
	})
	d.Frame()
	d.ClickLabel("地区")
	if !w.IsOpen() {
		t.Fatal("not open")
	}
	d.ClickLabel("浙江")
	d.ClickLabel("杭州")
	if len(val.Peek()) != 0 {
		t.Fatal("non-leaf selected without ChangeOnSelect")
	}
	d.ClickLabel("滨江")
	if casKey(val.Peek()) != casKey([]string{"zj", "hz", "bj"}) || w.IsOpen() {
		t.Fatalf("val=%v open=%v", val.Peek(), w.IsOpen())
	}
	if w.box.single != "浙江 / 杭州 / 滨江" {
		t.Fatalf("display %q", w.box.single)
	}
	// Reopen: expanded path follows the value.
	d.ClickLabel("地区")
	if _, ok := d.Find("西湖"); !ok {
		t.Fatal("reopen should expand to value")
	}
	d.Click(geom.Pt(590, 390))
	if w.IsOpen() {
		t.Fatal("outside click")
	}
}

func TestEntryCascaderKeyboard(t *testing.T) {
	var val = NewSignal[[]string](nil)
	var w *CascaderW
	d := driver(func(c *Context) {
		w = Cascader(c, val, casTestOpts).Placeholder("地区").Width(200)
	})
	d.Frame()
	d.ClickLabel("地区")
	d.Key(input.KeyDown, 0) // 浙江
	d.Key(input.KeyRight, 0)
	if w.st.kcol != 1 || casKey(w.st.path) != casKey([]string{"zj", "hz"}) {
		t.Fatalf("right: %v col %d", w.st.path, w.st.kcol)
	}
	d.Key(input.KeyDown, 0) // 宁波
	d.Key(input.KeyDown, 0) // skips 温州 -> 杭州
	if w.st.path[1] != "hz" {
		t.Fatalf("down wrap/skip: %v", w.st.path)
	}
	d.Key(input.KeyDown, 0) // 宁波 (leaf)
	d.Key(input.KeyEnter, 0)
	if casKey(val.Peek()) != casKey([]string{"zj", "nb"}) {
		t.Fatalf("enter: %v", val.Peek())
	}
	d.Key(input.KeyDown, 0) // reopen
	d.Key(input.KeyLeft, 0)
	if w.st.kcol != 0 {
		t.Fatal("left")
	}
}

func TestEntryCascaderMultipleHalfCheck(t *testing.T) {
	var val = NewSignal[[]string](nil)
	var multi = NewSignal[[][]string](nil)
	var w *CascaderW
	d := driver(func(c *Context) {
		w = Cascader(c, val, casTestOpts).Multiple(multi).Placeholder("多选").Width(300)
	})
	d.Frame()
	d.ClickLabel("多选")
	d.ClickLabel("浙江") // label click on non-leaf expands
	if len(multi.Peek()) != 0 {
		t.Fatal("expanding should not check")
	}
	d.ClickLabel("宁波") // leaf toggles
	if len(multi.Peek()) != 1 {
		t.Fatalf("leaf: %v", multi.Peek())
	}
	all, some := casCheckState(casTestOpts[0], []string{"zj"}, w.checked())
	if all || !some {
		t.Fatal("parent should be half checked")
	}
	r := mustFind(t, d, "杭州")
	d.Click(geom.Pt(r.X+14, r.Y+r.H/2)) // checkbox
	if len(multi.Peek()) != 3 {
		t.Fatalf("subtree check: %v", multi.Peek())
	}
	all, _ = casCheckState(casTestOpts[0], []string{"zj"}, w.checked())
	if !all {
		t.Fatal("all enabled leaves checked -> parent checked (disabled ignored)")
	}
	if _, ok := d.Find("浙江"); !ok {
		t.Fatal("collapsed chip missing")
	}
	labels, _ := w.chips()
	if len(labels) != 1 || labels[0] != "浙江" {
		t.Fatalf("chips: %v", labels)
	}
}

func TestEntryCascaderSearch(t *testing.T) {
	var val = NewSignal[[]string](nil)
	d := driver(func(c *Context) {
		Cascader(c, val, casTestOpts).Placeholder("搜索").Searchable().Width(300)
	})
	d.Frame()
	d.ClickLabel("搜索")
	d.Type("京")
	if _, ok := d.Find("江苏 / 南京"); !ok {
		t.Fatal("flattened result missing")
	}
	if _, ok := d.Find("浙江 / 宁波"); ok {
		t.Fatal("search did not filter")
	}
	d.Key(input.KeyEnter, 0)
	if casKey(val.Peek()) != casKey([]string{"js", "nj"}) {
		t.Fatalf("search pick: %v", val.Peek())
	}
}

func TestCascaderEmptyColumnsIgnoreArrowKeys(t *testing.T) {
	for _, component := range []string{"Cascader", "CascaderPanel"} {
		for _, arrow := range []struct {
			name string
			key  input.Key
		}{{"Up", input.KeyUp}, {"Down", input.KeyDown}} {
			t.Run(component+"/"+arrow.name, func(t *testing.T) {
				var value = NewSignal[[]string](nil)
				var dropdown *CascaderW
				var focus ID
				d := newPerfDriver(func(c *Context) {
					if component == "Cascader" {
						dropdown = Cascader(c, value, nil).Open()
					} else {
						focus = CascaderPanel(c, value, nil).ID()
					}
				}, false)
				d.Frame()
				if dropdown != nil {
					if !dropdown.IsOpen() || dropdown.box.ed == nil {
						t.Fatal("Cascader did not open with a focusable trigger")
					}
					focus = dropdown.box.ed.id
				}
				if focus == 0 {
					t.Fatal("missing focus target")
				}
				d.r.c.SetFocus(focus)
				defer func() {
					if p := recover(); p != nil {
						t.Errorf("empty root options panicked on %s: %v", arrow.name, p)
					}
				}()
				d.Key(arrow.key, 0)
			})
		}
	}
}
