package ui

import (
	"strconv"
	"testing"

	"github.com/tangoui/tango/ui/input"
)

func TestKeyedRowRecompositionWork(t *testing.T) {
	// Allocation budgets describe the production path. Other tango_dev tests
	// exercise the shadow renderers, which allocate their own reference trees.
	t.Setenv("TANGO_PAINT_SHADOW", "0")
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	for _, tc := range []struct {
		rows      int
		maxAllocs float64
	}{
		{100, 2350},
		{500, 11000},
	} {
		t.Run(strconv.Itoa(tc.rows), func(t *testing.T) {
			active := false
			bodies := 0
			d := NewDriver(func(c *Context) {
				Column(c, func() {
					for i := range tc.rows {
						Key(c, i, func() {
							row := Row(c, func() {
								bodies++
								if active {
									Text(c, "edit")
								} else {
									Text(c, "item")
								}
							})
							row.Focusable(input.CursorPointer)
						})
					}
				})
			}, DriverOptions{Width: 1400, Height: 900, Accessibility: true})
			t.Cleanup(d.Runner().Close)
			d.Settle()
			c := d.Runner().c
			var stats scopeStats
			var mounts scopeMountStats
			c.rootScope.stats = &stats
			c.scopeMountStats = &mounts
			frame := func() {
				active = !active
				d.Runner().Invalidate()
				d.Frame()
			}
			allocs := testing.AllocsPerRun(20, frame)
			stats, mounts, bodies = scopeStats{}, scopeMountStats{}, 0
			frame()
			t.Logf("%.0f allocs/frame, ensureChildScope=%d, NewObserver=%d, mountScope=%d, new slots=%d", allocs, mounts.ensureChildScope, mounts.newObserver, mounts.mountScope, mounts.newSlots)
			if allocs > tc.maxAllocs {
				t.Errorf("allocs/frame %.0f, want at most %.0f", allocs, tc.maxAllocs)
			}
			if mounts.ensureChildScope != tc.rows+1 || mounts.mountScope != tc.rows+1 {
				t.Errorf("ensureChildScope and mountScope calls = %d, %d, want %d each", mounts.ensureChildScope, mounts.mountScope, tc.rows+1)
			}
			if mounts.newObserver != 0 || mounts.newSlots != 0 {
				t.Errorf("created %d observers and %d slots in a warm frame", mounts.newObserver, mounts.newSlots)
			}
			if bodies != tc.rows || stats.scopes != tc.rows+2 {
				t.Errorf("ran %d row bodies and %d scopes, want %d and %d", bodies, stats.scopes, tc.rows, tc.rows+2)
			}
			if len(c.rootScope.kids) != 1 || len(c.rootScope.kids[0].kids) != 0 {
				t.Error("row bodies must fold into the interactive column after building")
			}
		})
	}
}

func TestFoldedClosureCanAcquireAndReleaseSignal(t *testing.T) {
	value := NewSignal("first")
	listening := false
	var runs [2]int
	d := NewDriver(func(c *Context) {
		Column(c, func() {
			Row(c, func() {
				runs[0]++
				if listening {
					Text(c, value.Get(c))
				}
			})
			Row(c, func() {
				runs[1]++
				Text(c, "sibling")
			})
		})
	}, DriverOptions{})
	t.Cleanup(d.Runner().Close)
	d.Frame()
	listening = true
	d.Runner().Invalidate()
	d.Frame()
	value.Set("second")
	d.Frame()
	if _, ok := d.FindText("second"); !ok || runs != [2]int{3, 2} {
		t.Fatalf("signal frame: runs=%v, updated text shown=%t", runs, ok)
	}
	listening = false
	d.Runner().Invalidate()
	d.Frame()
	value.Set("unused")
	d.Frame()
	if runs != [2]int{4, 3} || len(d.Runner().c.rootScope.kids) != 0 {
		t.Fatalf("frame after removing the last signal read: runs=%v, surviving children=%d", runs, len(d.Runner().c.rootScope.kids))
	}
}

func TestNestedFoldedClosureReusesObserversAndNodes(t *testing.T) {
	keys := []string{"first", "second", "third"}
	nodes := map[string]*node{}
	d := NewDriver(func(c *Context) {
		for _, key := range keys {
			Key(c, key, func() {
				Div(c).Body(func() {
					Div(c).Body(func() {
						Div(c).Body(func() { nodes[key] = Text(c, "same label").n })
					})
				})
			})
		}
	}, DriverOptions{})
	t.Cleanup(d.Runner().Close)
	d.Frame()
	prior := map[string]*node{}
	for key, n := range nodes {
		prior[key] = n
	}
	if prior["first"].id == prior["second"].id {
		t.Fatal("keyed rows with the same text have the same ID")
	}
	var mounts scopeMountStats
	d.r.c.scopeMountStats = &mounts
	keys[0], keys[2] = keys[2], keys[0]
	d.r.Invalidate()
	d.Frame()
	if mounts.newObserver != 0 || mounts.newSlots != 0 {
		t.Errorf("nested folded rebuild allocated %d observers and %d slots", mounts.newObserver, mounts.newSlots)
	}
	for key, n := range nodes {
		if n != prior[key] || n.id != prior[key].id {
			t.Errorf("key %q lost its retained node after reorder", key)
		}
	}
	if got := d.r.c.graph.ObserverCount(); got != 1 {
		t.Fatalf("retained %d observers, want root only", got)
	}
}
