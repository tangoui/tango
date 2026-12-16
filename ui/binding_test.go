package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
)

// fixtureSignal keeps the existing node-keyed fixture identity and lets
// Driver interactions inspect or replace its value from outside a build.
func fixtureSignal[T any](c *Context, id ID, init func() T) *Signal[T] {
	return *State(c, id, func() *Signal[T] {
		var value T
		if init != nil {
			value = init()
		}
		return NewSignal(value)
	})
}

func TestSliceBindingCopyOnWrite(t *testing.T) {
	initial := make([]string, 1, 2)
	initial[0] = "a"
	sel := NewSignal(initial)
	before := sel.Peek()
	d := NewDriver(func(c *Context) {
		CheckboxGroup(c, sel, []Option{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}})
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	if err := d.ClickLabel("B"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(before, []string{"a"}) || before[:2][1] != "" {
		t.Fatalf("old snapshot mutated in place: %v", before[:2])
	}
	if !slices.Equal(sel.Peek(), []string{"a", "b"}) {
		t.Fatalf("got %v", sel.Peek())
	}
}

func TestSharedBindingAcrossScopes(t *testing.T) {
	on := NewSignal(false)
	var root, badge int
	d := NewDriver(func(c *Context) {
		root++
		Scope(c, "a", func() { Switch(c, on).A11yLabel("toggle") })
		Scope(c, "b", func() { badge++; Text(c, fmt.Sprintf("on=%v", on.Get(c))) })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.EnableAccessibility()
	n := mustNode(t, d, a11y.RoleSwitch, "toggle")
	d.Click(rectOfID(t, d, ID(n.ID)).Center())
	if _, ok := d.FindText("on=true"); !ok || badge < 2 {
		t.Fatal("b did not update in the click frame")
	}
	if root != 1 {
		t.Fatalf("root reran %d times", root-1)
	}
}

func TestChangedThenPeekSeesNewValue(t *testing.T) {
	q := NewSignal("")
	var gotPeek, gotGet string
	var id ID
	d := NewDriver(func(c *Context) {
		w := Input(c, q).Placeholder("q")
		id = w.ID()
		if w.Changed() {
			gotPeek, gotGet = q.Peek(), q.Get(c)
		}
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	d.Click(rectOfID(t, d, id).Center())
	d.Type("x")
	if gotPeek != "x" || gotGet != "" {
		t.Fatalf("after Changed, Peek=%q Get=%q, want x and empty snapshot", gotPeek, gotGet)
	}
}

func TestExternalSetWhileEditing(t *testing.T) {
	q := NewSignal("abc")
	var id ID
	d := NewDriver(func(c *Context) {
		id = Input(c, q).Placeholder("q").A11yLabel("query").ID()
	}, DriverOptions{})
	defer d.Runner().Close()
	d.EnableAccessibility()
	d.Click(rectOfID(t, d, id).Center())
	if d.Runner().c.focus != id {
		t.Fatal("input did not receive focus")
	}
	done := make(chan struct{})
	go func() {
		q.Set("server")
		close(done)
	}()
	<-done
	d.Frame()
	if n := mustNode(t, d, a11y.RoleTextbox, "query"); n.Value != "server" {
		t.Fatalf("input displays %q", n.Value)
	}
	if d.Runner().c.focus != id {
		t.Fatal("focus lost")
	}
	if q.Peek() != "server" {
		t.Fatalf("widget wrote back %q", q.Peek())
	}
}

func TestFormDraftBindingsReleaseAfterRebuild(t *testing.T) {
	values := NewSignal[ProValues](ProValues{"name": "a"})
	fields := []ProField{{Key: "name", Label: "Name"}}
	d := NewDriver(func(c *Context) { ProForm(c, fields).Values(values).Show() }, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	g := d.Runner().c.graph
	before := g.MirrorCount()
	for range 5 {
		d.Frame()
	}
	if after := g.MirrorCount(); after != before {
		t.Fatalf("rebuilding the same form retained additional sources: %d -> %d", before, after)
	}
}
