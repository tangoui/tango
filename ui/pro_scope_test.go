package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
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
