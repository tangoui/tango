package ui

import (
	"bytes"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/theme"
)

func TestFormItemBlurRebuildsItemOnly(t *testing.T) {
	value := NewSignal("")
	siblingRuns := 0
	d := NewDriver(func(c *Context) {
		f := Form(c).Vertical()
		f.Body(func() {
			f.Item("Email").Rules(value, MinLen(3, "Email required")).ValidateTrigger(ValidateOnBlur).
				Body(func() { Input(c, value).A11yLabel("Email") })
			f.Item("").Body(func() {
				siblingRuns++
				Button(c, "Following")
			})
		})
	}, DriverOptions{Width: 500, Height: 400, Accessibility: true, Theme: theme.Shadcn()})
	defer d.Runner().Close()
	d.Frame()
	field, ok := d.A11yFind(a11y.RoleTextbox, "Email")
	if !ok {
		t.Fatal("form field missing")
	}
	d.Click(geom.R(field.Bounds.X, field.Bounds.Y, field.Bounds.W, field.Bounds.H).Center())
	d.Type("x")
	before, beforeRuns := mustFind(t, d, "Following"), siblingRuns
	root := d.r.c.rootScope
	beforeRoot := root.runs
	d.Key(input.KeyTab, 0)
	after := mustFind(t, d, "Following")
	if _, ok := d.FindText("Email required"); !ok || after.Y <= before.Y {
		t.Fatalf("validation did not move the following item: %v → %v", before, after)
	}
	if siblingRuns != beforeRuns || root.runs != beforeRoot {
		t.Fatalf("blur reran page %d times and sibling %d times", root.runs-beforeRoot, siblingRuns-beforeRuns)
	}
	pixels := bytes.Clone(d.Image().Pix)
	d.Runner().Invalidate()
	d.Settle()
	if next := mustFind(t, d, "Following"); next != after || !bytes.Equal(d.Image().Pix, pixels) {
		t.Fatalf("blur frame differs from full rebuild: following item %v vs %v", after, next)
	}
}
