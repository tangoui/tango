package reactive

import (
	"errors"
	"slices"
	"testing"
)

func TestObserverRegistrationAllocation(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	const count = 128
	var observers [count]*Observer
	run := func() {
		for i := range observers {
			observers[i] = g.NewObserver(0, func() {})
		}
		if g.ObserverCount() != count {
			t.Fatalf("live observers = %d, want %d", g.ObserverCount(), count)
		}
		for i := range observers {
			observers[i].Dispose()
			observers[i] = nil
		}
		if g.ObserverCount() != 0 {
			t.Fatal("disposed observers remained registered")
		}
	}
	if got := testing.AllocsPerRun(10, run); got > count+8 {
		t.Fatalf("observer registration allocated %.0f times for %d observers", got, count)
	}
}

func TestObserverWritesOwnDependency(t *testing.T) {
	g := NewGraph(nil)
	count := NewSource(0, eqInt)
	clicks := 1
	var shown []int
	o := g.NewObserver(0, func() {
		shown = append(shown, count.Read(g))
		if clicks > 0 {
			clicks--
			count.Set(count.Peek() + 1)
		}
	})
	o.Run()
	rounds, err := g.Settle(8, func(o *Observer) { o.Run() })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(shown, []int{0, 1}) {
		t.Fatalf("shown %v, want [0 1]", shown)
	}
	if rounds != 1 {
		t.Fatalf("rounds=%d, want 1", rounds)
	}
}

func TestCascadeLimit(t *testing.T) {
	g := NewGraph(nil)
	n := NewSource(0, eqInt)
	o := g.NewObserver(0, func() { n.Set(n.Read(g) + 1) }) // 永不收敛
	o.Run()
	rounds, err := g.Settle(5, func(o *Observer) { o.Run() })
	if !errors.Is(err, ErrCascadeLimit) || rounds != 5 {
		t.Fatalf("rounds=%d err=%v", rounds, err)
	}
	if !o.Dirty() {
		t.Fatal("unsettled observer must stay queued for next frame")
	}
}

func TestDirtyOrderByDepthThenCreation(t *testing.T) {
	g := NewGraph(nil)
	s := NewSource(0, eqInt)
	var order []string
	mk := func(name string, depth int) *Observer {
		o := g.NewObserver(depth, func() { s.Read(g); order = append(order, name) })
		o.Run()
		return o
	}
	mk("child", 2)
	mk("root", 0)
	mk("mid-a", 1)
	mk("mid-b", 1)
	order = nil
	s.Set(1)
	g.Settle(4, func(o *Observer) { o.Run() })
	if !slices.Equal(order, []string{"root", "mid-a", "mid-b", "child"}) {
		t.Fatalf("order %v", order)
	}
}

func TestObserverCheckSkipsWhenComputedUnchanged(t *testing.T) {
	g := NewGraph(nil)
	a := NewSource(1, eqInt)
	parity := NewComputed(func(g *Graph) int { return a.Read(g) % 2 }, eqInt)
	runs := 0
	o := g.NewObserver(0, func() { runs++; parity.Read(g) })
	o.Run()
	a.Set(3)
	g.Settle(4, func(o *Observer) { o.Run() })
	if runs != 1 {
		t.Fatalf("observer ran %d times, want 1", runs)
	}
}

func TestMarkDirtyWithoutSourceChange(t *testing.T) {
	g := NewGraph(nil)
	runs := 0
	o := g.NewObserver(0, func() { runs++ })
	o.Run()
	o.MarkDirty()
	g.Settle(4, func(o *Observer) { o.Run() })
	if runs != 2 {
		t.Fatalf("runs=%d", runs)
	}
}
