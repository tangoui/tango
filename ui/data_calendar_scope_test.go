package ui

import (
	"testing"
	"time"
)

func TestCalendarPickLeavesPageScopeClean(t *testing.T) {
	selected := NewSignal(time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC))
	d := NewDriver(func(c *Context) {
		Text(c, "Page sibling")
		Calendar(c, selected).NoHeader()
	}, DriverOptions{Width: 1000, Height: 900})
	defer d.Runner().Close()
	d.Settle()

	root := d.Runner().c.rootScope
	before := root.runs
	if err := d.ClickLabel("2026-01-21"); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 1, 21, 0, 0, 0, 0, time.UTC); !selected.Peek().Equal(want) {
		t.Fatalf("selected date = %v, want %v", selected.Peek(), want)
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("picking a date ran the page scope %d times, want 0", runs)
	}
}
