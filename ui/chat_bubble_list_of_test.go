package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/layout"
)

func TestBubbleListOfStreamingLastItem(t *testing.T) {
	values := NewCollection(widgetEntries(100_000, float32(36))...)
	var runs []int
	var list *BubbleListW
	d := NewDriver(func(c *Context) {
		list = BubbleListOf(c, values, func(k int, h float32) {
			runs = append(runs, k)
			Div(c, layout.H(h))
		}, layout.H(200)).Overscan(0)
	}, DriverOptions{Width: 320, Height: 200})
	defer d.Runner().Close()
	d.Settle()
	_, before := list.sb.Offset()
	runs = nil
	values.Update(99_999, 66)
	d.Settle()
	if !slices.Equal(runs, []int{99_999}) {
		t.Fatalf("streaming tail built rows %v", runs)
	}
	_, after := list.sb.Offset()
	if !list.Following() || after-before != 30 {
		t.Fatalf("follow=%v, scroll offset %g → %g, want a 30 px increase", list.Following(), before, after)
	}
}

func widgetEntries[V any](n int, value V) []Entry[int, V] {
	items := make([]Entry[int, V], n)
	for i := range items {
		items[i] = Entry[int, V]{i, value}
	}
	return items
}

func widgetRowLabel(i int) string { return fmt.Sprintf("row %d", i) }
