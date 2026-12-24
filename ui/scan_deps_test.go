package ui

import (
	"fmt"
	"testing"
)

// TestGroupedListyTracksOrderOnce: building the height index of a grouped
// list reads every key. It must not subscribe to each position (that was
// quadratic: 100k rows took a second to open and again to rebuild), yet a
// moved row must still update the list.
func TestGroupedListyTracksOrderOnce(t *testing.T) {
	entries := make([]Entry[int, struct{}], 5000)
	for i := range entries {
		entries[i].Key = i
	}
	items := NewCollection(entries...)
	var list *ListyW
	d := NewDriver(func(c *Context) {
		list = ListyOf(c, items, func(k int, _ struct{}) { Text(c, fmt.Sprint("row ", k)) }).
			Group(func(i int) string { return string(rune('A' + i%16)) }, func(k string, _ int) { Text(c, k) }).
			Virtual().Height(300)
		list.Show()
	}, DriverOptions{Width: 300, Height: 320})
	d.Settle()
	if n := items.src.DependencyCount(d.r.c.graph); n > 200 {
		t.Errorf("%d collection subscriptions for a 300px viewport of 5000 rows", n)
	}
	if _, ok := d.FindText("row 0"); !ok {
		t.Fatal("first row not shown")
	}
	items.Move(0, 1)
	d.Settle()
	if _, ok := d.FindText("row 1"); !ok {
		t.Error("group A does not show the key moved to index 0")
	}
}
