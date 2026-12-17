package reactive

import (
	"math/rand/v2"
	"slices"
	"testing"
)

type testEntry[V any] struct {
	key int
	val V
}

func snapshotEntries[V any](view viewReader[int, V]) []testEntry[V] {
	var entries []testEntry[V]
	view.Range(0, view.Len(), func(_ int, k int, v V) bool {
		entries = append(entries, testEntry[V]{key: k, val: v})
		return true
	})
	return entries
}

func checkOperatorRandom[W comparable](t *testing.T, steps int, build func(ViewInput[int, int]) ViewInput[int, W], ref func([]testEntry[int]) []testEntry[W]) {
	t.Helper()
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource[int, int](nil, nil)
	output := build(src)
	g.NewObserver(0, func() { ReadLen(g, output) }).Run()
	rng := rand.New(rand.NewPCG(354, 817))
	for step := range steps {
		randomCollectionEdit(src, rng, step)
		g.Drain()
		view := output.resolve(g).view()
		got, want := snapshotEntries(view), ref(snapshotEntries[int](src.Latest()))
		if !slices.Equal(got, want) {
			t.Fatalf("step %d: output = %v, want %v", step, got, want)
		}
		for i, item := range want {
			v, ok := view.Get(item.key)
			if !ok || v != item.val || view.IndexOf(item.key) != i {
				t.Fatalf("step %d: reverse lookup for row %d failed, row = %v", step, i, item)
			}
		}
	}
}
