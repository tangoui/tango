package pcoll

import (
	"maps"
	"math/rand"
	"testing"
)

func TestMapMatchesBuiltinRandom(t *testing.T) {
	var m Map[int, int]
	var versions []Map[int, int]
	var expected []map[int]int
	ref := make(map[int]int)
	r := rand.New(rand.NewSource(42))
	check := func(m Map[int, int], ref map[int]int) {
		t.Helper()
		if m.Len() != len(ref) {
			t.Fatalf("length %d, want %d", m.Len(), len(ref))
		}
		for k := range 1000 {
			got, ok := m.Get(k)
			want, present := ref[k]
			if ok != present || got != want {
				t.Fatalf("key %d: (%d, %t), want (%d, %t)", k, got, ok, want, present)
			}
		}
	}
	for i := range 20000 {
		k := r.Intn(1000)
		if r.Intn(3) == 0 {
			m = m.Delete(k)
			delete(ref, k)
		} else {
			m = m.Set(k, i)
			ref[k] = i
		}
		if i%100 == 0 {
			check(m, ref)
			versions = append(versions, m)
			expected = append(expected, maps.Clone(ref))
		}
	}
	for i, m := range versions {
		check(m, expected[i])
	}
}

func BenchmarkIndexOf(b *testing.B) {
	sizes(b, func(b *testing.B, n int) {
		values := make([]int, n)
		for i := range values {
			values[i] = i
		}
		order := NewOrder(values)
		var index Map[int, LeafID]
		order.RangeLeaves(func(key int, id LeafID) { index = index.Set(key, id) })
		key := n / 2
		for b.Loop() {
			id, _ := index.Get(key)
			order.Rank(id, func(v int) bool { return v == key })
		}
	})
}

func BenchmarkDenseInsert(b *testing.B) {
	s := NewOrder([]int{-2, -1})
	var edits int
	b.ReportAllocs()
	for b.Loop() {
		if edits == 100000 {
			s = NewOrder([]int{-2, -1})
			edits = 0
		}
		edit := s.Edit(nil)
		edit.Insert(1, edits)
		s = edit.Freeze()
		edits++
	}
}
