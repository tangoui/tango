package ui

import "testing"

func TestHoverOverlayDoesNotRebuildPage(t *testing.T) {
	for _, tc := range []struct {
		name string
		show func(*Context, func())
	}{
		{"tooltip", func(c *Context, trigger func()) { Tooltip(c, "Help", trigger) }},
		{"popover", func(c *Context, trigger func()) {
			Popover(c).Title("Help").Trigger("hover").Content(func() { Text(c, "Details") }).Body(trigger)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := driver(func(c *Context) {
				Text(c, "Sibling")
				tc.show(c, func() { Button(c, "Hover target") })
			})
			defer d.Runner().Close()
			d.Frame()
			target, ok := d.Find("Hover target")
			if !ok {
				t.Fatal("overlay trigger missing")
			}
			root := d.r.c.rootScope
			before := root.runs
			d.Move(target.Center())
			d.Frame()
			if len(d.r.c.overlays) == 0 {
				t.Fatal("hover overlay did not open")
			}
			if runs := root.runs - before; runs != 0 {
				t.Errorf("hover overlay ran the page scope %d times, want 0", runs)
			}
		})
	}
}
