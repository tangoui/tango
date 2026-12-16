package ui

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
)

func TestProFormValuesCopyOnWrite(t *testing.T) {
	values := NewSignal(ProValues{"name": "a"})
	before := values.Peek()
	fields := []ProField{{Key: "name", Label: "Name", ValueType: ValueText}}
	d := NewDriver(func(c *Context) {
		ProForm(c, fields).Values(values).Show()
	}, DriverOptions{Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	field := mustNode(t, d, a11y.RoleTextbox, "Name")
	r := field.Bounds
	d.Click(geom.Pt(r.X+r.W/2, r.Y+r.H/2))
	d.Type("b")
	if before["name"] != "a" || values.Peek()["name"] != "ab" {
		t.Fatalf("old=%v new=%v", before, values.Peek())
	}
}

func TestTableSelectionSignalSharedWithToolbar(t *testing.T) {
	selected := NewSignal([]string(nil))
	rootRuns := 0
	d := NewDriver(func(c *Context) {
		rootRuns++
		Scope(c, "toolbar", func() {
			Text(c, fmt.Sprintf("selected=%d", len(selected.Get(c))))
		})
		Scope(c, "table", func() {
			Table(c, []TableColumn{{Title: "Name", Text: strconv.Itoa}}, 2).
				RowKey(strconv.Itoa).SelectedKeys(selected).Show()
		})
	}, DriverOptions{Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	box := mustNode(t, d, a11y.RoleCheckbox, locFmt(ZhCN.Table.SelectRowFmt, 1))
	r := box.Bounds
	d.Click(geom.Pt(r.X+r.W/2, r.Y+r.H/2))
	if _, ok := d.FindText("selected=1"); !ok || rootRuns != 1 {
		t.Fatalf("selection=%v root runs=%d", selected.Peek(), rootRuns)
	}
}
