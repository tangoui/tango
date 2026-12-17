package pcoll

import (
	"math/rand"
	"slices"
	"testing"
)

func TestOrderAgainstAdversarialEdits(t *testing.T) {
	initial := make([]int, 100000)
	for i := range initial {
		initial[i] = i
	}
	seq := NewOrder(initial)
	previous := seq
	current := slices.Clone(initial)
	r := rand.New(rand.NewSource(42))
	var rewrites int
	update := func(key int, leaf LeafID) { rewrites++ }
	for i := range 100000 {
		at := 1
		if i%4 == 0 {
			at = len(current) - 2
		}
		if i%4 == 1 {
			at = len(current) / 2
		}
		if i%4 == 2 {
			at = r.Intn(len(current))
		}
		key := len(initial) + i
		w := seq.Edit(update)
		w.Insert(at, key)
		current = slices.Insert(current, at, key)
		if i%2 == 0 {
			d := r.Intn(len(current))
			w.Delete(d)
			current = slices.Delete(current, d, d+1)
		}
		seq = w.Freeze()
		if i%1000 == 0 {
			for j := 0; j < len(current); j += 101 {
				k, leaf := seq.Locate(j)
				got, ok := seq.Rank(leaf, func(n int) bool { return n == k })
				if k != current[j] || got != j || !ok {
					t.Fatalf("step %d position %d: %d,%d,%t", i, j, k, got, ok)
				}
			}
		}
	}
	if rewrites > 150000*(orderLeafSize+1) {
		t.Fatalf("reindexed %d entries", rewrites)
	}
	for i := 0; i < len(initial); i += 101 {
		got, id := previous.Locate(i)
		at, ok := previous.Rank(id, func(n int) bool { return n == i })
		if got != i || at != i || !ok {
			t.Fatal(i, got, at, ok)
		}
	}
}
