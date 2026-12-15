package reactive

import "testing"

func TestDiamondNoGlitchSingleEval(t *testing.T) {
	g := NewGraph(nil)
	a := NewSource(1, eqInt)
	var bRuns, cRuns, dRuns int
	b := NewComputed(func(g *Graph) int { bRuns++; return a.Read(g) * 2 }, eqInt)
	c := NewComputed(func(g *Graph) int { cRuns++; return a.Read(g) + 1 }, eqInt)
	var seen [][2]int
	d := NewComputed(func(g *Graph) int {
		dRuns++
		x, y := b.Read(g), c.Read(g)
		seen = append(seen, [2]int{x, y})
		return x + y
	}, eqInt)
	if d.Read(g) != 4 {
		t.Fatal()
	}
	a.Set(5)
	g.Drain()
	if d.Read(g) != 16 {
		t.Fatalf("d=%d, want 16", d.Read(g))
	}
	if bRuns != 2 || cRuns != 2 || dRuns != 2 {
		t.Fatalf("runs b=%d c=%d d=%d, want 2 each", bRuns, cRuns, dRuns)
	}
	for _, p := range seen {
		if !(p == [2]int{2, 2} || p == [2]int{10, 6}) {
			t.Fatalf("glitch: d saw %v", p)
		}
	}
}

func TestComputedEqualStopsPropagation(t *testing.T) {
	g := NewGraph(nil)
	a := NewSource(1, eqInt)
	parity := NewComputed(func(g *Graph) int { return a.Read(g) % 2 }, eqInt)
	var runs int
	label := NewComputed(func(g *Graph) int { runs++; return parity.Read(g) }, eqInt)
	label.Read(g)
	a.Set(3)
	g.Drain()
	label.Read(g)
	if runs != 1 {
		t.Fatalf("label recomputed %d times, want 1 (parity unchanged)", runs)
	}
}

func TestComputedLazy(t *testing.T) {
	g := NewGraph(nil)
	a := NewSource(1, eqInt)
	var runs int
	c := NewComputed(func(g *Graph) int { runs++; return a.Read(g) }, eqInt)
	c.Read(g)
	for i := 2; i < 10; i++ {
		a.Set(i)
		g.Drain()
	}
	if runs != 1 {
		t.Fatalf("computed ran %d times without being read", runs)
	}
}

func TestComputedPerGraph(t *testing.T) {
	g1, g2 := NewGraph(nil), NewGraph(nil)
	a := NewSource(1, eqInt)
	c := NewComputed(func(g *Graph) int { return a.Read(g) * 10 }, eqInt)
	if c.Read(g1) != 10 || c.Read(g2) != 10 {
		t.Fatal()
	}
	a.Set(2)
	g1.Drain()
	if c.Read(g1) != 20 {
		t.Fatal("g1 drained")
	}
	if c.Read(g2) != 10 {
		t.Fatal("g2 not drained yet must keep its snapshot")
	}
}

func TestComputedPanicLeavesGraphUsable(t *testing.T) {
	g := NewGraph(nil)
	a := NewSource(0, eqInt)
	c := NewComputed(func(g *Graph) int {
		if a.Read(g) == 1 {
			panic("boom")
		}
		return a.Read(g)
	}, eqInt)
	c.Read(g)
	a.Set(1)
	g.Drain()
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("panic must propagate")
			}
		}()
		c.Read(g)
	}()
	a.Set(2)
	g.Drain()
	if c.Read(g) != 2 {
		t.Fatal("graph must recover after panic")
	}
	if g.trackingDepth() != 0 {
		t.Fatal("tracking stack leaked")
	}
}
