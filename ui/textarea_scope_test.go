package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
)

func TestTextAreaTypingLeavesPageScopeClean(t *testing.T) {
	value := NewSignal("")
	d := NewDriver(func(c *Context) {
		Text(c, "Sibling")
		TextArea(c, value).A11yLabel("Notes").AutoSize(2, 5).ShowCount()
	}, DriverOptions{Width: 640, Height: 400, Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	editor, ok := d.A11yFind(a11y.RoleTextbox, "Notes")
	if !ok {
		t.Fatal("text area missing")
	}
	d.Click(geom.R(editor.Bounds.X, editor.Bounds.Y, editor.Bounds.W, editor.Bounds.H).Center())
	root := d.r.c.rootScope
	before := root.runs
	d.Type("a")
	if got := value.Peek(); got != "a" {
		t.Fatalf("text area value = %q, want a", got)
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("typing ran the page scope %d times, want 0", runs)
	}
}
