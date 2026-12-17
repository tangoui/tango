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
