package reactive

import "testing"

func TestMapRandom(t *testing.T) {
	checkOperatorRandom(t, 10_000, func(src ViewInput[int, int]) ViewInput[int, int] {
		return newMap(src, func(_ *Graph, k, v int) int { return k - v*3 })
	}, func(entries []testEntry[int]) []testEntry[int] {
		for i, entry := range entries {
			entries[i].val = entry.key - entry.val*3
		}
		return entries
	})
}

func TestMapCachesPerKey(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1, 2, 3}, []int{10, 20, 30})
	calls := 0
	view := newMap(src, func(_ *Graph, k, v int) int {
		calls++
		return k + v
	})
	g.NewObserver(0, func() { ReadLen(g, view) }).Run()
	calls = 0
	src.Batch(func(b *CollectionBatch[int, int]) {
		b.Update(2, 25)
		b.Move(2, 0)
		b.Update(2, 30)
	})
	g.Drain()
	if got, _ := ReadKey(g, view, 2); got != 32 || calls != 1 {
		t.Fatalf("value = %d, map calls = %d, want 32 and 1", got, calls)
	}
}

func TestMapChainMatchesSourceOrder(t *testing.T) {
	checkOperatorRandom(t, 10000, func(src ViewInput[int, int]) ViewInput[int, int] {
		first := Map(src, func(_ *Graph, k, v int) int { return v - k })
		return Map(first, func(_ *Graph, _, v int) int { return v * 3 })
	}, func(rows []testEntry[int]) []testEntry[int] {
		for i, row := range rows {
			rows[i].val = (row.val - row.key) * 3
		}
		return rows
	})
}

func TestMapChainKeepsOrderUntilPublished(t *testing.T) {
	src := NewCollectionSource([]int{1, 2}, []int{11, 22})
	g := NewGraph(nil)
	defer g.Close()
	first := Map(src, func(_ *Graph, _ int, v int) int { return v * 2 })
	next := Map(first, func(_ *Graph, _ int, v int) int { return v + 1 })
	g.NewObserver(0, func() { ReadLen(g, next) }).Run()
	old := next.resolve(g).view()
	observer := g.NewObserver(0, func() { ReadIndexOf(g, next, 2) })
	observer.Run()
	src.Insert(0, 3, 33)
	g.Post(func() {
		ReadLen(g, first)
		if key, value := old.At(0); key != 1 || value != 23 || old.Len() != 2 {
			t.Errorf("previous view after upstream publication = (%d, %d), len %d", key, value, old.Len())
		}
		observer.Dispose()
	})
	g.Drain()
	if k, v := ReadAt(g, next, 0); k != 3 || v != 67 {
		t.Fatalf("row = (%d, %d)", k, v)
	}
}
