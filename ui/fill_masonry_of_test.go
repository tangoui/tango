package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func TestMasonryOfScrollDoesNotCallItemHeight(t *testing.T) {
	items := NewCollection(widgetEntries(10_000, float32(40))...)
	reads := 0
	d := NewDriver(func(c *Context) {
		MasonryOf(c, items, func(key int, _ float32) {
			Text(c, widgetRowLabel(key))
		}).ItemHeight(func(i int) float32 {
			reads++
			_, height := items.At(c, i)
			return height
		}).Virtual(180).Gutter(6).Show()
	}, DriverOptions{Width: 420, Height: 180})
	defer d.Runner().Close()
	d.Settle()
	reads = 0
	d.Scroll(geom.Pt(150, 90), 400)
	d.Settle()
	if reads != 0 {
		t.Fatalf("scroll called ItemHeight %d times", reads)
	}
	if _, ok := d.FindText("row 0"); ok {
		t.Fatal("the viewport did not scroll")
	}
}
