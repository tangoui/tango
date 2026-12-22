//go:build tango_dev

package ui

import (
	"image/color"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

func TestTranslationInvariantDevGuard(t *testing.T) {
	var reported []string
	prior := translationInvariantReport
	translationInvariantReport = func(message string) { reported = append(reported, message) }
	t.Cleanup(func() { translationInvariantReport = prior })

	r := NewRunner(func(c *Context) {
		Scroll(c, func() {
			for range 2 {
				Text(c, "Label").NoWrap().Layout(layout.H(20), layout.Shrink(0))
			}
			box := Div(c, layout.H(24), layout.Shrink(0))
			box.Paint(func(list *paint.List, rect geom.Rect) {
				list.Fill(rect, geom.Radii{}, color.NRGBA{R: uint8(box.Rect().X), A: 255})
			})
			box.n.translationInvariantPaint = true
			Div(c, layout.H(40), layout.Shrink(0)).Bg(color.NRGBA{R: 40, A: 255})
			Div(c, layout.H(220), layout.Shrink(0))
		}, layout.Size(100, 100))
	}, RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(r.Close)
	r.Attach(&damageWin{size: geom.Size{W: 120, H: 120}, scale: 1})
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		r.HandleEvent(input.Scroll{Pos: geom.Pt(50, 50), DY: 8})
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	if len(reported) != 1 || !strings.Contains(reported[0], "read absolute geometry through RectOf") {
		t.Fatalf("translation reports = %q, want one for the absolute-coordinate painter", reported)
	}
}
