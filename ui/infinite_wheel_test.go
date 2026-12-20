package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
)

func TestInfiniteScrollWheelRebuildsAtLoadBoundary(t *testing.T) {
	builds, loads := 0, 0
	d := driver(func(c *Context) {
		builds++
		Row(c, func() {
			w := InfiniteScroll(c, func() {
				for range 25 {
					Div(c, layout.H(20), layout.Shrink(0))
				}
			}, layout.Size(100, 120)).Distance(20)
			if w.NeedMore() {
				loads++
			}
			Scroll(c, func() {
				for range 25 {
					Div(c, layout.H(20), layout.Shrink(0))
				}
			}, layout.Size(100, 120))
		})
	})
	d.Settle()
	builds = 0
	d.Scroll(geom.Pt(150, 60), 80)
	d.Scroll(geom.Pt(50, 60), 80)
	if builds != 0 || loads != 0 {
		t.Fatalf("wheel away from the load boundary: builds=%d loads=%d, want zero", builds, loads)
	}
	d.Scroll(geom.Pt(50, 60), 1000)
	if loads != 1 {
		t.Fatalf("wheel reached the load boundary: loads=%d, want 1", loads)
	}
	d.Scroll(geom.Pt(50, 60), -100)
	d.Scroll(geom.Pt(50, 60), 100)
	if loads != 2 {
		t.Fatalf("wheel returned to the load boundary: loads=%d, want 2", loads)
	}
}

func TestDeferredInfiniteScrollDoesNotRebuildOnUnrelatedWheel(t *testing.T) {
	builds := 0
	d := driver(func(c *Context) {
		builds++
		InfiniteScroll(c, func() {
			for range 4 {
				Div(c, layout.H(20))
			}
		}, layout.Size(100, 120)).Loading(true)
	})
	d.Settle()
	before := builds
	d.Scroll(geom.Pt(300, 200), 80)
	if builds != before {
		t.Fatalf("unrelated wheel rebuilt deferred loading content %d times", builds-before)
	}
}
