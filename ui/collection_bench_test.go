package ui

import (
	"os"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/internal/reactive"
)

type collectionBenchCase struct {
	size       int
	collection *Collection[int, int]
	runner     *Runner
	elapsed    time.Duration
}

func newCollectionBenchCase(n int) collectionBenchCase {
	c := sampleCollection(n)
	d := NewDriver(func(cx *Context) {
		length := c.Len(cx)
		for i := range 20 {
			Scope(cx, i, func() { _, v := c.At(cx, i); Text(cx, strconv.Itoa(v)) })
		}
		if length > n {
			Scope(cx, "appended", func() { _, v := c.At(cx, length-1); Text(cx, strconv.Itoa(v)) })
		}
	}, DriverOptions{})
	d.Frame()
	return collectionBenchCase{size: n, collection: c, runner: d.Runner()}
}

func benchCollection(b *testing.B, edit func(*Collection[int, int], int), undo func(*Collection[int, int], int)) {
	// Rotate which size runs first. Each operation sees the same process load
	// and GC environment; the inverse edit restores the fixture outside timing.
	cases := [3]collectionBenchCase{newCollectionBenchCase(1000), newCollectionBenchCase(10000), newCollectionBenchCase(100000)}
	for _, c := range cases {
		c.collection.src.Latest().IndexOf(10)
		if undo != nil {
			edit(c.collection, c.size)
			c.runner.walkRound()
			undo(c.collection, c.size)
			c.runner.walkRound()
		}
	}
	defer func() {
		for _, c := range cases {
			c.runner.Close()
		}
	}()
	offset := 0
	for b.Loop() {
		for i := range cases {
			c := &cases[(offset+i)%len(cases)]
			start := time.Now()
			edit(c.collection, c.size)
			if !c.runner.walkRound() {
				b.Fatal("mutation failed to run a visible scope")
			}
			c.elapsed += time.Since(start)
			if undo != nil {
				undo(c.collection, c.size)
				c.runner.walkRound()
			}
		}
		offset = (offset + 1) % len(cases)
	}
	b.ReportMetric(0, "ns/op")
	for _, c := range cases {
		b.ReportMetric(float64(c.elapsed.Nanoseconds())/float64(b.N), strconv.Itoa(c.size)+"-ns/op")
	}
}

func BenchmarkCollectionUpdateOne(b *testing.B) {
	benchCollection(b, func(c *Collection[int, int], _ int) { c.Patch(10, func(old int) int { return 10 + 1 - (old - 10) }) }, nil)
}
func BenchmarkCollectionAppend(b *testing.B) {
	benchCollection(b, func(c *Collection[int, int], n int) { c.Insert(-1, n, 42) }, func(c *Collection[int, int], n int) { c.Remove(n) })
}
func BenchmarkCollectionInsertFront(b *testing.B) {
	benchCollection(b, func(c *Collection[int, int], n int) { c.Insert(0, n, 42) }, func(c *Collection[int, int], n int) { c.Remove(n) })
}
func BenchmarkCollectionRemove(b *testing.B) {
	benchCollection(b, func(c *Collection[int, int], _ int) { c.Remove(10) }, func(c *Collection[int, int], _ int) { c.Insert(10, 10, 10) })
}
func BenchmarkCollectionMove(b *testing.B) {
	benchCollection(b, func(c *Collection[int, int], _ int) { c.Move(5, 10) }, func(c *Collection[int, int], _ int) { c.Move(5, 5) })
}

func BenchmarkCollectionFirstAccess(b *testing.B) {
	for _, size := range []int{1000, 10000, 100000} {
		for _, operation := range []struct {
			name string
			run  func(*Collection[int, int])
		}{
			{"Lookup", func(c *Collection[int, int]) { c.src.Latest().IndexOf(size / 2) }},
			{"Update", func(c *Collection[int, int]) { c.Update(size/2, -1) }},
			{"Move", func(c *Collection[int, int]) { c.Move(size/2, 0) }},
		} {
			b.Run(operation.name+"/"+strconv.Itoa(size), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					b.StopTimer()
					c := sampleCollection(size)
					b.StartTimer()
					operation.run(c)
				}
			})
		}
	}
}

func TestCollectionMemoryReport(t *testing.T) {
	if os.Getenv("TANGO_MEM_REPORT") != "1" {
		t.Skip("set TANGO_MEM_REPORT=1")
	}
	const n = 100000
	type val struct{ A, B int }
	type row struct {
		K    string
		A, B int
	}
	key := func(i int) string { return strconv.Itoa(i + 100000) }
	type heapUsage struct{ inuse, alloc int64 }
	heap := func() heapUsage {
		runtime.GC()
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		return heapUsage{int64(mem.HeapInuse), int64(mem.HeapAlloc)}
	}
	measureSlice := func() heapUsage {
		before := heap()
		rows := make([]row, n)
		for i := range rows {
			rows[i] = row{key(i), i, -i}
		}
		after := heap()
		runtime.KeepAlive(rows)
		return heapUsage{after.inuse - before.inuse, after.alloc - before.alloc}
	}
	sliceBytes := measureSlice()
	before := heap()
	entries := make([]Entry[string, val], n)
	for i := range entries {
		entries[i] = Entry[string, val]{key(i), val{i, -i}}
	}
	collection := NewCollection(entries...)
	entries = nil
	base := heap()
	t.Logf("slice_inuse=%d slice_alloc=%d collection_inuse=%d collection_alloc=%d", sliceBytes.inuse, sliceBytes.alloc, base.inuse-before.inuse, base.alloc-before.alloc)
	var graphs []*reactive.Graph
	afterOne := base
	for count := 1; count <= 4; count++ {
		g := reactive.NewGraph(nil)
		for i := range 20 {
			g.NewObserver(0, func() { collection.src.ReadAt(g, i) }).Run()
		}
		graphs = append(graphs, g)
		after := heap()
		if count == 1 {
			afterOne = after
		}
		t.Logf("windows=%d total_inuse=%d total_alloc=%d window_delta=%d additional_over_one=%d ratio=%.3f", count, after.inuse-before.inuse, after.alloc-before.alloc, after.inuse-base.inuse, after.inuse-afterOne.inuse, float64(after.inuse-before.inuse)/float64(sliceBytes.inuse))
	}
	runtime.KeepAlive(collection)
	for _, g := range graphs {
		g.Close()
	}
}

func TestCollectionBatchMemoryReport(t *testing.T) {
	if os.Getenv("TANGO_MEM_REPORT") != "1" {
		t.Skip("set TANGO_MEM_REPORT=1")
	}
	const n = 100000
	type value struct{ A, B int }
	for _, mode := range []string{"reset", "individual", "batch"} {
		t.Run(mode, func(t *testing.T) {
			items := make([]Entry[string, value], n)
			for i := range items {
				items[i] = Entry[string, value]{Key: strconv.Itoa(i + n), Val: value{i, -i}}
			}
			var c *Collection[string, value]
			if mode == "reset" {
				c = NewCollection[string, value]()
			} else {
				c = NewCollection(items...)
			}
			baseline := collectionBenchHeap()
			switch mode {
			case "reset":
				c.Reset(items)
			case "individual":
				for _, item := range items {
					c.Update(item.Key, value{-item.Val.A, item.Val.B})
				}
			case "batch":
				c.Batch(func(b *Batch[string, value]) {
					for _, item := range items {
						b.Update(item.Key, value{-item.Val.A, item.Val.B})
					}
				})
			}
			after := collectionBenchHeap()
			t.Logf("live_inuse_delta=%d live_alloc_delta=%d allocated_bytes=%d", int64(after.HeapInuse)-int64(baseline.HeapInuse), int64(after.HeapAlloc)-int64(baseline.HeapAlloc), after.TotalAlloc-baseline.TotalAlloc)
			runtime.KeepAlive(items)
			runtime.KeepAlive(c)
		})
	}
}

func collectionBenchHeap() runtime.MemStats {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return stats
}
