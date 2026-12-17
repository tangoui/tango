package reactive

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func identityOperator(src ViewInput[int, int], rebuilds *int) ViewInput[int, int] {
	return newOperator(src, func() transformer[int, int, int, int] {
		return transformer[int, int, int, int]{
			build: func(_ *Graph, in viewReader[int, int], out *opStore[int, int]) {
				*rebuilds++
				in.Range(0, in.Len(), func(i, k, v int) bool {
					out.insert(i, k, v)
					return true
				})
			},
			apply: func(_ *Graph, in viewReader[int, int], out *opStore[int, int], edits []Change[int]) {
				for _, edit := range edits {
					switch edit.Kind {
					case Inserted:
						v, _ := in.Get(edit.Key)
						out.insert(edit.To, edit.Key, v)
					case Updated:
						v, _ := in.Get(edit.Key)
						out.update(edit.Key, v)
					case Removed:
						out.remove(edit.Key)
					case Moved:
						out.move(edit.Key, edit.To)
					}
				}
			},
		}
	})
}

func TestIdentityOperatorMatchesSourceRandom(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource[int, int](nil, nil)
	builds := 0
	op := identityOperator(src, &builds)
	g.NewObserver(0, func() { ReadLen(g, op) }).Run()
	rng := rand.New(rand.NewPCG(17, 51))
	for step := 0; step < 10_000; step++ {
		randomCollectionEdit(src, rng, step)
		g.Drain()
		want := src.Latest()
		got := op.resolve(g).view()
		if got.Len() != want.Len() {
			t.Fatalf("step %d: len = %d, want %d", step, got.Len(), want.Len())
		}
		for i := range want.Len() {
			k, v := want.At(i)
			gotK, gotV := got.At(i)
			byKey, ok := got.Get(k)
			if gotK != k || gotV != v || !ok || byKey != v || got.IndexOf(k) != i {
				t.Fatalf("step %d: row %d = (%d,%d), reverse lookup = (%d,%v,%d), want (%d,%d)", step, i, gotK, gotV, byKey, ok, got.IndexOf(k), k, v)
			}
		}
	}
}

func TestOperatorChainOfThreeIdentity(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1, 2}, []int{10, 20})
	var builds int
	op := identityOperator(identityOperator(identityOperator(src, &builds), &builds), &builds)
	value := 0
	row := g.NewObserver(0, func() { value, _ = ReadKey(g, op, 1) })
	other := g.NewObserver(0, func() { ReadKey(g, op, 2) })
	row.Run()
	other.Run()
	src.Update(1, 11)
	g.Drain()
	if got := g.TakeDirty(); !slices.Equal(got, []*Observer{row}) {
		t.Fatalf("dirty observers = %v, want the first row only", got)
	}
	row.Run()
	if value != 11 || builds != 3 {
		t.Fatalf("value = %d, builds = %d, want 11 and 3", value, builds)
	}
}

func TestOperatorReleasedWithoutReaders(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1}, []int{10})
	builds := 0
	op := identityOperator(identityOperator(src, &builds), &builds)
	o := g.NewObserver(0, func() { ReadLen(g, op) })
	o.Run()
	if len(g.operators) != 2 || len(src.cursors) != 2 {
		t.Fatalf("live operators = %d, source readers = %d", len(g.operators), len(src.cursors))
	}
	o.Dispose()
	if len(g.operators) != 0 || len(src.cursors) != 1 {
		t.Fatalf("remaining operators = %d, source readers = %d", len(g.operators), len(src.cursors))
	}
}

func TestOperatorUpstreamResetRebuildsOnce(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1}, []int{10})
	builds := [3]int{}
	op := identityOperator(identityOperator(identityOperator(src, &builds[0]), &builds[1]), &builds[2])
	value := 0
	o := g.NewObserver(0, func() { value, _ = ReadKey(g, op, 1) })
	o.Run()
	for i := range 5000 {
		src.Update(1, i)
	}
	g.Drain()
	for _, dirty := range g.TakeDirty() {
		dirty.Run()
	}
	if value != 4999 || builds != [3]int{2, 2, 2} {
		t.Fatalf("value = %d, builds per operator = %v, want 4999 and [2 2 2]", value, builds)
	}
}

func randomCollectionEdit(src *CollectionSource[int, int], rng *rand.Rand, step int) {
	before := src.Latest()
	switch op := rng.IntN(16); {
	case op == 0:
		n := rng.IntN(64)
		keys, values := make([]int, n), make([]int, n)
		for i := range n {
			keys[i], values[i] = -i-1, rng.IntN(500)
		}
		src.Reset(keys, values)
	case before.Len() == 0 || op < 5:
		src.Insert(rng.IntN(before.Len()+1), step, rng.IntN(500))
	case op < 8:
		src.Update(before.KeyAt(rng.IntN(before.Len())), rng.IntN(500))
	case op < 10:
		src.Remove(before.KeyAt(rng.IntN(before.Len())))
	case op < 13:
		src.Move(before.KeyAt(rng.IntN(before.Len())), rng.IntN(before.Len()))
	default:
		k := before.KeyAt(rng.IntN(before.Len()))
		src.Batch(func(b *CollectionBatch[int, int]) {
			b.Update(k, rng.IntN(500))
			b.Remove(k)
			b.Insert(rng.IntN(before.Len()), k, rng.IntN(500))
			b.Insert(-1, step, 42)
			b.Remove(step)
			b.Move(k, rng.IntN(before.Len()))
			b.Update(k, rng.IntN(500))
		})
	}
}
