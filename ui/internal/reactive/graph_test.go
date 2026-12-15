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
	o := testObserver(g, func() {
		if flag.Read(g) {
			a.Read(g)
		} else {
			b.Read(g)
		}
	})
	o.run()
	flag.Set(false)
	g.Drain()
	o.run() // 现在依赖 flag、b
	o.dirtyCount = 0
	a.Set(10)
	g.Drain()
	if o.dirtyCount != 0 {
		t.Fatal("old dependency a must be released")
	}
	b.Set(20)
	g.Drain()
	if o.dirtyCount != 1 {
		t.Fatalf("dirty=%d, want 1", o.dirtyCount)
	}
}

func TestDisposeRemovesEdges(t *testing.T) {
	g := NewGraph(nil)
	a := NewSource(1, eqInt)
	o := testObserver(g, func() { a.Read(g) })
	o.run()
	g.dispose(o.n)
	if got := a.observerCount(g); got != 0 {
		t.Fatalf("source still holds %d observers", got)
	}
}

type testObserverState struct {
	n          *node
	run        func()
	dirtyCount int
}

func testObserver(g *Graph, fn func()) *testObserverState {
	o := &testObserverState{n: &node{}}
	o.n.onDirty = func() { o.dirtyCount++ }
	o.run = func() {
		token := g.beginRun(o.n)
		defer g.endRun(o.n, token)
		fn()
	}
	return o
}
