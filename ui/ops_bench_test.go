package ui

import (
	"cmp"
	"os"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/internal/reactive"
)

type operatorBenchValue struct {
	value  int
	parent int
}

func operatorBenchSource(n int, tree bool) *Collection[int, operatorBenchValue] {
	rows := make([]Entry[int, operatorBenchValue], n)
	for i := range rows {
		rows[i] = Entry[int, operatorBenchValue]{i, operatorBenchValue{value: 10 * i}}
		if tree && i%10 != 0 {
			rows[i].Val.parent = i - i%10 + 1
		}
	}
	return NewCollection(rows...)
}

func operatorBenchParent(_ int, v operatorBenchValue) (int, bool) { return v.parent - 1, v.parent != 0 }

func operatorBenchExpanded(n int, all bool) *Collection[int, struct{}] {
	step := 100
	if all {
		step = 1
	}
	rows := make([]Entry[int, struct{}], 0, n/step)
	for k := 0; k < n; k += step {
		rows = append(rows, Entry[int, struct{}]{Key: k})
	}
	return NewCollection(rows...)
}

func operatorBenchFilter(src View[int, operatorBenchValue]) View[int, operatorBenchValue] {
	return Filter(src, func(_ *Context, k int, _ operatorBenchValue) bool { return k%2 == 1 })
}

func operatorBenchSort(src View[int, operatorBenchValue]) View[int, operatorBenchValue] {
	return Sort(src, func(_ *Context, a, b Entry[int, operatorBenchValue]) int {
		return cmp.Compare(a.Val.value, b.Val.value)
	})
}

type operatorBenchRow[V any] struct {
	view   View[int, V]
	key    int
	format *func(V) int
}

func renderOperatorBenchRow[V any](c *Context, p operatorBenchRow[V]) {
	v, _ := p.view.Get(c, p.key)
	Text(c, strconv.Itoa((*p.format)(v)))
}

func operatorBenchPage[V any](view func(*Context) View[int, V], value func(V) int) func(*Context) {
	return func(c *Context) {
		v := view(c)
		end := v.Len(c)
		for i := max(0, end-20); i < end; i++ {
			k := v.KeyAt(c, i)
			Comp(c, renderOperatorBenchRow[V], operatorBenchRow[V]{v, k, &value})
		}
	}
}

type operatorBenchCase struct {
	size, key int
	src       *Collection[int, operatorBenchValue]
	runner    *Runner
	elapsed   time.Duration
}

func operatorBenchmark(b *testing.B, chain, edit string) {
	var cases [3]operatorBenchCase
	for i, n := range [...]int{1000, 10000, 100000} {
		var src *Collection[int, operatorBenchValue]
		if edit == "moveSubtree" {
			entries := make([]Entry[int, operatorBenchValue], n)
			for k := range entries {
				parent := 0
				if k >= 2 {
					parent = 1
				}
				entries[k] = Entry[int, operatorBenchValue]{Key: k, Val: operatorBenchValue{value: 10 * k, parent: parent}}
			}
			src = NewCollection(entries...)
		} else {
			src = operatorBenchSource(n, chain == "flatten")
		}
		key := n - 1
		value := func(v operatorBenchValue) int { return v.value }
		var page func(*Context)
		switch chain {
		case "filter", "sort":
			view := operatorBenchFilter(src)
			if chain == "sort" {
				view = operatorBenchSort(view)
			}
			page = operatorBenchPage(func(*Context) View[int, operatorBenchValue] { return view }, value)
		case "group":
			key = n - 10
			groups := GroupByOrdered(src, func(k int, _ operatorBenchValue) int { return k % 10 })
			page = operatorBenchPage(func(c *Context) View[int, operatorBenchValue] {
				group, _ := groups.Get(c, 0)
				return group.Items
			}, value)
		case "flatten":
			key = n - 10
			var expanded *Collection[int, struct{}]
			if edit == "moveSubtree" {
				expanded = NewCollection(Entry[int, struct{}]{Key: 0})
			} else {
				expanded = operatorBenchExpanded(n, false)
			}
			view := Flatten(Children(src, operatorBenchParent), expanded)
			// Edit the last visible root without changing the ancestry of
			// the trailing children during ordinary update measurements.
			page = operatorBenchPage(func(*Context) View[int, FlatRow[int, operatorBenchValue]] { return view },
				func(row FlatRow[int, operatorBenchValue]) int { return row.Val.value })
		}
		d := NewDriver(page, DriverOptions{})
		d.Frame()
		cases[i] = operatorBenchCase{size: n, key: key, src: src, runner: d.Runner()}
		b.Cleanup(d.Runner().Close)
	}

	offset := 0
	for b.Loop() {
		for i := range cases {
			c := &cases[(offset+i)%len(cases)]
			n, k := c.size, c.key
			appendKey := n
			if chain == "sort" || chain == "filter" {
				appendKey++
			}
			start := time.Now()
			switch edit {
			case "update":
				c.src.Patch(k, func(v operatorBenchValue) operatorBenchValue {
					v.value ^= 1
					return v
				})
			case "append":
				c.src.Insert(-1, appendKey, operatorBenchValue{value: 10 * appendKey})
			case "moveSubtree":
				c.src.Move(0, 1)
			case "remove":
				// Delete a visible row. In the tree fixture use a leaf
				// under the last expanded root to isolate a one-row edit.
				if chain == "flatten" {
					k = n - 100 + 7
				}
				c.src.Remove(k)
			}
			if !c.runner.walkRound() {
				b.Fatalf("%s %s at size %d did not rerun a visible scope", chain, edit, n)
			}
			c.elapsed += time.Since(start)
			switch edit {
			case "append":
				c.src.Remove(appendKey)
				c.runner.walkRound()
			case "moveSubtree":
				c.src.Move(0, 0)
				c.runner.walkRound()
			case "remove":
				parent := 0
				if chain == "flatten" {
					parent = k - k%10 + 1
				}
				c.src.Insert(k, k, operatorBenchValue{value: 10 * k, parent: parent})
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

func benchmarkOperatorEdits(b *testing.B, chain string) {
	for _, edit := range []string{"update", "append", "remove"} {
		b.Run(edit, func(b *testing.B) { operatorBenchmark(b, chain, edit) })
	}
}

func BenchmarkFilterChain(b *testing.B) { benchmarkOperatorEdits(b, "filter") }
func BenchmarkSortChain(b *testing.B)   { benchmarkOperatorEdits(b, "sort") }
func BenchmarkGroupChain(b *testing.B)  { benchmarkOperatorEdits(b, "group") }
func BenchmarkFlattenChain(b *testing.B) {
	benchmarkOperatorEdits(b, "flatten")
	b.Run("moveSubtree", func(b *testing.B) { operatorBenchmark(b, "flatten", "moveSubtree") })
}
func BenchmarkStreamingLastItem(b *testing.B) { operatorBenchmark(b, "sort", "update") }

func TestOpsMemoryReport(t *testing.T) {
	if os.Getenv("TANGO_MEM_REPORT") != "1" {
		t.Skip("set TANGO_MEM_REPORT=1")
	}
	const n = 100000
	for _, name := range []string{"Filter", "Map", "Sort", "FilterSort", "GroupBy", "Children", "ChildrenFlatten", "Count", "Sum"} {
		t.Run(name, func(t *testing.T) {
			src := operatorBenchSource(n, name == "Children" || name == "ChildrenFlatten")
			var read func(*Context)
			switch name {
			case "Filter":
				v := operatorBenchFilter(src)
				read = func(c *Context) { v.Len(c) }
			case "Map":
				v := Map(src, func(_ *Context, _ int, v operatorBenchValue) int { return v.value })
				read = func(c *Context) { v.Len(c) }
			case "Sort":
				v := operatorBenchSort(src)
				read = func(c *Context) { v.Len(c) }
			case "FilterSort":
				v := operatorBenchSort(operatorBenchFilter(src))
				read = func(c *Context) { v.Len(c) }
			case "GroupBy":
				v := GroupByOrdered(src, func(k int, _ operatorBenchValue) int { return k % 100 })
				read = func(c *Context) { v.Len(c) }
			case "Children":
				v := Children(src, operatorBenchParent)
				root := v.Roots()
				read = func(c *Context) { root.Len(c) }
			case "ChildrenFlatten":
				v := Flatten(Children(src, operatorBenchParent), operatorBenchExpanded(n, true))
				read = func(c *Context) { v.Len(c) }
			case "Count":
				v := Count(src)
				read = func(c *Context) { v.Get(c) }
			case "Sum":
				v := Sum(src, func(_ int, v operatorBenchValue) int { return v.value })
				read = func(c *Context) { v.Get(c) }
			}
			graphs := [2]*reactive.Graph{reactive.NewGraph(nil), reactive.NewGraph(nil)}
			contexts := [2]*Context{{graph: graphs[0], running: true}, {graph: graphs[1], running: true}}
			for _, c := range contexts {
				registerGraphContext(c)
				src.Len(c) // Share the input snapshot before the baseline.
			}
			base := collectionBenchHeap()
			prior := base
			for i, c := range contexts {
				c.graph.NewObserver(0, func() { read(c) }).Run()
				heap := collectionBenchHeap()
				t.Logf("windows=%d heap_alloc_extra=%d heap_inuse_extra=%d window_alloc_extra=%d window_inuse_extra=%d",
					i+1, int64(heap.HeapAlloc)-int64(base.HeapAlloc), int64(heap.HeapInuse)-int64(base.HeapInuse),
					int64(heap.HeapAlloc)-int64(prior.HeapAlloc), int64(heap.HeapInuse)-int64(prior.HeapInuse))
				prior = heap
			}
			runtime.KeepAlive(contexts)
			runtime.KeepAlive(src)
			for _, g := range graphs {
				g.Close()
			}
		})
	}
}
