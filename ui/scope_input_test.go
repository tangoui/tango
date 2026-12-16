package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/input"
)

func TestClickInScopeRerunsOnlyThatScope(t *testing.T) {
	var ra, rb, clicks int
	d := NewDriver(func(c *Context) {
		Scope(c, "a", func() {
			ra++
			if Button(c, "A").Clicked() {
				clicks++
			}
		})
		Scope(c, "b", func() { rb++; Button(c, "B") })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	if err := d.ClickLabel("A"); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 || ra != 3 || rb != 1 {
		t.Fatalf("clicks=%d, builds a=%d b=%d", clicks, ra, rb)
	}
}

func TestTypingInScopeRerunsOnlyThatScope(t *testing.T) {
	var txt = NewSignal[string]("")
	var field ID
	var rb int
	d := NewDriver(func(c *Context) {
		Scope(c, "a", func() { field = Input(c, txt).Placeholder("type").ID() })
		Scope(c, "b", func() { rb++; Text(c, "b") })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	rect, ok := d.r.c.RectOf(field)
	if !ok {
		t.Fatal("input not found")
	}
	d.Click(rect.Center())
	d.Type("hi")
	if txt.Peek() != "hi" || rb != 1 {
		t.Fatalf("txt=%q, builds b=%d", txt.Peek(), rb)
	}
}

func TestHoverRerunsOwnerNotSibling(t *testing.T) {
	var ra, rb int
	d := NewDriver(func(c *Context) {
		Scope(c, "a", func() { ra++; Button(c, "A").Hovered() })
		Scope(c, "b", func() { rb++; Button(c, "B") })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	rect, ok := d.Find("A")
	if !ok {
		t.Fatal("button not found")
	}
	d.Move(rect.Center())
	if ra <= 1 || rb != 1 {
		t.Fatalf("builds a=%d b=%d", ra, rb)
	}
}

func TestRootShortcutStillFiresWhenFocusInScope(t *testing.T) {
	var field ID
	var txt = NewSignal[string]("")
	d := NewDriver(func(c *Context) {
		Menubar(c, []MenubarMenu{{Label: "File", Items: []MenubarItem{{Label: "Save"}}}})
		Scope(c, "field", func() { field = Input(c, txt).ID() })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	rect, ok := d.r.c.RectOf(field)
	if !ok {
		t.Fatal("input not found")
	}
	d.Click(rect.Center())
	if d.r.c.focus != field {
		t.Fatal("input did not receive focus")
	}
	d.Key(input.KeyF10, 0)
	if focus := d.r.c.focus; focus == field || focus == 0 {
		t.Fatalf("menubar shortcut did not move focus from the input: %x", focus)
	}
}
