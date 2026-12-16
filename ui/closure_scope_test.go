package ui

import (
	"fmt"
	"testing"

	"github.com/tangoui/tango/ui/input"
)

func TestBodyClosureRerunsAlone(t *testing.T) {
	value := NewSignal(1)
	var root, body int
	d := NewDriver(func(c *Context) {
		root++
		Div(c).Body(func() {
			body++
			Text(c, fmt.Sprint(value.Get(c)))
		})
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	value.Set(2)
	d.Frame()
	if root != 1 || body != 2 {
		t.Fatalf("build counts root=%d body=%d, want 1 and 2", root, body)
	}
	if _, ok := d.FindText("2"); !ok {
		t.Fatal("updated body text missing")
	}
}

func TestBodyClosureWithoutReadsKeepsNoObserver(t *testing.T) {
	d := NewDriver(func(c *Context) {
		for range 10_000 {
			Div(c).Body(func() { Div(c).Body(func() { Text(c, "static") }) })
		}
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	if count := d.r.c.graph.ObserverCount(); count != 1 {
		t.Fatalf("observer count = %d, want root only", count)
	}
}

func TestDeferredBodyClosureReleasesItsLogEntry(t *testing.T) {
	tick := NewSignal(0)
	var deferred *lazy
	d := NewDriver(func(c *Context) {
		deferred = c.lazy(c.cur, func() {
			Div(c).Body(func() { Text(c, "static") })
		})
		Div(c).Body(func() { Text(c, fmt.Sprint(tick.Get(c))) })
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	if count := d.r.c.graph.ObserverCount(); count != 2 {
		t.Fatalf("observer count = %d, want root and signal reader", count)
	}
	if len(deferred.log.entries) != 0 {
		t.Fatalf("deferred log still holds %d entries after folding", len(deferred.log.entries))
	}
	tick.Set(1)
	d.Frame()
	if _, ok := d.FindText("static"); !ok {
		t.Fatal("deferred body output disappeared on sibling update")
	}
}

func TestBodyClosureSeesNewParentLocals(t *testing.T) {
	label, value := NewSignal("old"), NewSignal(1)
	d := NewDriver(func(c *Context) {
		name := label.Get(c)
		Div(c).Body(func() { Text(c, fmt.Sprintf("%s %d", name, value.Get(c))) })
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	label.Set("new")
	d.Frame()
	value.Set(2)
	d.Frame()
	if _, ok := d.FindText("new 2"); !ok {
		t.Fatal("body did not retain the new closure")
	}
}

func TestSkippedClosureReplaysRegistrations(t *testing.T) {
	tick, open := NewSignal(0), NewSignal(true)
	var dialogs int
	d := NewDriver(func(c *Context) {
		Div(c).Body(func() { Text(c, fmt.Sprint(tick.Get(c))) })
		Div(c).Body(func() {
			dialogs++
			Modal(c, open, "Hello").Body(func() { Text(c, "inside") })
		})
	}, DriverOptions{})
	defer d.r.Close()
	d.Settle()
	before := dialogs
	tick.Set(1)
	d.Frame()
	if dialogs != before {
		t.Fatal("dialog closure reran on a sibling update")
	}
	if _, ok := d.FindText("inside"); !ok {
		t.Fatal("skipped dialog disappeared")
	}
	d.Key(input.KeyEscape, 0)
	if open.Peek() {
		t.Fatal("Escape did not reach the skipped dialog")
	}
}

func TestInputInsideClosureRerunsClosure(t *testing.T) {
	var root, clicks int
	d := NewDriver(func(c *Context) {
		root++
		Div(c).Body(func() {
			if Button(c, "Click").Clicked() {
				clicks++
			}
		})
	}, DriverOptions{})
	defer d.r.Close()
	d.Settle()
	d.ClickLabel("Click")
	if root != 1 || clicks != 1 {
		t.Fatalf("root built %d times and handled %d clicks", root, clicks)
	}
}
