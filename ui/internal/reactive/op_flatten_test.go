package reactive

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestFlattenRandom(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource[int, int](nil, nil)
	expanded := NewCollectionSource[int, struct{}](nil, nil)
	tree := newChildren(src, randomTreeParent, nil)
	flat := newFlatten(tree, expanded)
	g.NewObserver(0, func() { ReadLen(g, flat) }).Run()
	rng := rand.New(rand.NewPCG(32, 143))
	for step := range 10_000 {
		if step%4 != 0 {
			randomCollectionEdit(src, rng, step+1)
		}
		if rng.IntN(3) == 0 {
			for range 1 + rng.IntN(3) {
				k := -1 - rng.IntN(30)
				if _, ok := expanded.Latest().Get(k); ok {
					expanded.Remove(k)
				} else {
					expanded.Insert(-1, k, struct{}{})
				}
			}
		}
		g.Drain()
		treeRows := referenceTree(snapshotEntries[int](src.Latest()), randomTreeParent)
		open := expanded.Latest()
		var want []testEntry[flatRow[int, int]]
		var flatten func(int, int)
		flatten = func(parent, depth int) {
			for _, row := range treeRows[parent] {
				want = append(want, testEntry[flatRow[int, int]]{row.key, flatRow[int, int]{row.key, row.val, depth, len(treeRows[row.key]) != 0}})
				if _, ok := open.Get(row.key); ok {
					flatten(row.key, depth+1)
				}
			}
		}
		flatten(0, 0)
		if got := snapshotEntries(flat.resolve(g).view()); !slices.Equal(got, want) {
			t.Fatalf("step %d: flattened rows = %v, want %v", step, got, want)
		}
	}
}

func TestFlattenExpandCostProportional(t *testing.T) {
	const n = 100000
	g := NewGraph(nil)
	defer g.Close()
	keys, vals := make([]int, n), make([]int, n)
	for i := range keys {
		keys[i] = i + 1
	}
	for i := 1; i <= 10; i++ {
		vals[i] = 1
	}
	src := NewCollectionSource(keys, vals)
	expanded := NewCollectionSource[int, struct{}](nil, nil)
	tree := newChildren(src, testParent, nil)
	flat := newFlatten(tree, expanded)
	g.NewObserver(0, func() { ReadLen(g, flat) }).Run()
	view := flat.resolve(g)
	cursor := view.cursor()
	defer cursor.Close()
	expanded.Insert(-1, 1, struct{}{})
	g.Drain()
	edits, reset := cursor.Next()
	if reset || len(edits) != 10 || view.view().Len() != n {
		t.Fatalf("expand produced %d edits (reset = %v), length = %d", len(edits), reset, view.view().Len())
	}
}

func TestFlattenSimultaneousNestedExpansion(t *testing.T) {
	for range 30 {
		g := NewGraph(nil)
		source := NewCollectionSource([]int{1, 2, 3}, []int{0, 1, 2})
		expanded := NewCollectionSource[int, struct{}](nil, nil)
		flat := newFlatten(newChildren(source, testParent, nil), expanded)
		g.NewObserver(0, func() { ReadLen(g, flat) }).Run()
		expanded.Batch(func(b *CollectionBatch[int, struct{}]) {
			b.Insert(-1, 1, struct{}{})
			b.Insert(-1, 2, struct{}{})
		})
		g.Drain()
		want := []testEntry[flatRow[int, int]]{
			{1, flatRow[int, int]{1, 0, 0, true}},
			{2, flatRow[int, int]{2, 1, 1, true}},
			{3, flatRow[int, int]{3, 2, 2, false}},
		}
		got := snapshotEntries(flat.resolve(g).view())
		g.Close()
		if !slices.Equal(got, want) {
			t.Fatalf("nested expansion = %v, want %v", got, want)
		}
	}
}

func TestFlattenSubtreeMovePreservesMappedValues(t *testing.T) {
	const n = 1000
	g := NewGraph(nil)
	defer g.Close()
	keys, vals := make([]int, n), make([]int, n)
	for i := range keys {
		keys[i] = i + 1
		if i >= 2 {
			vals[i] = 1
		}
	}
	source := NewCollectionSource(keys, vals)
	expanded := NewCollectionSource([]int{1}, []struct{}{{}})
	flat := newFlatten(newChildren(source, testParent, nil), expanded)
	calls := 0
	mapped := newMap(flat, func(_ *Graph, _ int, row flatRow[int, int]) int { calls++; return row.Depth })
	g.NewObserver(0, func() { ReadLen(g, mapped) }).Run()
	calls = 0
	source.Move(1, 1)
	g.Drain()
	got := mapped.resolve(g).view()
	if got.KeyAt(0) != 2 || got.KeyAt(1) != 1 || got.KeyAt(2) != 3 || got.Len() != n || calls != 0 {
		t.Fatalf("subtree move produced starting keys %d, %d, %d, len %d and %d map calls", got.KeyAt(0), got.KeyAt(1), got.KeyAt(2), got.Len(), calls)
	}
}
