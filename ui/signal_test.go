package ui

import (
	"fmt"
	"testing"
)

func TestSignalSetFromBackgroundRequestsFrameAndRebuilds(t *testing.T) {
	s := NewSignal("a")
	d := NewDriver(func(c *Context) { Text(c, s.Get(c)) }, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	done := make(chan struct{})
	go func() { s.Set("b"); close(done) }()
	<-done
	if !d.NeedsFrame() {
		t.Fatal("background Set must request a frame")
	}
	d.Frame()
	if _, ok := d.FindText("b"); !ok {
		t.Fatal("new value not shown")
	}
}

func TestSignalEqualSetNoWake(t *testing.T) {
	s := NewSignal(1)
	d := NewDriver(func(c *Context) { Text(c, fmt.Sprint(s.Get(c))) }, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	s.Set(1)
	if d.NeedsFrame() {
		t.Fatal("equal Set must not request a frame")
	}
}

func TestDynamicUncomparableValueNoPanic(t *testing.T) {
	type anyBox struct{ V any }
	s := NewSignal(anyBox{V: []int{1}})
	d := NewDriver(func(c *Context) { _ = s.Get(c) }, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	s.Set(anyBox{V: []int{1}})
	if !d.NeedsFrame() {
		t.Fatal("uncomparable dynamic value must count as changed")
	}
}

func TestSliceSignalAlwaysNotifies(t *testing.T) {
	s := NewSignal([]int{1})
	builds := 0
	d := NewDriver(func(c *Context) { builds++; _ = s.Get(c) }, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	s.Set([]int{1})
	if !d.NeedsFrame() {
		t.Fatal("non-comparable types must always notify")
	}
	d.Frame()
	if builds != 2 {
		t.Fatalf("builds=%d", builds)
	}
}

func TestBackgroundSetDuringBuildIsSnapshot(t *testing.T) {
	a := NewSignal(0)
	write := make(chan struct{})
	done := make(chan struct{})
	go func() {
		<-write
		a.Set(100)
		close(done)
	}()
	var seen [][2]int
	d := NewDriver(func(c *Context) {
		x := a.Get(c)
		if len(seen) == 0 {
			close(write)
			<-done
		}
		seen = append(seen, [2]int{x, a.Get(c)})
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	want := [][2]int{{0, 0}, {100, 100}}
	if len(seen) != len(want) || seen[0] != want[0] || seen[1] != want[1] {
		t.Fatalf("round snapshots %v, want %v", seen, want)
	}
}

func TestComputedPerWindow(t *testing.T) {
	n := NewSignal(2)
	evaluations := 0
	sq := NewComputed(func(c *Context) int {
		evaluations++
		return n.Get(c) * n.Get(c)
	})
	page := func(c *Context) { Text(c, fmt.Sprint(sq.Get(c))) }
	d1 := NewDriver(page, DriverOptions{})
	d2 := NewDriver(page, DriverOptions{})
	defer d1.Runner().Close()
	defer d2.Runner().Close()
	d1.Frame()
	d2.Frame()
	n.Set(3)
	d1.Frame()
	if _, ok := d2.FindText("4"); !ok {
		t.Fatal("second window changed before its own frame")
	}
	d2.Frame()
	for _, d := range []*Driver{d1, d2} {
		if _, ok := d.FindText("9"); !ok {
			t.Fatal("computed result missing")
		}
	}
	if evaluations != 4 {
		t.Fatalf("computed evaluated %d times, want once per window per snapshot", evaluations)
	}
}
