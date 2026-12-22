package ui

import (
	"bytes"
	"fmt"
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/theme"
)

func TestRoundedScrollViewportLayer(t *testing.T) {
	for _, radius := range []float32{4, 8, 12} {
		for _, scale := range []float32{1, 1.25, 1.5, 2} {
			for _, rtl := range []bool{false, true} {
				t.Run(fmt.Sprintf("radius%g/scale%g/rtl%t", radius, scale, rtl), func(t *testing.T) {
					checkRoundedScroll(t, radius, scale, rtl, "")
				})
			}
		}
	}
}

func TestRoundedViewportNestedStillFlat(t *testing.T) {
	for _, parent := range []string{"opacity", "transform", "scroll"} {
		t.Run(parent, func(t *testing.T) { checkRoundedScroll(t, 8, 1.25, false, parent) })
	}
}

func checkRoundedScroll(t *testing.T, radius, scale float32, rtl bool, parent string) {
	makeDriver := func(flat bool) (*Driver, **ScrollBox) {
		var box *ScrollBox
		var th *theme.Theme
		if rtl {
			th = theme.AntDesign(theme.Dark())
		}
		d := NewDriver(func(c *Context) {
			body := func() {
				box = Scroll(c, func() {
					for i := range 20 {
						row := Div(c, layout.Size(96, 16), layout.Shrink(0)).Bg(color.NRGBA{R: uint8(i * 33), B: 180, A: 255})
						row.n.paintKey = i
					}
				}, layout.Size(96, 80), layout.Shrink(0))
				box.Bg(color.NRGBA{R: 20, G: 30, B: 40, A: 255}).Radius(radius)
			}
			wrap := func() {
				switch parent {
				case "opacity":
					Column(c, body).Opacity(.7)
				case "transform":
					Column(c, body).Transform(geom.Translate(1, 0))
				case "scroll":
					Scroll(c, func() { body(); Gap(c, 300) }, layout.Size(96, 88)).Bg(color.NRGBA{A: 255})
				default:
					body()
				}
			}
			if rtl {
				ConfigProvider(c).Direction(RTL).Body(wrap)
			} else {
				wrap()
			}
		}, DriverOptions{Width: 120, Height: 100, Scale: scale, Theme: th})
		t.Cleanup(d.Runner().Close)
		d.r.noScrollLayers = flat
		d.r.scrollPaint.coverage = &scrollCoverageStats{ByPainter: make(map[string]int)}
		return d, &box
	}
	got, box := makeDriver(false)
	want, _ := makeDriver(true)
	var last float32
	layered := 0
	for _, px := range []float32{0, 4 * scale, 8 * scale, 16.5, 4} {
		if px != 0 {
			ev := input.Scroll{Pos: geom.Pt(50, 40), DY: (px - last) / scale}
			got.r.HandleEvent(ev)
			want.r.HandleEvent(ev)
			last = px
		}
		a, b := got.Frame(), want.Frame()
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Fatalf("scroll %gpx differs from flat", px)
		}
		if px == 0 {
			continue
		}
		if parent == "scroll" && (len(got.r.layers()) != 1 || got.r.scrollPaint.published == nil) {
			t.Fatal("outer layer missing")
		}
		if parent == "" && px == 16.5 {
			y := (*box).n.kids[1].scr.Y - 16
			if d := y*scale + px; d > .0001 || d < -.0001 {
				t.Fatalf("half pixel snapped to %g", y*scale)
			}
		}
		stats := got.r.scrollCoverage()
		layered += stats.Layered
		if parent == "" && (len(got.r.layers()) != 1 || got.r.scrollPaint.published == nil) {
			t.Fatalf("scroll %gpx layers=%v coverage=%+v", px, got.r.layers(), stats)
		}
		for _, l := range got.r.layers() {
			if parent != "" && l.ID == (*box).n.id {
				t.Fatal("nested rounded layer")
			}
		}
	}
	if parent == "" && layered == 0 {
		t.Fatal("no translated painters on scroll")
	}
}
