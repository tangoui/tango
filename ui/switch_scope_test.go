package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
)

func TestSwitchToggleLeavesPageScopeClean(t *testing.T) {
	value := NewSignal(false)
	d := NewDriver(func(c *Context) {
		Text(c, "Sibling")
		Switch(c, value).A11yLabel("Enabled")
	}, DriverOptions{Width: 400, Height: 200, Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	sw, ok := d.A11yFind(a11y.RoleSwitch, "Enabled")
	if !ok {
		t.Fatal("switch missing")
	}
	root := d.r.c.rootScope
	before := root.runs
	d.Click(geom.R(sw.Bounds.X, sw.Bounds.Y, sw.Bounds.W, sw.Bounds.H).Center())
	if !value.Peek() {
		t.Fatal("switch did not update")
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("toggling ran the page scope %d times, want 0", runs)
	}
}
