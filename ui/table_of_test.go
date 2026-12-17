package ui

import (
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/layout"
)

func TestTableOfUpdateRerunsOnlyRow(t *testing.T) {
	items := NewCollection(widgetEntries(1_000, "old")...)
	var runs []int
	d := NewDriver(func(c *Context) {
		TableOf(c, []TableColumn{{Title: "Value", Key: "value"}}, items).
			CellOf(func(_ int, key, value any) {
				runs = append(runs, key.(int))
				Text(c, value.(string))
			}).ScrollY(240).RowHeight(30).Virtual().Show()
	}, DriverOptions{Width: 480, Height: 300})
	defer d.Runner().Close()
	d.Settle()
	runs = nil
	items.Update(2, "table edit")
	d.Settle()
	if !slices.Equal(runs, []int{2}) {
		t.Fatalf("table rebuilt rows %v", runs)
	}
	if _, ok := d.FindText("table edit"); !ok {
		t.Fatal("updated table cell is missing")
	}
}

func TestSameCollectionInTwoWidgets(t *testing.T) {
	items := NewCollection(widgetEntries(5, "old")...)
	var tableRows, listRows []int
	d := NewDriver(func(c *Context) {
		Row(c, func() {
			Column(c, func() {
				TableOf(c, []TableColumn{{Title: "Value", Key: "value"}}, items).
					CellOf(func(_ int, key, value any) {
						tableRows = append(tableRows, key.(int))
						Text(c, "table "+value.(string))
					}).Show()
			}, layout.W(210))
			Column(c, func() {
				ListOf(c, items, func(key int, value string) {
					listRows = append(listRows, key)
					Text(c, "list "+value)
				}).Show()
			}, layout.W(210))
		})
	}, DriverOptions{Width: 480, Height: 320})
	defer d.Runner().Close()
	d.Settle()
	tableRows, listRows = nil, nil
	items.Update(1, "edit")
	d.Settle()
	if !slices.Equal(tableRows, []int{1}) || !slices.Equal(listRows, []int{1}) {
		t.Fatalf("built table rows %v and list rows %v", tableRows, listRows)
	}
	for _, text := range []string{"table edit", "list edit"} {
		if _, ok := d.FindText(text); !ok {
			t.Errorf("%q is missing", text)
		}
	}
}
