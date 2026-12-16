package ui

import (
	"fmt"
	"slices"
	"testing"
)

func TestUseSignalLocalAndRerunsOwnScope(t *testing.T) {
	var root int
	d := NewDriver(func(c *Context) {
		root++
		Scope(c, "counter", func() {
			n := UseSignal(c, 0)
			Text(c, fmt.Sprintf("n=%d", n.Get(c)))
			if Button(c, "inc").Clicked() {
				n.Update(func(v int) int { return v + 1 })
			}
		})
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	if err := d.ClickLabel("inc"); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.FindText("n=1"); !ok || root != 1 {
		t.Fatalf("n=1 visible=%t, root ran %d times", ok, root)
	}
}

func TestUseEffectRunsAfterFrameAndOnDepChange(t *testing.T) {
	q := NewSignal("a")
	var entries []string
	d := NewDriver(func(c *Context) {
		UseEffect(c, func(c *Context) func() {
			if c.running {
				t.Error("effect ran during construction")
			}
			v := q.Get(c)
			entries = append(entries, "run "+v)
			return func() { entries = append(entries, "clean "+v) }
		})
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	q.Set("b")
	d.Frame()
	if !slices.Equal(entries, []string{"run a", "clean a", "run b"}) {
		t.Fatalf("effect log %v", entries)
	}
}

func TestUseEffectCleanupOnUnmount(t *testing.T) {
	show := NewSignal(true)
	var entries []string
	var state *Signal[int]
	d := NewDriver(func(c *Context) {
		if show.Get(c) {
			Scope(c, "x", func() {
				state = UseSignal(c, 0)
				_ = state.Get(c)
				UseEffect(c, func(*Context) func() {
					entries = append(entries, "mount")
					return func() { entries = append(entries, "clean") }
				})
			})
		}
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	state.Set(7)
	show.Set(false)
	d.Frame()
	show.Set(true)
	d.Frame()
	if !slices.Equal(entries, []string{"mount", "clean", "mount"}) || state.Peek() != 0 {
		t.Fatalf("remount log=%v, state=%d", entries, state.Peek())
	}
}

func TestUseComputedCachesPerScope(t *testing.T) {
	source := NewSignal(3)
	d := NewDriver(func(c *Context) {
		m := UseComputed(c, func(c *Context) int { return source.Get(c) * 2 })
		Text(c, fmt.Sprint(m.Get(c)))
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	source.Set(4)
	d.Frame()
	if _, ok := d.FindText("8"); !ok {
		t.Fatal("second result missing")
	}
}

func TestHookOrderMismatchDoesNotPanicInRelease(t *testing.T) {
	flip := NewSignal(false)
	d := NewDriver(func(c *Context) {
		if flip.Get(c) {
			_ = UseSignal(c, "s")
		} else {
			_ = UseSignal(c, 1)
		}
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	flip.Set(true)
	d.Frame()
}

func TestScopeUnmountReleasesMirrors(t *testing.T) {
	show := NewSignal(true)
	d := NewDriver(func(c *Context) {
		if show.Get(c) {
			Scope(c, "x", func() { _ = UseSignal(c, 0).Get(c) })
		}
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	before := d.r.c.graph.MirrorCount()
	show.Set(false)
	d.Frame()
	if after := d.r.c.graph.MirrorCount(); after >= before {
		t.Fatalf("mirrors %d -> %d", before, after)
	}
}

func TestUseEffectCleanupOnClose(t *testing.T) {
	var cleaned int
	d := NewDriver(func(c *Context) {
		UseEffect(c, func(*Context) func() { return func() { cleaned++ } })
	}, DriverOptions{})
	d.Frame()
	done := make(chan struct{})
	go func() { d.r.Close(); close(done) }()
	<-done
	d.r.Close()
	if cleaned != 1 {
		t.Fatalf("cleanup count=%d, want 1", cleaned)
	}
}

func TestUseEffectCloseDuringBuildCleansOnExit(t *testing.T) {
	started, resume, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var frames, cleaned int
	d := NewDriver(func(c *Context) {
		UseEffect(c, func(*Context) func() { return func() { cleaned++ } })
		frames++
		if frames == 2 {
			close(started)
			<-resume
		}
	}, DriverOptions{})
	d.Frame()
	d.r.Invalidate()
	go func() { d.Frame(); close(done) }()
	<-started
	d.r.Close()
	if cleaned != 0 {
		t.Error("cleanup ran while a frame remained active")
	}
	close(resume)
	<-done
	if cleaned != 1 {
		t.Fatalf("cleanup count=%d, want 1", cleaned)
	}
}
