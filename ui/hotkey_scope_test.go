package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/input"
)

func TestHotkeyFocusDoesNotRebuildPage(t *testing.T) {
	var hotkey *HotkeyInputW
	accel := NewSignal("")
	d := driver(func(c *Context) {
		Text(c, "Sibling")
		hotkey = HotkeyInput(c, accel).A11yLabel("Shortcut")
	})
	defer d.Runner().Close()
	d.Frame()
	root := d.r.c.rootScope
	before := root.runs
	d.Key(input.KeyTab, 0)
	if !hotkey.Recording() {
		t.Fatal("hotkey recording did not start")
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("hotkey focus reran the page scope %d times, want 0", runs)
	}
}
