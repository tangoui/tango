package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/layout"
)

func TestListyOfInsertBeforeViewportKeepsAnchor(t *testing.T) {
	items := NewCollection(widgetEntries(1_000, float32(20))...)
	to := NewSignal(true)
	d := NewDriver(func(c *Context) {
		list := ListyOf(c, items, func(key int, height float32) {
			Div(c, layout.H(height))
			Text(c, widgetRowLabel(key))
		}).Height(240).Virtual()
		if to.Get(c) {
			list.ScrollToKey(500, AlignTop, 0)
		}
		list.Show()
	}, DriverOptions{Width: 320, Height: 240})
	defer d.Runner().Close()
	d.Settle()
	to.Set(false)
	d.Settle()
	before, ok := d.FindText("row 500")
	if !ok {
		t.Fatal("anchor row missing before insertion")
	}
	items.Insert(0, -1, 20)
	d.Settle()
	after, ok := d.FindText("row 500")
	if !ok || before.Y != after.Y {
		t.Fatalf("anchor before %v after %v (found %v)", before, after, ok)
	}
}
