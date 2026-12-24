package ui

import (
	"bytes"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/theme"
)

func TestLabelRebuildResetsModifiers(t *testing.T) {
	var label, title *Label
	styled := true
	level := 4
	page := func(c *Context) {
		label = Text(c, "plain text")
		if styled {
			label.Italic().Size(22).Code().Mark().Underline().Delete().NoWrap().
				Color(theme.Color{R: 255, A: 255}).Stroke(1, theme.Color{A: 255}).Disabled()
		}
		title = Title(c, "heading", level)
	}
	opts := DriverOptions{Width: 300, Height: 180, Accessibility: true}
	d := NewDriver(page, opts)
	t.Cleanup(d.r.Close)
	d.Frame()
	originalLabel, originalTitle := label, title
	styled, level = false, 2
	d.r.Invalidate()
	rebuilt := bytes.Clone(d.Frame().Pix)

	if label != originalLabel || title != originalTitle {
		t.Fatal("rebuild allocated a new label object")
	}
	heading, ok := d.A11yFind(a11y.RoleHeading, "heading")
	if !ok || heading.Level != 2 {
		t.Fatalf("rebuilt heading semantics = %+v", heading)
	}
	fresh := NewDriver(page, opts)
	t.Cleanup(fresh.r.Close)
	if !bytes.Equal(rebuilt, fresh.Frame().Pix) {
		t.Fatal("retained label after resetting modifiers differs from a fresh frame")
	}
}

func TestLabelRebuildAllocationBudget(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	t.Setenv("TANGO_PAINT_SHADOW", "0")
	const count = 120
	r := NewRunner(func(c *Context) {
		for range count {
			Text(c, "row").Size(14).NoWrap()
		}
	}, RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	r.Attach(&damageWin{size: geom.Size{W: 240, H: 120}, scale: 1})
	t.Cleanup(r.Close)
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	got := testing.AllocsPerRun(12, func() {
		r.Invalidate()
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
	})
	t.Logf("%.0f allocations per rebuild of %d labels", got, count)
	if got > count/2+40 {
		t.Fatalf("got %.0f allocations, want at most %d", got, count/2+40)
	}
}
