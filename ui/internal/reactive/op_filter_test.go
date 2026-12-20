package reactive

import (
	"slices"
	"testing"
)

func TestFilterRandom(t *testing.T) {
	checkOperatorRandom(t, 10_000, func(src ViewInput[int, int]) ViewInput[int, int] {
		return newFilter(src, func(_ *Graph, k, v int) bool { return (v+k)&1 == 0 })
	}, func(entries []testEntry[int]) []testEntry[int] {
		return slices.DeleteFunc(entries, func(entry testEntry[int]) bool { return (entry.key+entry.val)&1 != 0 })
	})
}

func TestFilterPredicateSignalRecomputes(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1, 2, 3}, []int{10, 20, 30})
	threshold := NewSource(15, func(a, b int) bool { return a == b })
	calls := 0
	out := newFilter(src, func(g *Graph, k, v int) bool {
		calls++
		return v >= threshold.Read(g)
	})
	o := g.NewObserver(0, func() { ReadLen(g, out) })
	o.Run()
	calls = 0
	src.Update(1, 50)
	src.Remove(3)
	src.Insert(1, 4, 100)
	threshold.Set(25)
	g.Drain()
	got := snapshotEntries(out.resolve(g).view())
	want := []testEntry[int]{{1, 50}, {4, 100}}
	if !slices.Equal(got, want) || calls != 3 {
		t.Fatalf("output = %v, predicate calls = %d, want %v and 3", got, calls, want)
	}
}

func TestFilterRanksAcrossBlocks(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	keys, vals := make([]int, 500), make([]int, 500)
	for i := range keys {
		keys[i], vals[i] = i, i
	}
	src := NewCollectionSource(keys, vals)
	out := newFilter(src, func(_ *Graph, _, v int) bool { return v%2 == 0 })
	g.NewObserver(0, func() { ReadLen(g, out) }).Run()
	for i := range 600 {
		src.Insert(62, 500+i, i)
		if i%3 == 0 {
			src.Remove(i / 3)
		}
		if i%2 == 0 {
			src.Move(500+i, 126)
		}
		g.Drain()
		got := snapshotEntries(out.resolve(g).view())
		want := slices.DeleteFunc(snapshotEntries[int](src.Latest()), func(e testEntry[int]) bool { return e.val%2 != 0 })
		if !slices.Equal(got, want) {
			t.Fatalf("step %d: filtered rows do not match source scan", i)
		}
	}
}

func TestOrderCursorAdvancesThroughValueOnlyRounds(t *testing.T) {
	for _, filtered := range []bool{false, true} {
		source := NewCollectionSource([]int{1}, []int{0})
		var input ViewInput[int, int] = source
		if filtered {
			input = Filter(source, func(_ *Graph, _, _ int) bool { return true })
		}
		g := NewGraph(nil)
		cursor := OpenCursor(g, input)
		cursor.NextOrder()
		for i := range 5000 {
			source.Update(1, i)
			g.Drain()
		}
		source.Insert(-1, 2, 0)
		g.Drain()
		changes, reset := cursor.NextOrder()
		cursor.Close()
		g.Close()
		if reset {
			t.Fatalf("filtered %v: value updates discarded the append history", filtered)
		}
		if len(changes) != 1 || changes[0].Kind != Inserted || changes[0].Key != 2 {
			t.Fatalf("filtered %v: order changes = %v", filtered, changes)
		}
	}
}

func TestFilterChainRandom(t *testing.T) {
	checkOperatorRandom(t, 10000, func(src ViewInput[int, int]) ViewInput[int, int] {
		first := Filter(src, func(_ *Graph, k, v int) bool { return (k^v)&1 == 0 })
		return Filter(first, func(_ *Graph, _, v int) bool { return v%3 != 0 })
	}, func(rows []testEntry[int]) []testEntry[int] {
		result := rows[:0]
		for _, row := range rows {
			if (row.key^row.val)&1 == 0 && row.val%3 != 0 {
				result = append(result, row)
			}
		}
		return result
	})
}

func TestFilterChainShiftsUnselectedSourcePositions(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1, 2, 3, 4}, []int{10, 20, 30, 40})
	first := Filter(src, func(_ *Graph, k, _ int) bool { return k%2 != 0 })
	next := Filter(first, func(_ *Graph, _, v int) bool { return v >= 30 })
	observer := g.NewObserver(0, func() { ReadIndexOf(g, next, 3) })
	observer.Run()
	src.Insert(0, 6, 60)
	g.Post(observer.Dispose)
	g.Drain()
	if k, v := ReadAt(g, next, 0); k != 3 || v != 30 {
		t.Fatalf("row after position shift = (%d, %d)", k, v)
	}
	src.Update(1, 50)
	g.Drain()
	if k, v := ReadAt(g, next, 0); k != 1 || v != 50 {
		t.Fatalf("updated selected row = (%d, %d)", k, v)
	}
}

func TestFilterChainAcrossSparseRuns(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	keys, values := make([]int, 2000), make([]int, 2000)
	for i := range keys {
		keys[i] = i
	}
	values[100], values[1900] = 1, 1
	src := NewCollectionSource(keys, values)
	first := Filter(src, func(_ *Graph, _, v int) bool { return v > 0 })
	next := Filter(first, func(_ *Graph, _, v int) bool { return v%2 == 1 })
	g.NewObserver(0, func() { ReadLen(g, next) }).Run()
	check := func(want ...testEntry[int]) {
		t.Helper()
		g.Drain()
		view := next.resolve(g).view()
		if got := snapshotEntries(view); !slices.Equal(got, want) {
			t.Fatalf("rows = %v, want %v", got, want)
		}
		for i, row := range want {
			if got := view.IndexOf(row.key); got != i {
				t.Errorf("index of %d = %d, want %d", row.key, got, i)
			}
		}
	}
	check(testEntry[int]{100, 1}, testEntry[int]{1900, 1})
	src.Insert(950, 2001, 3)
	check(testEntry[int]{100, 1}, testEntry[int]{2001, 3}, testEntry[int]{1900, 1})
	src.Batch(func(b *CollectionBatch[int, int]) {
		b.Update(700, 5)
		b.Move(1900, 550)
		b.Remove(2001)
		b.Insert(0, 2002, 2)
	})
	check(testEntry[int]{100, 1}, testEntry[int]{1900, 1}, testEntry[int]{700, 5})
	src.Reset([]int{7, 8}, []int{2, 3})
	check(testEntry[int]{8, 3})
}
