package ui

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
)

func TestFixedScrollRowsDeferOffscreenTextLayout(t *testing.T) {
	var first, far *Label
	var scroll *ScrollBox
	var builds int
	d := NewDriver(func(c *Context) {
		builds = 0
		scroll = Scroll(c, func() {
			Column(c, func() {
				for i := range 1000 {
					Row(c, func() {
						builds++
						label := Text(c, "row text").NoWrap()
						if i == 0 {
							first = label
						}
						if i == 999 {
							far = label
						}
					}, layout.H(30), layout.Shrink(0), layout.Middle())
				}
			}, layout.Shrink(0))
		}, layout.Size(240, 120))
	}, DriverOptions{Width: 240, Height: 120})
	t.Cleanup(d.Runner().Close)
	d.Frame()
	if builds != 1000 || first.lay == nil {
		t.Fatalf("first frame built %d rows, shaped visible text=%v", builds, first.lay != nil)
	}
	if far.lay != nil {
		t.Fatal("offscreen text was shaped on the first frame")
	}
	if r, ok := d.r.c.RectOf(far.ID()); !ok || r.Y < 29000 || far.lay == nil {
		t.Fatalf("query did not realize offscreen geometry: %v, ok=%v", r, ok)
	}
	if !d.r.c.ScrollIntoView(scroll.ID(), far.ID()) {
		t.Fatal("ScrollIntoView failed for a deferred descendant")
	}
	d.Frame()
	if r, ok := d.r.c.RectOf(far.ID()); !ok || r.Intersect(geom.R(0, 0, 240, 120)).Empty() {
		t.Fatalf("scrolled-in text has no visible geometry: %v, ok=%v", r, ok)
	}
}

func TestDeferredScrollRowsMatchCompleteLayout(t *testing.T) {
	type fixture struct {
		driver  *Driver
		scroll  *ScrollBox
		far     ID
		query   bool
		queried geom.Rect
		queryOK bool
		runs    int
		count   int
		prefix  string
	}
	makeFixture := func(complete bool) *fixture {
		f := &fixture{count: 100, prefix: "row"}
		f.driver = NewDriver(func(c *Context) {
			f.runs++
			f.scroll = Scroll(c, func() {
				Column(c, func() {
					for i := range f.count {
						Row(c, func() {
							label := Text(c, fmt.Sprintf("%s %d", f.prefix, i)).NoWrap()
							if i == 99 {
								f.far = label.ID()
							}
						}, layout.H(30), layout.Shrink(0), layout.Middle())
					}
				}, layout.Shrink(0))
			}, layout.Size(240, 120))
			if f.query {
				f.queried, f.queryOK = c.RectOf(f.far)
				Text(c, fmt.Sprint(f.queried, f.queryOK))
			}
			if complete {
				c.afterLayout(c.root, func() {})
			}
		}, DriverOptions{Width: 240, Height: 180})
		t.Cleanup(f.driver.Runner().Close)
		return f
	}
	lazy, full := makeFixture(false), makeFixture(true)
	compareFrame := func() {
		t.Helper()
		a, b := lazy.driver.Frame(), full.driver.Frame()
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Fatal("deferred scroll pixels differ from complete layout")
		}
	}
	compareFrame()
	for _, y := range []float64{1230, 30, 2180, 0} {
		lazy.scroll.s.off.Y, full.scroll.s.off.Y = y, y
		compareFrame()
	}
	// A previously unmeasured row is queried during the rebuild. Its
	// geometry must be available in time to render this very frame.
	lazy.query, full.query = true, true
	before := lazy.runs
	lazy.driver.r.Invalidate()
	full.driver.r.Invalidate()
	compareFrame()
	if !lazy.queryOK || !full.queryOK || lazy.queried != full.queried {
		t.Fatalf("query geometry differs: deferred %v %v, complete %v %v",
			lazy.queried, lazy.queryOK, full.queried, full.queryOK)
	}
	if lazy.runs-before > 3 {
		t.Fatalf("query consumed %d build rounds", lazy.runs-before)
	}
	// Rebuild the offscreen content and resize, then jump to the far row.
	for _, f := range []*fixture{lazy, full} {
		f.query = false
		f.prefix = "changed text"
		f.driver.Resize(280, 180)
		f.driver.r.Invalidate()
		f.scroll.s.off.Y = 2880
	}
	compareFrame()
	for _, f := range []*fixture{lazy, full} {
		f.count = 8
		f.driver.r.Invalidate()
	}
	compareFrame()
	if len(lazy.driver.r.c.deferredLayout.nodes) != 0 {
		t.Fatal("deferred node index retained removed rows")
	}
	if _, ok := lazy.driver.r.c.RectOf(lazy.far); ok {
		t.Fatal("removed row still has geometry")
	}
}
