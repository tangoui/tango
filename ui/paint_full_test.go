package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/theme"
)

func TestThemePaintSkipsIncrementalRecords(t *testing.T) {
	text := NewSignal("before")
	d := NewDriver(func(c *Context) {
		Text(c, text.Get(c))
		Button(c, "Focusable")
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	if r.c.fp.previousLen() == 0 {
		t.Fatal("first frame did not establish a regular baseline")
	}
	r.SetTheme(theme.AntDesign(theme.Dark()))
	d.Frame()
	if r.c.fp.previousLen() != 0 {
		t.Fatalf("theme frame registered %d incremental records", r.c.fp.previousLen())
	}
	if len(drawingCommands(r.List().Ops)) == 0 || len(r.c.focusList) == 0 {
		t.Fatal("theme frame lost rendering or focus output")
	}
	text.Set("after")
	d.Frame()
	if _, ok := d.FindText("after"); !ok || r.c.fp.previousLen() == 0 {
		t.Fatal("first edit after theme paint did not refresh the baseline")
	}
}

func TestThemePaintKeepsPaintOnlySignalSubscription(t *testing.T) {
	tint := NewSignal(uint8(40))
	var calls int
	d := NewDriver(func(c *Context) {
		buildRetainedTestLeaf(c, retainedTestLeaf{tint: tint, calls: &calls})
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	r.SetTheme(theme.AntDesign(theme.Dark()))
	d.Frame()
	calls = 0
	tint.Set(41)
	if !d.NeedsFrame() {
		t.Fatal("paint-only signal lost its subscription after a theme frame")
	}
	d.Frame()
	if calls != 1 {
		t.Fatalf("repaint count = %d, want one after the signal change", calls)
	}
	if r.c.rects[r.c.root.kids[0].id] == (geom.Rect{}) {
		t.Fatal("first edit after a theme frame lost semantic geometry")
	}
}
