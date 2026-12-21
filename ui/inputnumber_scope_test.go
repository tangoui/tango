package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
)

func TestInputNumberTypingLeavesPageScopeClean(t *testing.T) {
	value := NewSignal(0.0)
	d := NewDriver(func(c *Context) {
		Text(c, "Sibling")
		InputNumber(c, value).A11yLabel("Quantity")
	}, DriverOptions{Width: 400, Height: 200, Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	field, ok := d.A11yFind(a11y.RoleSpinButton, "Quantity")
	if !ok {
		t.Fatal("quantity input missing")
	}
	d.Click(geom.Pt(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2))
	d.Key(input.KeyEnd, 0)

	root := d.r.c.rootScope
	before := root.runs
	d.Type("5")
	if got := value.Peek(); got != 5 {
		t.Fatalf("quantity = %v, want 5", got)
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("typing ran the page scope %d times, want 0", runs)
	}
}
