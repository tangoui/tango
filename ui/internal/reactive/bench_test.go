package reactive

import (
	"fmt"
	"testing"
)

func BenchmarkReadTracked(b *testing.B) {
	const count = 10_000
	g := NewGraph(nil)
	defer g.Close()
	sources := make([]*Source[int], count)
	for i := range sources {
		sources[i] = NewSource(i, eqInt)
	}
	o := g.NewObserver(0, func() {
		for _, s := range sources {
			s.Read(g)
		}
	})
	o.Run()
	for b.Loop() {
		o.Run()
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/(float64(b.N)*count), "ns/Read")
}

func BenchmarkFanout10k(b *testing.B) {
	g := NewGraph(nil)
	defer g.Close()
	s := NewSource(0, eqInt)
	for range 10_000 {
		g.NewObserver(0, func() { s.Read(g) }).Run()
	}
	run := func(*Observer) {}
	for value := 1; b.Loop(); value++ {
		s.Set(value)
		if rounds, err := g.Settle(1, run); rounds != 1 || err != nil {
			b.Fatalf("settle returned (%d, %v), want (1, nil)", rounds, err)
		}
	}
}

func BenchmarkOneOfManyChanges(b *testing.B) {
	for _, count := range []int{1_000, 10_000, 100_000} {
		b.Run(fmt.Sprintf("n=%d", count), func(b *testing.B) {
			g := NewGraph(nil)
			defer g.Close()
			var changed *Source[int]
			for i := range count {
				s := NewSource(0, eqInt)
				g.NewObserver(0, func() { s.Read(g) }).Run()
				if i == count/2 {
					changed = s
				}
			}
			run := (*Observer).Run
			for value := 1; b.Loop(); value++ {
				changed.Set(value)
				if rounds, err := g.Settle(1, run); rounds != 1 || err != nil {
					b.Fatalf("settle returned (%d, %v), want (1, nil)", rounds, err)
				}
			}
		})
	}
}

func BenchmarkDiamondDepth(b *testing.B) {
	g := NewGraph(nil)
	defer g.Close()
	root := NewSource(0, eqInt)
	c := NewComputed(func(g *Graph) int { return root.Read(g) + 1 }, eqInt)
	for range 99 {
		parent := c
		c = NewComputed(func(g *Graph) int { return parent.Read(g) + 1 }, eqInt)
	}
	c.Read(g)
	for value := 1; b.Loop(); value++ {
		root.Set(value)
		g.Drain()
		if got := c.Read(g); got != value+100 {
			b.Fatalf("computed returned %d, want %d", got, value+100)
		}
	}
}

func BenchmarkDeepChain(b *testing.B) {
	for _, depth := range []int{1_000, 10_000, 100_000} {
		b.Run(fmt.Sprintf("n=%d", depth), func(b *testing.B) {
			g := NewGraph(nil)
			defer g.Close()
			root, tail := deepChain(depth)
			tail.Read(g)
			for value := 1; b.Loop(); value++ {
				root.Set(value)
				g.Drain()
				if got := tail.Read(g); got != value+depth {
					b.Fatalf("computed returned %d, want %d", got, value+depth)
				}
			}
		})
	}
}
