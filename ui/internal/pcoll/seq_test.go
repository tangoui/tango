package pcoll

import (
	"math/rand"
	"slices"
	"testing"
)

func checkSeq(t *testing.T, s Seq[int], a []int) {
	t.Helper()
	if s.Len() != len(a) {
		t.Fatal(s.Len(), len(a))
	}
	n := 0
	s.Range(0, len(a), func(i, v int) bool {
		if i != n || v != a[i] || s.At(i) != v {
			t.Fatal(i, v)
		}
		n++
		return true
	})
	if n != len(a) {
		t.Fatal(n)
	}
}
func TestSeqMatchesSliceRandom(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	a := make([]int, 3000)
	s := FromSlice(a)
	for j := range 20000 {
		i := r.Intn(len(a))
		switch r.Intn(3) {
		case 0:
			a = slices.Insert(a, i, j)
			s = s.Insert(i, j)
		case 1:
			a = slices.Delete(a, i, i+1)
			s = s.Delete(i)
		case 2:
			a[i] = j
			s = s.Set(i, j)
		}
		if j%100 == 99 {
			checkSeq(t, s, a)
		}
	}
	for s.Len() > 0 {
		s = s.Delete(s.Len() / 2)
	}
	checkSeq(t, s, nil)
}
func TestSeqOldVersionsUnchanged(t *testing.T) {
	var versions []Seq[int]
	var s Seq[int]
	var a []int
	for i := range 5000 {
		s = s.Insert(i, i)
		a = append(a, i)
		if i%100 == 99 {
			versions = append(versions, s)
		}
	}
	for i, v := range versions {
		checkSeq(t, v, a[:(i+1)*100])
	}
}
