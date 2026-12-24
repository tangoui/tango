package ui

import (
	"image/color"
	"runtime"
	"testing"
	"unsafe"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

// Every page strip has a fingerprint. Changing the visible status painter
// after opening the document retains the other strips and their slots.
func TestPaintRecordDocument(t *testing.T) {
	const strips = 2048
	ink := NewSignal(uint8(35))
	h := newFPHost(t, func(c *Context) {
		for i := range strips {
			n := c.add("document-strip", "")
			flexLayoutAbsolute(n, geom.R(0, float32(i*20), 200, 18))
		}
		n := c.add("document-status", "")
		n.paintKey = ink
		flexLayoutAbsolute(n, geom.R(210, 0, 60, 20))
		n.paint = func(l *paint.List, r geom.Rect) {
			l.Fill(r, geom.Radii{}, color.NRGBA{R: ink.Get(c), A: 255})
		}
	}, geom.Size{W: 320, H: 240})
	t.Cleanup(h.r.Close)
	store := &h.r.c.fp.ranges.store
	var heap runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&heap)
	base, total := heap.HeapInuse, heap.TotalAlloc
	measure := func(stage string, maxSlots int) {
		t.Helper()
		runtime.ReadMemStats(&heap)
		allocated := heap.TotalAlloc - total
		runtime.GC()
		runtime.ReadMemStats(&heap)
		capacity := len(store.pages) * paintRecordPageSize
		t.Logf("%s: %d records, %d slots (%d bytes), HeapInuse=%d (delta %+d), alloc_space=%d bytes",
			stage, store.count(store.root), capacity, uintptr(capacity)*unsafe.Sizeof(paintRecordSlot{}),
			heap.HeapInuse, int64(heap.HeapInuse)-int64(base), allocated)
		if capacity > maxSlots {
			t.Errorf("%s: allocated capacity %d, want at most %d slots", stage, capacity, maxSlots)
		}
		runtime.ReadMemStats(&heap)
		total = heap.TotalAlloc
	}
	h.frame()
	if count := store.count(store.root); count < strips {
		t.Fatalf("opened %d records, want at least %d", count, strips)
	}
	measure("open", strips+67)
	stripsBefore := h.r.c.root.kids[:strips]
	// Sample both sides of slot page boundaries and the end of the list.
	indices := []int{0, 30, 31, 32, strips - 1}
	slots := make([]retainedPaintIndex, len(indices))
	for i, index := range indices {
		slots[i] = stripsBefore[index].retainedPaint()
	}
	ink.Set(120)
	if !h.frame() {
		t.Fatal("status change did not take the partial render path")
	}
	measure("status change", strips+67)
	for i, index := range indices {
		if rank, ok := store.lookupPosition(slots[i], stripsBefore[index], nil); !ok || rank != int32(index+1) {
			t.Fatalf("strip %d lost stable slot %+v, rank=%d valid=%t", index, slots[i], rank, ok)
		}
	}
}
