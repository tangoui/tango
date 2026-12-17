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

func TestRankOfLabelAfterDenseInserts(t *testing.T) {
	s := FromSlice([]int{-2, -1})
	var relabels int
	for i := range 100000 {
		s = s.InsertRelabel(1, i, func(_ int, _, _ uint64) { relabels++ })
		if i%1000 == 999 {
			for j := range s.Len() {
				label := s.LabelAt(j)
				if rank, ok := s.RankOfLabel(label); !ok || rank != j {
					t.Fatalf("step %d: label %d ranks %d, want %d", i, label, rank, j)
				}
			}
		}
	}
	if relabels == 0 {
		t.Fatal("did not exercise relabeling")
	}
}

func BenchmarkIndexOf(b *testing.B) {
	sizes(b, func(b *testing.B, n int) {
		s := FromSlice(make([]int, n))
		var m Map[int, uint64]
		for i := range n {
			m = m.Set(i, s.LabelAt(i))
		}
		middle := n / 2
		for b.Loop() {
			label, _ := m.Get(middle)
			s.RankOfLabel(label)
		}
	})
}

func BenchmarkDenseInsert(b *testing.B) {
	s := FromSlice([]int{-2, -1})
	var edits int
	for b.Loop() {
		if edits == 100000 {
			s = FromSlice([]int{-2, -1})
			edits = 0
		}
		s = s.Insert(1, edits)
		edits++
	}
}
