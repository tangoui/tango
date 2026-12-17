package reactive

import (
	"cmp"
	"slices"
	"testing"
)

func TestSortRandomStable(t *testing.T) {
	checkOperatorRandom(t, 10_000, func(src ViewInput[int, int]) ViewInput[int, int] {
		return newSort(src, func(_ *Graph, a, b opEntry[int, int]) int { return cmp.Compare(a.val%7, b.val%7) })
	}, func(entries []testEntry[int]) []testEntry[int] {
		slices.SortStableFunc(entries, func(a, b testEntry[int]) int { return cmp.Compare(a.val%7, b.val%7) })
		return entries
	})
}

func TestSortUpdateWithoutMoveKeepsPositionReaders(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1, 2, 3}, []int{10, 20, 30})
	view := newSort(src, func(_ *Graph, a, b opEntry[int, int]) int { return cmp.Compare(a.val, b.val) })
	position := g.NewObserver(0, func() { ReadKeyAt(g, view, 1); ReadIndexOf(g, view, 2) })
	value := g.NewObserver(0, func() { ReadKey(g, view, 2) })
	position.Run()
	value.Run()
	cursor := view.resolve(g).cursor()
	defer cursor.Close()
	src.Update(2, 21)
	g.Drain()
	if got := g.TakeDirty(); !slices.Equal(got, []*Observer{value}) {
		t.Fatalf("dirty observers = %v, want only the value reader", got)
	}
	edits, reset := cursor.Next()
	if reset || len(edits) != 1 || edits[0].Kind != Updated || edits[0].Key != 2 {
		t.Fatalf("sorted edits = %v (reset %v), want an update for 2", edits, reset)
	}
}

func TestSortComparatorSignalRecomputes(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1, 2, 3}, []int{10, 20, 30})
	direction := NewSource(1, func(a, b int) bool { return a == b })
	view := newSort(src, func(g *Graph, a, b opEntry[int, int]) int { return direction.Read(g) * cmp.Compare(a.val, b.val) })
	g.NewObserver(0, func() { ReadLen(g, view) }).Run()
	direction.Set(-1)
	src.Insert(0, 4, 20)
	g.Drain()
	want := []testEntry[int]{{3, 30}, {4, 20}, {2, 20}, {1, 10}}
	if got := snapshotEntries(view.resolve(g).view()); !slices.Equal(got, want) {
		t.Fatalf("sorted rows = %v, want %v", got, want)
	}
}

func TestSortStableBatchReordersSeveralEqualKeys(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1, 2, 3, 4, 5}, []int{1, 1, 2, 2, 1})
	view := newSort(src, func(_ *Graph, a, b opEntry[int, int]) int { return cmp.Compare(a.val, b.val) })
	g.NewObserver(0, func() { ReadLen(g, view) }).Run()
	pureMove := g.NewObserver(0, func() { ReadKey(g, view, 5) })
	pureMove.Run()
	src.Batch(func(b *CollectionBatch[int, int]) {
		b.Move(5, 0)
		b.Move(1, 4)
		b.Update(4, 1)
		b.Remove(3)
		b.Insert(1, 6, 2)
	})
	g.Drain()
	want := []testEntry[int]{{5, 1}, {2, 1}, {4, 1}, {1, 1}, {6, 2}}
	if got := snapshotEntries(view.resolve(g).view()); !slices.Equal(got, want) {
		t.Fatalf("sorted rows = %v, want %v", got, want)
	}
	if pureMove.Dirty() {
		t.Fatal("moving a key dirtied the value reader")
	}
}
