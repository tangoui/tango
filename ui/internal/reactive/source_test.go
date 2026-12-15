package reactive

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestSourcePeekSetFromAnyGoroutine(t *testing.T) {
	s := NewSource(0, func(a, b int) bool { return a == b })
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				s.Update(func(v int) int { return v + 1 })
			}
		}()
	}
	wg.Wait()
	if s.Peek() != 8000 {
		t.Fatalf("peek=%d", s.Peek())
	}
}

func TestUpdateUsesLatestValue(t *testing.T) {
	g := NewGraph(nil)
	s := NewSource(0, func(a, b int) bool { return a == b })
	_ = s.Read(g)
	s.Update(func(v int) int { return v + 1 })
	s.Update(func(v int) int { return v + 1 })
	if s.Peek() != 2 {
		t.Fatalf("peek=%d, want 2", s.Peek())
	}
}

func TestReadIsSnapshotUntilDrain(t *testing.T) {
	g := NewGraph(nil)
	s := NewSource("a", func(a, b string) bool { return a == b })
	if s.Read(g) != "a" {
		t.Fatal()
	}
	s.Set("b")
	if got := s.Read(g); got != "a" {
		t.Fatalf("before drain read %q, want snapshot %q", got, "a")
	}
	g.Drain()
	if got := s.Read(g); got != "b" {
		t.Fatalf("after drain read %q, want %q", got, "b")
	}
}

func TestSetEqualIsNoop(t *testing.T) {
	var wakes atomic.Int32
	g := NewGraph(func() { wakes.Add(1) })
	s := NewSource(1, func(a, b int) bool { return a == b })
	_ = s.Read(g)
	s.Set(1)
	if wakes.Load() != 0 || g.Drain() != 0 {
		t.Fatal("equal Set must not notify")
	}
}

func TestManySetsOneNotificationPerDrain(t *testing.T) {
	g := NewGraph(nil)
	s := NewSource(0, func(a, b int) bool { return a == b })
	_ = s.Read(g)
	for i := 1; i <= 100; i++ {
		s.Set(i)
	}
	if n := g.Drain(); n > 1 {
		t.Fatalf("drained %d notifications, want coalesced to 1", n)
	}
	if s.Read(g) != 100 {
		t.Fatal()
	}
}

func TestSourceRelease(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	s := NewSource(0, nil)
	s.Read(g)
	s.Set(1)
	s.Release(g)
	s.Release(g)
	if n := g.MirrorCount(); n != 0 || s.subscriberCount() != 0 {
		t.Fatalf("remaining mirrors=%d subscribers=%d", n, s.subscriberCount())
	}
	g.Drain()
	if got := s.Read(g); got != 1 {
		t.Fatalf("new mirror read %d, want current value", got)
	}
}
