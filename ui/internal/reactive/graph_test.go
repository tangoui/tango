package reactive

import (
	"slices"
	"sync"
	"sync/atomic"
	"testing"
)

func eqInt(a, b int) bool       { return a == b }
func eqBool(a, b bool) bool     { return a == b }
func eqString(a, b string) bool { return a == b }

func TestPostDrainOrderAndWakeOnce(t *testing.T) {
	var wakes atomic.Int32
	g := NewGraph(func() { wakes.Add(1) })
	var got []int
	g.Post(func() { got = append(got, 1) })
	g.Post(func() {
		got = append(got, 2)
		g.Post(func() { got = append(got, 3) })
	})
	if wakes.Load() != 1 {
		t.Fatalf("wake=%d, want 1 (only empty→non-empty)", wakes.Load())
	}
	if n := g.Drain(); n != 3 {
		t.Fatalf("drained %d, want 3", n)
	}
	if !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("order %v", got)
	}
	g.Post(func() {})
	if wakes.Load() != 2 {
		t.Fatalf("wake after drain=%d, want 2", wakes.Load())
	}
}

func TestPostAfterCloseDropped(t *testing.T) {
	var wakes atomic.Int32
	g := NewGraph(func() { wakes.Add(1) })
	g.Close()
	ran := false
	g.Post(func() { ran = true })
	if g.Drain() != 0 || ran || wakes.Load() != 0 {
		t.Fatal("post after close must be dropped without wake")
	}
}

func TestPostConcurrent(t *testing.T) {
	g := NewGraph(nil)
	var wg sync.WaitGroup
	var n atomic.Int32
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				g.Post(func() { n.Add(1) })
			}
		}()
	}
	wg.Wait()
	g.Drain()
	if n.Load() != 8000 {
		t.Fatalf("ran %d", n.Load())
	}
}
func TestConditionalDependencySwitch(t *testing.T) {
	g := NewGraph(nil)
	flag := NewSource(true, eqBool)
	a := NewSource(1, eqInt)
	b := NewSource(2, eqInt)
	o := g.NewObserver(0, func() {
		if flag.Read(g) {
			a.Read(g)
		} else {
			b.Read(g)
		}
	})
	o.Run()
	flag.Set(false)
	g.Drain()
	o.Run() // 现在依赖 flag、b
	a.Set(10)
	g.Drain()
	if o.Dirty() {
		t.Fatal("old dependency a must be released")
	}
	b.Set(20)
	g.Drain()
	if got := g.TakeDirty(); !slices.Equal(got, []*Observer{o}) {
		t.Fatalf("dirty queue = %v, want observer", got)
	}
}

func TestDisposeRemovesEdges(t *testing.T) {
	g := NewGraph(nil)
	a := NewSource(1, eqInt)
	o := g.NewObserver(0, func() { a.Read(g) })
	o.Run()
	o.Dispose()
	if got := a.observerCount(g); got != 0 {
		t.Fatalf("source still holds %d observers", got)
	}
}

func TestDeepChainPropagationIterative(t *testing.T) {
	const depth = 100_000
	g := NewGraph(nil)
	defer g.Close()
	root, tail := deepChain(depth)
	var got int
	o := g.NewObserver(0, func() { got = tail.Read(g) })
	o.Run()
	if got != depth {
		t.Fatalf("initial value = %d, want %d", got, depth)
	}
	root.Set(1)
	g.Drain()
	if dirty := g.TakeDirty(); !slices.Equal(dirty, []*Observer{o}) {
		t.Fatalf("dirty queue = %v, want one tail observer", dirty)
	}
	o.Run()
	if got != depth+1 {
		t.Fatalf("updated value = %d, want %d", got, depth+1)
	}
}

func deepChain(depth int) (*Source[int], *Computed[int]) {
	root := NewSource(0, eqInt)
	tail := NewComputed(func(g *Graph) int { return root.Read(g) + 1 }, eqInt)
	for range depth - 1 {
		parent := tail
		tail = NewComputed(func(g *Graph) int { return parent.Read(g) + 1 }, eqInt)
	}
	return root, tail
}
