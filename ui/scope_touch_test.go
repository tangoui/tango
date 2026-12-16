package ui

import "testing"

func TestTouchDirtiesOnlyCurrentScope(t *testing.T) {
	p := NewSignal(0)
	var a, b int
	d := NewDriver(func(c *Context) {
		Scope(c, "a", func() {
			a++
			if p.Get(c) == 1 && a == 2 {
				c.touch()
			}
		})
		Scope(c, "b", func() { b++ })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	p.Set(1)
	d.Frame()
	if a != 3 || b != 1 {
		t.Fatalf("a=%d b=%d, touch must rerun only a in the next round", a, b)
	}
}

func TestWakeScopeFromGoroutine(t *testing.T) {
	var wake func()
	var a, b int
	d := NewDriver(func(c *Context) {
		Scope(c, "a", func() { a++; wake = c.wakeScope() })
		Scope(c, "b", func() { b++ })
	}, DriverOptions{})
	d.Frame()
	done := make(chan struct{})
	go func() {
		wake()
		close(done)
	}()
	<-done
	if !d.NeedsFrame() {
		t.Fatal("wake must request a frame")
	}
	d.Frame()
	if a != 2 || b != 1 {
		t.Fatalf("a=%d b=%d", a, b)
	}
	d.Runner().Close()
	wake()
	if d.NeedsFrame() {
		t.Fatal("wake of closed window requested a frame")
	}
}

func TestFocusReaderInOtherScopeReruns(t *testing.T) {
	var focused ID
	var runs int
	var field ID
	d := NewDriver(func(c *Context) {
		Scope(c, "status", func() { runs++; focused = c.focusID() })
		Scope(c, "fields", func() { field = Input(c, NewSignal[string]("")).Placeholder("f").ID() })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	r, ok := d.Runner().c.RectOf(field)
	if !ok {
		t.Fatal("input not found")
	}
	d.Click(r.Center())
	if focused != field || runs < 2 {
		t.Fatalf("focus reader not rerun: focused=%x want=%x runs=%d", focused, field, runs)
	}
}

func TestWakeScopeAfterUnmountIsNoop(t *testing.T) {
	show := NewSignal(true)
	var wake func()
	d := NewDriver(func(c *Context) {
		if show.Get(c) {
			Scope(c, "a", func() { wake = c.wakeScope() })
		}
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	show.Set(false)
	d.Frame()
	wake()
	if d.NeedsFrame() {
		t.Fatal("wake of unmounted scope requested a frame")
	}
}
