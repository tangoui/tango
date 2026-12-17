package ui

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestHeightIndexMatchesPrefixSumRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(2, 3))
	type row struct {
		key int
		h   float32
	}
	var index heightIndex
	var rows []row
	for step := range 3000 {
		height := float32(1+rng.IntN(200)) / 4
		action := rng.IntN(4)
		if len(rows) == 0 || action < 2 {
			at := rng.IntN(len(rows) + 1)
			rows = slices.Insert(rows, at, row{step, height})
			index.insert(at, step, height)
		} else {
			at := rng.IntN(len(rows))
			if action == 2 {
				rows[at].h = height
				index.set(rows[at].key, at, height)
			} else {
				rows = slices.Delete(rows, at, at+1)
				index.remove(at)
			}
		}
		var offset float32
		for i, row := range rows {
			if got := index.offsetOf(i); got != offset {
				t.Fatalf("step %d: offsetOf(%d) = %g, want %g", step, i, got, offset)
			}
			if got := index.indexAt(offset); got != i {
				t.Fatalf("step %d: indexAt(%g) = %d, want %d", step, offset, got, i)
			}
			if got := index.indexAt(offset + row.h/2); got != i {
				t.Fatalf("step %d: middle of row %d resolves to %d", step, i, got)
			}
			offset += row.h
		}
		if got := index.offsetOf(len(rows)); got != offset {
			t.Fatalf("step %d: total = %g, want %g", step, got, offset)
		}
		if got := index.indexAt(offset); got != len(rows) {
			t.Fatalf("step %d: end resolves to %d, want %d", step, got, len(rows))
		}
	}
	for i := len(rows); i > 0; i-- {
		index.remove(0)
		if got := index.len(); got != i-1 {
			t.Fatalf("length after removal = %d, want %d", got, i-1)
		}
	}
}

func runHeightIndexEdit(b *testing.B, n int) {
	var index heightIndex
	for i := range n {
		index.insert(i, i, 20)
	}
	// A streaming height update followed by the two viewport lookups.
	height := float32(20)
	for b.Loop() {
		height = 41 - height
		index.set(n-1, n-1, height)
		end := index.offsetOf(n)
		if at := index.indexAt(end - 1); at != n-1 {
			b.Fatalf("last visible row = %d, want %d", at, n-1)
		}
	}
}

func BenchmarkHeightIndexEdit(b *testing.B) {
	for _, n := range []int{1_000, 10_000, 100_000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) { runHeightIndexEdit(b, n) })
	}
}

func TestHeightIndexScalesLog(t *testing.T) {
	if testing.Short() {
		t.Skip("timed scaling check")
	}
	var rates []float64
	for _, n := range []int{1_000, 10_000, 100_000} {
		result := testing.Benchmark(func(b *testing.B) { runHeightIndexEdit(b, n) })
		rate := float64(result.T.Nanoseconds()) / float64(result.N)
		rates = append(rates, rate)
	}
	if ratio := slices.Max(rates) / slices.Min(rates); ratio > 2 {
		t.Fatalf("height edit and viewport lookup at 1k/10k/100k = %v ns/op, ratio %.2f exceeds 2", rates, ratio)
	}
	t.Logf("height edit and viewport lookup at 1k/10k/100k = %v ns/op", rates)
}
