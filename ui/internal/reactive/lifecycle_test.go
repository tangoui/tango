package reactive

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"weak"
)

func TestTwoGraphsIndependent(t *testing.T) {
	g1, g2 := NewGraph(nil), NewGraph(nil)
	s := NewSource(0, eqInt)
	r1, r2 := 0, 0
	o1 := g1.NewObserver(0, func() { r1++; s.Read(g1) })
	o1.Run()
	o2 := g2.NewObserver(0, func() { r2++; s.Read(g2) })
	o2.Run()
	s.Set(1)
	g1.Settle(4, func(o *Observer) { o.Run() })
	g2.Close()
	s.Set(2)
	g1.Settle(4, func(o *Observer) { o.Run() })
	if r1 != 3 || r2 != 1 {
		t.Fatalf("r1=%d r2=%d, want 3 and 1", r1, r2)
	}
	if s.subscriberCount() != 1 {
		t.Fatalf("closed graph still subscribed")
	}
}

func TestWriteAfterGraphClose(t *testing.T) {
	var wakes atomic.Int32
	g := NewGraph(func() { wakes.Add(1) })
	s := NewSource(0, eqInt)
	_ = s.Read(g)
	g.Close()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				s.Update(func(v int) int { return v + 1 })
			}
		}()
	}
	wg.Wait()
	if wakes.Load() != 0 {
		t.Fatal("closed graph woken")
	}
}

func TestDisposedObserverNotRetained(t *testing.T) {
	g := NewGraph(nil)
	s := NewSource(0, eqInt)
	var wp weak.Pointer[Observer]
	func() {
		o := g.NewObserver(0, func() { s.Read(g) })
		o.Run()
		wp = weak.Make(o)
		o.Dispose()
	}()
	runtime.GC()
	runtime.GC()
	if wp.Value() != nil {
		t.Fatal("disposed observer still reachable from source/graph")
	}
}

func TestCreateDisposeManyNoGrowth(t *testing.T) {
	g := NewGraph(nil)
	s := NewSource(0, eqInt)
	for i := 0; i < 100000; i++ {
		o := g.NewObserver(1, func() { s.Read(g) })
		o.Run()
		o.Dispose()
	}
	if n := s.observerCount(g); n != 0 {
		t.Fatalf("mirror still has %d observers", n)
	}
	if g.nodeCount() > 16 {
		t.Fatalf("graph retains %d nodes", g.nodeCount())
	}
}

func TestGraphCloseReleasesComputedInstance(t *testing.T) {
	g1, g2 := NewGraph(nil), NewGraph(nil)
	s := NewSource(1, eqInt)
	c := NewComputed(func(g *Graph) int { return s.Read(g) * 2 }, eqInt)
	o := g1.NewObserver(0, func() { c.Read(g1) })
	o.Run()
	c.Read(g2)
	g1.Close()

	if len(g1.computeds) != 0 || len(c.instances) != 1 || c.instances[g1] != nil {
		t.Fatal("closed graph still has a computed instance")
	}
	if !o.disposed || g1.nodeCount() != 0 {
		t.Fatal("closed graph still has active nodes")
	}
	s.Set(2)
	g2.Drain()
	if got := c.Read(g2); got != 4 {
		t.Fatalf("computed in open graph = %d, want 4", got)
	}
}

func TestComputedReleaseDuringDependentRun(t *testing.T) {
	g := NewGraph(nil)
	a, b := NewSource(1, eqInt), NewSource(2, eqInt)
	c := NewComputed(func(g *Graph) int { return a.Read(g) }, eqInt)
	o := g.NewObserver(0, func() {
		c.Read(g)
		c.Release(g)
		b.Read(g)
	})
	o.Run()

	if a.observerCount(g) != 0 || b.observerCount(g) != 1 {
		t.Fatal("releasing computed disturbed active tracking")
	}
	o.Dispose()
	if b.observerCount(g) != 0 {
		t.Fatal("source retained observer after dispose")
	}
}
