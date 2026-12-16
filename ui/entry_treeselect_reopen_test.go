package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/input"
)

func TestTreeSelectReopensByPointerAfterSearchSelection(t *testing.T) {
	var value = NewSignal[string]("")
	nodes := []TreeSelectNode{{Label: "Alpha", Value: "a"}, {Label: "Beta", Value: "b"}}
	d, w := tsDriver(func(c *Context) *TreeSelectW {
		return TreeSelect(c, value, nodes).Searchable().Width(240)
	})
	clickTrigger := func() {
		d.Click(d.r.c.rects[(*w).box.ed.id].Center())
	}
	clickTrigger()
	d.Type("Alp")
	d.Key(input.KeyEnter, 0)
	if value.Peek() != "a" || (*w).IsOpen() {
		t.Fatalf("search selection: value = %q, open = %v", value.Peek(), (*w).IsOpen())
	}
	clickTrigger()
	if !(*w).IsOpen() {
		t.Fatal("click did not reopen the dropdown")
	}
	if _, ok := d.Find("Beta"); !ok {
		t.Fatal("reopened dropdown is still filtered")
	}
}
