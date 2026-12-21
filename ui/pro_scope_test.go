package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
)

func countProInteraction(d *Driver, action func()) (scopeStats, uint64) {
	root := d.r.c.rootScope
	before := root.runs
	var stats scopeStats
	root.stats = &stats
	action()
	root.stats = nil
	return stats, root.runs - before
}

func TestProListSelectionScopeCount(t *testing.T) {
	measure := func(n int) (scopeStats, uint64) {
		rows := make([]string, n)
		for i := range rows {
			rows[i] = fmt.Sprintf("Item %d", i)
		}
		selected := NewSignal([]string(nil))
		d := NewDriver(func(c *Context) {
			Text(c, "Sibling")
			ProList(c, rows, ProListMetas[string]{Title: func(row string) string { return row }}).
				RowKey(func(row string) string { return row }).Selection(selected).Show()
		}, DriverOptions{Width: 640, Height: 400, Accessibility: true})
		defer d.Runner().Close()
		d.Settle()
		check, ok := d.A11yFind(a11y.RoleCheckbox, "Item 0")
		if !ok {
			t.Fatal("first checkbox missing")
		}
		stats, root := countProInteraction(d, func() {
			d.Click(geom.R(check.Bounds.X, check.Bounds.Y, check.Bounds.W, check.Bounds.H).Center())
		})
		if got := selected.Peek(); !slices.Equal(got, []string{"Item 0"}) {
			t.Fatalf("selected = %v, want [Item 0]", got)
		}
		return stats, root
	}
	small, rootSmall := measure(100)
	large, rootLarge := measure(1000)
	t.Logf("100 items: %+v, page runs %d. 1000 items: %+v, page runs %d", small, rootSmall, large, rootLarge)
	if small != large || rootSmall != 0 || rootLarge != 0 {
		t.Fatalf("100 items: %+v, page runs %d. 1000 items: %+v, page runs %d", small, rootSmall, large, rootLarge)
	}
}

func TestProListSelectionResultAndRebinding(t *testing.T) {
	first := NewSignal([]string(nil))
	second := NewSignal([]string{"Second"})
	binding := NewSignal(first)
	var changes int
	d := NewDriver(func(c *Context) {
		p := ProList(c, []string{"First", "Second"}, ProListMetas[string]{Title: func(row string) string { return row }}).
			RowKey(func(row string) string { return row }).Selection(binding.Get(c)).Show()
		if p.SelectionChanged() {
			changes++
		}
	}, DriverOptions{Width: 640, Height: 400, Accessibility: true})
	defer d.Runner().Close()
	d.Settle()
	check := func(label string, selected bool) geom.Point {
		t.Helper()
		node, ok := d.A11yFind(a11y.RoleCheckbox, label)
		if !ok || node.States.Has(a11y.Checked) != selected {
			t.Fatalf("%q checkbox: %+v, want checked = %v", label, node, selected)
		}
		return geom.R(node.Bounds.X, node.Bounds.Y, node.Bounds.W, node.Bounds.H).Center()
	}
	d.Click(check("First", false))
	check("First", true)
	if changes != 1 || !slices.Equal(first.Peek(), []string{"First"}) {
		t.Fatalf("selection changes = %d, first binding = %v", changes, first.Peek())
	}
	binding.Set(second)
	d.Settle()
	check("First", false)
	check("Second", true)
	if err := d.ClickLabel(ZhCN.ProTable.ClearSelection); err != nil {
		t.Fatal(err)
	}
	check("Second", false)
	if changes != 2 || len(second.Peek()) != 0 || !slices.Equal(first.Peek(), []string{"First"}) {
		t.Fatalf("selection changes = %d, bindings = %v / %v", changes, first.Peek(), second.Peek())
	}
}

func TestProFormFieldScopeCount(t *testing.T) {
	measure := func(n int) (scopeStats, uint64) {
		fields := make([]ProField, n)
		for i := range fields {
			fields[i] = ProField{Key: fmt.Sprintf("field-%d", i), Label: fmt.Sprintf("Field %d", i), ValueType: ValueText}
		}
		values := NewSignal(ProValues{})
		d := NewDriver(func(c *Context) {
			Text(c, "Sibling")
			ProForm(c, fields).Values(values).Show()
		}, DriverOptions{Width: 640, Height: 400, Accessibility: true})
		defer d.Runner().Close()
		d.Settle()
		edit, ok := d.A11yFind(a11y.RoleTextbox, "Field 0")
		if !ok {
			t.Fatal("first field missing")
		}
		d.Click(geom.R(edit.Bounds.X, edit.Bounds.Y, edit.Bounds.W, edit.Bounds.H).Center())
		stats, root := countProInteraction(d, func() { d.Type("a") })
		if got := values.Peek().String("field-0"); got != "a" {
			t.Fatalf("field = %q, want a", got)
		}
		return stats, root
	}
	small, rootSmall := measure(10)
	large, rootLarge := measure(100)
	t.Logf("10 fields: %+v, page runs %d. 100 fields: %+v, page runs %d", small, rootSmall, large, rootLarge)
	if small != large || rootSmall != 0 || rootLarge != 0 {
		t.Fatalf("10 fields: %+v, page runs %d. 100 fields: %+v, page runs %d", small, rootSmall, large, rootLarge)
	}
}

func checkProTableFullFrame(t *testing.T, d *Driver) {
	t.Helper()
	before := slices.Clone(d.Settle().Pix)
	d.Runner().Invalidate()
	if after := d.Settle(); !slices.Equal(before, after.Pix) {
		t.Error("retained table frame differs from a full rebuild")
	}
}

type proScopeRow struct {
	key, name, group string
	rank             int
}

func TestEditableProTableCellScopeCount(t *testing.T) {
	measure := func(n int) (scopeStats, uint64) {
		rows := make([]proScopeRow, n)
		for i := range rows {
			rows[i] = proScopeRow{key: fmt.Sprint(i), name: fmt.Sprintf("Name %d", i)}
		}
		var renders []string
		var sets int
		d := NewDriver(func(c *Context) {
			EditableProTable(c, []ProColumn[proScopeRow]{
				{Key: "name", Title: "Name", Value: func(r proScopeRow) any { return r.name },
					Editor: &ProField{Required: true},
					Set:    func(r *proScopeRow, v any) { r.name = v.(string); sets++ }},
				{Key: "key", Title: "Key", Render: func(r proScopeRow, _ int) {
					renders = append(renders, r.key)
					Text(c, r.key)
				}},
			}, &rows).RowKey(func(r proScopeRow) string { return r.key }).Multiple().NoDelete().Show()
		}, DriverOptions{Width: 650, Height: 400, Accessibility: true})
		defer d.Runner().Close()
		d.Settle()
		renders = nil
		stats, page := countProInteraction(d, func() {
			p2eClickInRow(t, d, "0", ZhCN.Edit)
			editor, ok := d.A11yFind(a11y.RoleTextbox, "Name")
			if !ok {
				t.Fatal("name editor missing")
			}
			d.Click(geom.R(editor.Bounds.X, editor.Bounds.Y, editor.Bounds.W, editor.Bounds.H).Center())
			d.Key(input.KeyEnd, 0)
			d.Type("x")
			p2eClickInRow(t, d, "0", ZhCN.Save)
		})
		if rows[0].name != "Name 0x" || sets == 0 {
			t.Fatalf("row was not saved through Set: %+v, Set calls %d", rows[0], sets)
		}
		t.Logf("%d rows: %+v, page runs %d, body renders %d", n, stats, page, len(renders))
		for i, key := range renders {
			if key != "0" {
				t.Errorf("%d rows: render %d rebuilt unaffected row %q", n, i, key)
				break
			}
		}
		checkProTableFullFrame(t, d)
		return stats, page
	}
	small, smallPage := measure(100)
	large, largePage := measure(1000)
	if small != large || smallPage != 0 || largePage != 0 {
		t.Fatalf("100 rows: %+v, page %d; 1000 rows: %+v, page %d", small, smallPage, large, largePage)
	}
}

func TestProTableRequestScopeCount(t *testing.T) {
	for _, action := range []string{"sort", "filter"} {
		t.Run(action, func(t *testing.T) {
			measure := func(n int) (scopeStats, uint64) {
				rows := make([]proScopeRow, n)
				for i := range rows {
					rows[i] = proScopeRow{key: fmt.Sprint(i), name: fmt.Sprintf("Name %d", i), group: "keep", rank: i}
				}
				rows[2].rank, rows[3].rank = 3, 2
				rows[2].group, rows[3].group = "omit", "omit"
				var rendered []string
				var last ProRequest
				var table *ProTableW[proScopeRow]
				d := NewDriver(func(c *Context) {
					table = ProTable(c, []ProColumn[proScopeRow]{
						{Key: "rank", Title: "Rank", Sortable: true, Render: func(r proScopeRow, _ int) {
							rendered = append(rendered, r.key)
							Text(c, r.name)
						}},
						{Key: "group", Title: "Group", Filterable: true,
							Value:     func(r proScopeRow) any { return r.group },
							ValueEnum: []ProEnum{{Value: "keep", Label: "Keep"}, {Value: "omit", Label: "Omit"}}},
					}).RowKey(func(r proScopeRow) string { return r.key }).NoOptions().NoSearch().PageSize(4).
						Request(func(req ProRequest, done func(ProResult[proScopeRow])) {
							last = req
							result := slices.Clone(rows)
							if len(req.Sort) > 0 {
								slices.SortFunc(result, func(a, b proScopeRow) int { return a.rank - b.rank })
							}
							if groups := req.Filters["group"]; len(groups) > 0 {
								result = slices.DeleteFunc(result, func(row proScopeRow) bool {
									return !slices.Contains(groups, row.group)
								})
							}
							done(ProResult[proScopeRow]{Rows: result[:req.PageSize], Total: len(result)})
						}).Show()
				}, DriverOptions{Width: 850, Height: 420})
				defer d.Runner().Close()
				d.Settle()
				click := func(label string) {
					t.Helper()
					if err := d.ClickLabel(label); err != nil {
						t.Fatal(err)
					}
				}
				rendered = nil
				stats, page := countProInteraction(d, func() {
					if action == "sort" {
						click("Rank")
					} else {
						click("group")
						click("Keep")
						click(ZhCN.OK)
					}
					d.Settle()
				})
				want := []string{"0", "1", "3", "2"}
				if action == "sort" && !slices.Equal(last.Sort, []SortState{{"rank", SortAsc}}) {
					t.Fatalf("sort request = %+v", last)
				}
				if action == "filter" {
					want = []string{"0", "1", "4", "5"}
					if !slices.Equal(last.Filters["group"], []string{"keep"}) {
						t.Fatalf("filter request = %+v", last)
					}
				}
				current := table.Rows()
				var got []string
				for _, row := range current {
					got = append(got, row.key)
				}
				if !slices.Equal(got, want) {
					t.Fatalf("result rows = %v, want %v", got, want)
				}
				t.Logf("%d rows: %+v, page runs %d, render keys %v", n, stats, page, rendered)
				for _, key := range rendered {
					if key == "0" || key == "1" || !slices.Contains(want, key) {
						t.Errorf("%d rows: unaffected row %q rendered", n, key)
						break
					}
				}
				checkProTableFullFrame(t, d)
				return stats, page
			}
			small, smallPage := measure(100)
			large, largePage := measure(1000)
			if small != large || smallPage != 0 || largePage != 0 {
				t.Fatalf("100 rows: %+v, page %d; 1000 rows: %+v, page %d", small, smallPage, large, largePage)
			}
		})
	}
}
