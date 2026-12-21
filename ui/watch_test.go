package ui

import (
	"slices"
	"testing"
)

func init() {
	registerPerf(perfFixture{Name: "Watch", Skip: "Registers a frame-end change callback for the current scope."})
}

func TestWatchSkipsFirst(t *testing.T) {
	source := NewSignal(1)
	var calls int
	d := NewDriver(func(c *Context) {
		Watch(c, source, func(int, int) { calls++ })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	if calls != 0 {
		t.Fatalf("Watch called %d times on mount", calls)
	}
}

func TestWatchNewOld(t *testing.T) {
	source := NewSignal(1)
	var changes [][2]int
	var d *Driver
	var presented int
	d = NewDriver(func(c *Context) {
		Watch(c, source, func(now, before int) {
			if d.w.presented <= presented {
				t.Error("Watch callback ran before presentation")
			}
			changes = append(changes, [2]int{now, before})
		})
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	for _, next := range []int{2, 3} {
		presented = d.w.presented
		source.Set(next)
		d.Frame()
	}
	if want := [][2]int{{2, 1}, {3, 2}}; !slices.Equal(changes, want) {
		t.Fatalf("got %v, want %v", changes, want)
	}
}

func TestWatchCoalescesInFrame(t *testing.T) {
	source := NewSignal(1)
	var changes [][2]int
	d := NewDriver(func(c *Context) {
		Watch(c, source, func(now, before int) { changes = append(changes, [2]int{now, before}) })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	source.Set(2)
	source.Set(3)
	d.Frame()
	if want := [][2]int{{3, 1}}; !slices.Equal(changes, want) {
		t.Fatalf("got %v, want %v", changes, want)
	}
}

func TestWatchComputedAndField(t *testing.T) {
	type state struct{ Count, Unrelated int }
	parent := NewSignal(state{Count: 2})
	count := Field(parent, func(s *state) *int { return &s.Count })
	parity := NewComputed(func(c *Context) int { return count.Get(c) % 2 })
	var fieldChanges, computedChanges [][2]int
	d := NewDriver(func(c *Context) {
		Watch(c, count, func(now, before int) { fieldChanges = append(fieldChanges, [2]int{now, before}) })
		Watch(c, parity, func(now, before int) { computedChanges = append(computedChanges, [2]int{now, before}) })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	parent.Set(state{Count: 2, Unrelated: 1})
	d.Frame()
	count.Set(4)
	d.Frame()
	count.Set(5)
	d.Frame()
	if want := [][2]int{{4, 2}, {5, 4}}; !slices.Equal(fieldChanges, want) {
		t.Errorf("Field got %v, want %v", fieldChanges, want)
	}
	if want := [][2]int{{1, 0}}; !slices.Equal(computedChanges, want) {
		t.Errorf("Computed got %v, want %v", computedChanges, want)
	}
}

func TestWatchStopsOnUnmount(t *testing.T) {
	source, show := NewSignal(1), NewSignal(true)
	var calls int
	d := NewDriver(func(c *Context) {
		if show.Get(c) {
			Scope(c, "watcher", func() { Watch(c, source, func(int, int) { calls++ }) })
		}
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	source.Set(2)
	show.Set(false)
	d.Frame()
	source.Set(3)
	d.Frame()
	if calls != 0 {
		t.Fatalf("unmounted Watch called %d times", calls)
	}
}

func TestWatchSliceValue(t *testing.T) {
	source := NewSignal([]string{"alpha"})
	var changes [][2][]string
	d := NewDriver(func(c *Context) {
		Watch(c, source, func(now, before []string) { changes = append(changes, [2][]string{now, before}) })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	source.Set([]string{"beta"})
	d.Frame()
	source.Notify()
	d.Frame()
	if len(changes) != 2 ||
		!slices.Equal(changes[0][0], []string{"beta"}) || !slices.Equal(changes[0][1], []string{"alpha"}) ||
		!slices.Equal(changes[1][0], []string{"beta"}) || !slices.Equal(changes[1][1], []string{"beta"}) {
		t.Fatalf("slice changes: %v", changes)
	}
}
