package ui

import (
	"fmt"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
)

func TestScrollbarDragBuildsOnlyWhenOffsetChanges(t *testing.T) {
	for _, axis := range []struct {
		name       string
		horizontal bool
		rtl        bool
	}{{name: "vertical"}, {name: "horizontal", horizontal: true}, {name: "horizontal RTL", horizontal: true, rtl: true}} {
		t.Run(axis.name, func(t *testing.T) {
			var sb *ScrollBox
			d := newPerfDriver(func(c *Context) {
				dir := LTR
				if axis.rtl {
					dir = RTL
				}
				ConfigProvider(c).Direction(dir).Body(func() {
					if axis.horizontal {
						sb = ScrollH(c, func() { Div(c, layout.W(2000)).Body(nil) }, layout.Size(300, 160)).Always()
					} else {
						sb = Scroll(c, func() { Div(c, layout.H(2000)).Body(nil) }, layout.Size(160, 300)).Always()
					}
				})
			}, false)
			d.Frame()
			r := d.r.c.rects[sb.ID()]
			start, middle := geom.Pt(r.Right()-3, r.Y+5), geom.Pt(r.Right()-3, r.Center().Y)
			if axis.horizontal {
				start, middle = geom.Pt(r.X+5, r.Bottom()-3), geom.Pt(r.Center().X, r.Bottom()-3)
				if axis.rtl {
					start.X = r.Right() - 5
				}
			}
			d.Inject(input.Pointer{Kind: input.Press, Pos: start})
			d.Frame()
			before := d.r.c.pass
			d.Inject(input.Pointer{Kind: input.Move, Pos: middle})
			d.Frame()
			if builds := d.r.c.pass - before; builds != 2 {
				t.Errorf("drag move built %d times, want two input passes", builds)
			}
			x, y := sb.Offset()
			if (axis.horizontal && x <= 0) || (!axis.horizontal && y <= 0) {
				t.Fatal("drag did not change the offset")
			}
			before = d.r.c.pass
			d.Frame() // a redraw while the pointer is held still
			if builds := d.r.c.pass - before; builds != 0 {
				t.Errorf("stationary redraw built %d times, want zero", builds)
			}
			if gotX, gotY := sb.Offset(); gotX != x || gotY != y {
				t.Errorf("stationary redraw moved the offset from (%v, %v) to (%v, %v)", x, y, gotX, gotY)
			}
		})
	}
}

func TestScrollbarDragAndTrackClick(t *testing.T) {
	clicked := -1
	var sb *ScrollBox
	d := driver(func(c *Context) {
		sb = Scroll(c, func() {
			for i := 0; i < 50; i++ {
				Key(c, i, func() {
					if Button(c, fmt.Sprintf("行 %d", i)).Block().Clicked() {
						clicked = i
					}
				})
			}
		}, layout.H(300), layout.W(400))
	})
	d.Frame()
	d.Frame()
	r := d.r.c.rects[sb.ID()]
	x := r.Right() - 3
	maxOff := sb.s.maxY()
	d.Drag(geom.Pt(x, r.Y+10), geom.Pt(x, r.Bottom()+40))
	if _, y := sb.Offset(); y != maxOff {
		t.Fatalf("drag to end: %v want %v", y, maxOff)
	}
	if clicked != -1 {
		t.Fatalf("scrollbar press clicked row %d", clicked)
	}
	// Track click above the thumb jumps it to the pointer.
	d.Click(geom.Pt(x, r.Y+r.H/3))
	if _, off := sb.Offset(); off <= 0 || off >= maxOff {
		t.Fatalf("track click offset %v", off)
	}
	if clicked != -1 {
		t.Fatal("track click reached a row")
	}
	// Rows still take clicks away from the strip.
	d.Click(geom.Pt(r.X+50, r.Y+20))
	if clicked < 0 {
		t.Fatal("row click lost")
	}
	if _, ok := d.FindText("行 0"); !ok && clicked < 0 {
		t.Fatal("FindText")
	}
}

func TestDriverFindTextRichText(t *testing.T) {
	d := driver(func(c *Context) { Column(c, func() { Text(c, "纯文本") }, layout.Pad(10)) })
	d.Frame()
	r, ok := d.FindText("纯文本")
	if !ok || r.X != 10 || r.W <= 0 {
		t.Fatalf("FindText %v %v", r, ok)
	}
	if _, ok := d.Find("纯文本"); ok {
		t.Fatal("Find should only see interactive widgets")
	}
}
