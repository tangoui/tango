package reactive

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"testing"
)

func testGroups(src ViewInput[int, int], compare func(int, int) int) ViewInput[int, ViewInput[int, int]] {
	return newGroupBy(src, func(_ int, v int) int { return v % 5 }, compare,
		func(_ int, items ViewInput[int, int]) ViewInput[int, int] { return items })
}

func TestGroupByRandom(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource[int, int](nil, nil)
	compare := func(a, b int) int { return cmp.Compare(a/2, b/2) }
	grouped := testGroups(src, compare)
	g.NewObserver(0, func() { ReadLen(g, grouped) }).Run()
	rng := rand.New(rand.NewPCG(201, 758))
	for step := range 10_000 {
		randomCollectionEdit(src, rng, step)
		g.Drain()
		groups := map[int][]testEntry[int]{}
		var keys []int
		for _, row := range snapshotEntries[int](src.Latest()) {
			group := row.val % 5
			if len(groups[group]) == 0 {
				keys = append(keys, group)
			}
			groups[group] = append(groups[group], row)
		}
		slices.SortStableFunc(keys, compare)
		outer := grouped.resolve(g).view()
		if outer.Len() != len(keys) {
			t.Fatalf("step %d: group count = %d, want %d", step, outer.Len(), len(keys))
		}
		for i, k := range keys {
			gotK, items := outer.At(i)
			if gotK != k {
				t.Fatalf("step %d: group %d key = %d, want %d", step, i, gotK, k)
			}
			if got := snapshotEntries(items.resolve(g).view()); !slices.Equal(got, groups[k]) {
				t.Fatalf("step %d: group %d rows = %v, want %v", step, k, got, groups[k])
			}
		}
	}
}

func TestGroupByMoveBetweenGroups(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1, 2, 3}, []int{1, 2, 7})
	groups := testGroups(src, cmp.Compare[int])
	g.NewObserver(0, func() { ReadLen(g, groups) }).Run()
	old, _ := ReadKey(g, groups, 1)
	next, _ := ReadKey(g, groups, 2)
	src.Update(1, 12)
	g.Drain()
	if n := ReadLen(g, old); n != 0 {
		t.Fatalf("previous group still has %d rows", n)
	}
	want := []testEntry[int]{{1, 12}, {2, 2}, {3, 7}}
	if got := snapshotEntries(next.resolve(g).view()); !slices.Equal(got, want) {
		t.Fatalf("new group = %v, want %v", got, want)
	}
}

func TestGroupByEmptyGroupRemoved(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1, 2}, []int{1, 2})
	groups := testGroups(src, cmp.Compare[int])
	watcher := g.NewObserver(0, func() { ReadLen(g, groups) })
	watcher.Run()
	old, _ := ReadKey(g, groups, 1)
	child := g.NewObserver(0, func() { ReadLen(g, old) })
	child.Run()
	src.Remove(1)
	g.Drain()
	if _, ok := ReadKey(g, groups, 1); ok || !watcher.Dirty() || !child.Dirty() {
		t.Fatal("last member removal did not remove the group and empty its existing view")
	}
	child.Run()
	watcher.Dispose()
	src.Insert(0, 4, 6)
	g.Drain()
	if got := snapshotEntries(old.resolve(g).view()); !slices.Equal(got, []testEntry[int]{{4, 6}}) || !child.Dirty() {
		t.Fatalf("group handle after recreation = %v, dirty = %v", got, child.Dirty())
	}
	child.Dispose()
	if len(g.operators) != 0 {
		t.Fatal("group instance is still retained after its last child reader was disposed")
	}
}

func TestGroupItemsViewIsIncremental(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1, 2, 3}, []int{1, 6, 11})
	groups := testGroups(src, cmp.Compare[int])
	outer := g.NewObserver(0, func() { ReadKey(g, groups, 1) })
	outer.Run()
	items, _ := ReadKey(g, groups, 1)
	a := g.NewObserver(0, func() { ReadKey(g, items, 1) })
	b := g.NewObserver(0, func() { ReadKey(g, items, 2) })
	a.Run()
	b.Run()
	src.Update(1, 16)
	g.Drain()
	if got := g.TakeDirty(); !slices.Equal(got, []*Observer{a}) {
		t.Fatalf("dirty observers = %v, want only the edited group member", got)
	}
}

func TestGroupByOrderLabelsAfterRepeatedHeadEdits(t *testing.T) {
	const size = 450
	g := NewGraph(nil)
	defer g.Close()
	keys, vals := make([]int, size), make([]int, size)
	for i := range keys {
		keys[i], vals[i] = i, i
	}
	src := NewCollectionSource(keys, vals)
	grouped := testGroups(src, cmp.Compare[int])
	g.NewObserver(0, func() { ReadLen(g, grouped) }).Run()
	_, group := grouped.resolve(g).view().At(0)
	for i := range 2000 {
		src.Batch(func(b *CollectionBatch[int, int]) {
			b.Insert(0, size+i, i)
			b.Move(i, 204)
			b.Remove(i)
		})
		g.Drain()
		want := slices.DeleteFunc(snapshotEntries[int](src.Latest()), func(e testEntry[int]) bool { return e.val%5 != 0 })
		if got := snapshotEntries(group.resolve(g).view()); !slices.Equal(got, want) {
			t.Fatalf("step %d: group order differs from source order", i)
		}
	}
}
