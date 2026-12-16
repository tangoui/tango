package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

func TestHoverReadInPaintDoesNotRerun(t *testing.T) {
	builds := 0
	hoverColor := theme.Hex("#654321")
	panel := func(c *Context, _ struct{}) {
		builds++
		b := Div(c, layout.Size(50, 40))
		ia := b.Interact(input.CursorPointer)
		b.Paint(func(l *paint.List, r geom.Rect) {
			if ia.Hovered() {
				l.Fill(r, geom.Radii{}, hoverColor)
			}
		})
	}
	d := NewDriver(func(c *Context) { Comp(c, panel, struct{}{}) }, DriverOptions{Width: 150, Height: 100})
	defer d.r.Close()
	d.Frame()
	d.Move(geom.Pt(25, 20))
	if builds != 1 {
		t.Errorf("hover rebuilt the paint reader, builds = %d, want 1", builds)
	}
	for _, op := range d.r.List().Ops {
		if f, ok := op.(paint.FillRect); ok && f.Color == hoverColor {
			return
		}
	}
	t.Error("hover color did not reach the display list")
}

func TestHoverReadInBuildReruns(t *testing.T) {
	var root, reader, sibling int
	hovered := false
	panel := func(c *Context, _ struct{}) {
		reader++
		hovered = Div(c, layout.Size(50, 40)).Interact(input.CursorPointer).Hovered()
	}
	other := func(c *Context, _ struct{}) { sibling++; Text(c, "sibling") }
	d := NewDriver(func(c *Context) {
		root++
		Comp(c, panel, struct{}{})
		Comp(c, other, struct{}{})
	}, DriverOptions{Width: 150, Height: 100})
	defer d.r.Close()
	d.Frame()
	d.Move(geom.Pt(25, 20))
	if root != 1 || reader != 2 || sibling != 1 || !hovered {
		t.Fatalf("root=%d reader=%d sibling=%d hovered=%t, want 1, 2, 1, true", root, reader, sibling, hovered)
	}
}

func TestHoverOnOtherNodeDoesNotRerunReader(t *testing.T) {
	builds := 0
	panel := func(c *Context, _ struct{}) {
		builds++
		_ = Div(c, layout.Size(50, 40)).Interact(input.CursorPointer).Hovered()
		Div(c, layout.Size(50, 40)).Interact(input.CursorPointer)
	}
	d := NewDriver(func(c *Context) { Comp(c, panel, struct{}{}) }, DriverOptions{Width: 150, Height: 100})
	defer d.r.Close()
	d.Frame()
	d.Move(geom.Pt(25, 60))
	if builds != 1 {
		t.Fatalf("hovering the second node rebuilt its owner %d times, want 1", builds)
	}
}

func TestClickStillRoutesToOwner(t *testing.T) {
	var clicks, sibling int
	panel := func(c *Context, _ struct{}) {
		if Div(c, layout.Size(50, 40)).Interact(input.CursorPointer).Clicked {
			clicks++
		}
	}
	other := func(c *Context, _ struct{}) { sibling++ }
	d := NewDriver(func(c *Context) {
		Comp(c, panel, struct{}{})
		Comp(c, other, struct{}{})
	}, DriverOptions{Width: 150, Height: 100})
	defer d.r.Close()
	d.Frame()
	d.Click(geom.Pt(25, 20))
	if clicks != 1 || sibling != 1 {
		t.Fatalf("clicks=%d sibling builds=%d, want 1 each", clicks, sibling)
	}
}
