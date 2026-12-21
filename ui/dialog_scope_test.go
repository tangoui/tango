package ui

import (
	"github.com/tangoui/tango/ui/input"
	"testing"
)

func TestDialogCloseLeavesPageScopeClean(t *testing.T) {
	for _, tc := range []struct {
		name string
		show func(*Context, *Signal[bool])
	}{
		{"modal", func(c *Context, open *Signal[bool]) { Modal(c, open, "Dialog").Body(func() {}) }},
		{"drawer", func(c *Context, open *Signal[bool]) { Drawer(c, open, "Dialog").Body(func() {}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			open := NewSignal(true)
			d := driver(func(c *Context) {
				Text(c, "Sibling")
				tc.show(c, open)
			})
			defer d.Runner().Close()
			d.Frame()
			root := d.r.c.rootScope
			before := root.runs
			d.Key(input.KeyEscape, 0)
			if open.Peek() {
				t.Fatal("dialog stayed open")
			}
			if runs := root.runs - before; runs != 0 {
				t.Errorf("closing ran the page scope %d times, want 0", runs)
			}
		})
	}
}
