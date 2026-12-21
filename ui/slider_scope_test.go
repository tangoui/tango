package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
)

func TestSliderInteractionLeavesPageScopeClean(t *testing.T) {
	value := NewSignal(20.0)
	d := NewDriver(func(c *Context) {
		Text(c, "Sibling")
		Slider(c, value, 0, 100).A11yLabel("Volume")
	}, DriverOptions{Width: 400, Height: 200, Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	thumb, ok := d.A11yFind(a11y.RoleSlider, "Volume")
	if !ok {
		t.Fatal("slider missing")
	}
	at := geom.R(thumb.Bounds.X, thumb.Bounds.Y, thumb.Bounds.W, thumb.Bounds.H).Center()
	root := d.r.c.rootScope
	before := root.runs
	d.Move(at)
	d.Click(geom.Pt(at.X+35, at.Y))
	if value.Peek() <= 20 {
		t.Fatalf("slider value = %v, want greater than 20", value.Peek())
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("slider interaction ran the page scope %d times, want 0", runs)
	}
}
