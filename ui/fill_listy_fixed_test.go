package ui

import (
	"strconv"
	"testing"

	"github.com/tangoui/tango/ui/layout"
)

func TestListyFixedHeightProgrammaticScrollWork(t *testing.T) {
	var baseline []int
	for _, n := range []int{1000, 100000} {
		px := NewSignal(0.0)
		built := 0
		var w *ListyW
		d := NewDriver(func(c *Context) {
			w = Listy(c, n, func(i int) {
				built++
				Row(c, func() {
					Text(c, "Row "+strconv.Itoa(i)).Layout(layout.Grow(1))
					Text(c, strconv.Itoa(i*7%1000))
					Text(c, strconv.Itoa(i*13%100)+" ms")
				})
			}).Virtual().ItemHeight(40).Height(600).Split(false).RowHoverable(false).ScrollTo(px.Get(c)).Show()
		}, DriverOptions{Width: 800, Height: 600})
		d.Settle()
		for frame := range 40 {
			built = 0
			px.Set(float64(frame+1) * 8)
			d.Frame()
			if len(w.st.rows) != 0 || w.st.index.len() != 0 {
				t.Errorf("%d rows frame %d: materialized %d rows and %d heights", n, frame, len(w.st.rows), w.st.index.len())
			}
			if w.Offset() != px.Peek() || built < w.end-w.first || built > 3*21 {
				t.Fatalf("%d rows frame %d offset=%v built=%d range=[%d,%d)", n, frame, w.Offset(), built, w.first, w.end)
			}
			if n == 1000 {
				baseline = append(baseline, built)
			} else if built != baseline[frame] {
				t.Fatalf("frame %d: rebuilt %d vs %d rows", frame, built, baseline[frame])
			}
		}
		d.Runner().Close()
	}
}

func TestListyFixedHeightScrollToKey(t *testing.T) {
	for _, custom := range []bool{false, true} {
		var w *ListyW
		d := NewDriver(func(c *Context) {
			w = Listy(c, 100000, func(i int) { Text(c, strconv.Itoa(i)) }).Virtual().Height(200).ItemHeight(40)
			if custom {
				w.RowKey(func(i int) any { return "row-" + strconv.Itoa(i) }).ScrollToKey("row-50000", AlignTop, 0)
			} else {
				w.ScrollToKey(50000, AlignTop, 0)
			}
			w.Show()
		}, DriverOptions{Width: 320, Height: 240})
		d.Settle()
		if w.Offset() != 2_000_000 {
			t.Errorf("custom=%t scroll offset %v", custom, w.Offset())
		}
		d.Runner().Close()
	}
}
