package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/theme"
)

func TestColorPickerHoverLeavesPageScopeClean(t *testing.T) {
	color := NewSignal(theme.Hex("#1677ff"))
	d := NewDriver(func(c *Context) {
		Text(c, "Sibling")
		ColorPicker(c, color).Trigger(TriggerHover).A11yLabel("Accent")
	}, DriverOptions{Width: 640, Height: 400, Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	swatch, ok := d.A11yFind(a11y.RoleCombobox, "Accent")
	if !ok {
		t.Fatal("swatch missing")
	}
	root := d.r.c.rootScope
	before := root.runs
	d.Move(geom.R(swatch.Bounds.X, swatch.Bounds.Y, swatch.Bounds.W, swatch.Bounds.H).Center())
	d.Frame()
	if len(d.r.c.overlays) == 0 {
		t.Fatal("palette did not open")
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("palette hover ran the page scope %d times, want 0", runs)
	}
}

func TestConversationsHoverLeavesPageScopeClean(t *testing.T) {
	active := NewSignal("")
	d := driver(func(c *Context) {
		Text(c, "Sibling")
		Conversations(c, []Conversation{{Key: "one", Title: "Introduction"}}, active).NoGroups()
	})
	defer d.Runner().Close()
	d.Frame()
	root := d.r.c.rootScope
	before := root.runs
	d.Move(mustFind(t, d, "Introduction").Center())
	d.Frame()
	if _, ok := d.Find(ZhCN.Chat.Rename); !ok {
		t.Fatal("rename control missing on hover")
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("row hover ran the page scope %d times, want 0", runs)
	}
}
