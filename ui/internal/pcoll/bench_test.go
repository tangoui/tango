package pcoll

import (
	"strconv"
	"testing"
)

func sizes(b *testing.B, f func(*testing.B, int)) {
	for _, n := range []int{1000, 10000, 100000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) { b.ReportAllocs(); f(b, n) })
	}
}
func BenchmarkSeqInsertMiddle(b *testing.B) {
	sizes(b, func(b *testing.B, n int) {
		s := FromSlice(make([]int, n))
		for b.Loop() {
			s.Insert(n/2, 1)
		}
	})
}
func BenchmarkSeqAt(b *testing.B) {
	sizes(b, func(b *testing.B, n int) {
		s := FromSlice(make([]int, n))
		i := 0
		for b.Loop() {
			s.At(i)
			i++
			if i == n {
				i = 0
			}
		}
	})
}
