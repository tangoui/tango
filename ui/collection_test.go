package ui

import (
	"fmt"
	"sync"
	"testing"
)

func sampleCollection(n int) *Collection[int, int] {
	entries := make([]Entry[int, int], n)
	for i := range entries {
		entries[i] = Entry[int, int]{i, i}
	}
	return NewCollection(entries...)
}

func TestCollectionRowScopeRerunsOnlyForItsKey(t *testing.T) {
	c := sampleCollection(1000)
	runs := make([]int, 1000)
	list := func(cx *Context, _ struct{}) {
		Column(cx, func() {
			for i := range c.Len(cx) {
				Scope(cx, i, func() { runs[i]++; _, v := c.At(cx, i); Text(cx, fmt.Sprint(v)) })
			}
		})
	}
	d := NewDriver(func(cx *Context) { Comp(cx, list, struct{}{}) }, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	c.Update(42, 10000)
	d.Frame()
	for i, count := range runs {
		want := 1
		if i == 42 {
			want = 2
		}
		if count != want {
			t.Fatalf("row %d ran %d times, want %d", i, count, want)
		}
	}
	if _, ok := d.FindText("10000"); !ok {
		t.Fatal("updated row was not rendered")
	}
}

func TestCollectionAppendFromGoroutineShowsNewRow(t *testing.T) {
	c := sampleCollection(1)
	d := NewDriver(func(cx *Context) {
		for i := range c.Len(cx) {
			Scope(cx, i, func() { _, v := c.At(cx, i); Text(cx, fmt.Sprint(v)) })
		}
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	done := make(chan struct{})
	go func() { c.Insert(-1, 1, 42); close(done) }()
	<-done
	if !d.NeedsFrame() {
		t.Fatal("append did not request a frame")
	}
	d.Frame()
	if _, ok := d.FindText("42"); !ok {
		t.Fatal("appended row was not rendered")
	}
}

func TestCollectionPatchIncrementsAtomically(t *testing.T) {
	c := sampleCollection(1)
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			for range 1000 {
				c.Patch(0, func(old int) int { return old + 1 })
			}
		})
	}
	workers.Wait()
	got := c.Peek()
	if len(got) != 1 || got[0].Val != 8000 {
		t.Fatal(got)
	}
	got[0].Val = -1
	if c.Peek()[0].Val != 8000 {
		t.Fatal("Peek mutated the collection")
	}
}

func TestSignalNotifyRerunsReaders(t *testing.T) {
	items := [1]int{0}
	s := NewSignal(&items)
	runs := 0
	d := NewDriver(func(cx *Context) { runs++; Text(cx, fmt.Sprint(s.Get(cx)[:])) }, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	done := make(chan struct{})
	go func() { items[:][0] = 42; s.Notify(); close(done) }()
	<-done
	if !d.NeedsFrame() {
		t.Fatal("Notify did not request a frame")
	}
	d.Frame()
	if _, ok := d.FindText("[42]"); runs != 2 || !ok {
		t.Fatalf("new contents not rendered, runs=%d", runs)
	}
}

func TestCollectionScopeUnmountReleasesNodes(t *testing.T) {
	c := sampleCollection(100000)
	start := NewSignal(0)
	const visible = 20
	d := NewDriver(func(cx *Context) {
		at := start.Get(cx)
		for i := at; i < at+visible; i++ {
			Scope(cx, i, func() { _, v := c.At(cx, i); Text(cx, fmt.Sprint(v)) })
		}
	}, DriverOptions{})
	defer d.Runner().Close()
	for frame := range 1000 {
		start.Set(frame * 100)
		d.Frame()
		if n := c.src.DependencyCount(d.Runner().c.graph); n != 2*visible {
			t.Fatalf("frame %d has %d collection nodes", frame, n)
		}
	}
}

func TestCollectionEffectReadsUntracked(t *testing.T) {
	c := sampleCollection(1)
	reads := 0
	d := NewDriver(func(cx *Context) {
		UseEffect(cx, func(cx *Context) func() { reads++; c.Get(cx, 0); return nil })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	c.Update(0, 1)
	d.Frame()
	if reads != 1 {
		t.Fatalf("effect ran %d times", reads)
	}
}
