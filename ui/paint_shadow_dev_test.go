//go:build tango_dev

package ui

import (
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

func TestPaintShadowReportsMismatch(t *testing.T) {
	t.Setenv("TANGO_PAINT_SHADOW", "1")
	previous := purityReport
	var reports []string
	purityReport = func(report string) { reports = append(reports, report) }
	t.Cleanup(func() { purityReport = previous })
	d := NewDriver(func(c *Context) { Text(c, "shadow text") }, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	for i, command := range r.List().Ops {
		if text, ok := command.(paint.Text); ok {
			text.Origin.X += 4
			r.List().Ops[i] = text
			break
		}
	}
	d.Frame()
	for _, report := range reports {
		if strings.Contains(report, "paint shadow") && strings.Contains(report, "root/0") &&
			strings.Contains(report, "kind=\"text\"") && strings.Contains(report, "id=") {
			return
		}
	}
	t.Fatalf("expected a paint shadow mismatch for root/0 text, got %v", reports)
}

func TestPaintShadowUsesScrollInputBeforeOver(t *testing.T) {
	checkNoPaintShadowMismatch(t)
	shift := NewSignal(false)
	g := newDamageRig(t, func(c *Context) {
		move := shift.Get(c)
		scroll := Scroll(c, func() {
			Text(c, "Initially visible")
			Div(c, layout.H(160))
			Text(c, "Visible after scrolling")
		}, layout.Size(120, 50))
		over := scroll.n.over
		scroll.n.over = func(list *paint.List, r geom.Rect) {
			over(list, r)
			if move {
				scroll.s.off.Y = 150
			}
		}
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}})
	t.Cleanup(g.r.Close)
	g.frame(t)
	shift.Set(true)
	g.frame(t)
}

func TestPaintShadowCoversSliderTooltip(t *testing.T) {
	checkNoPaintShadowMismatch(t)
	TestP2BSliderRangeDragKeys(t)
}

func TestEmptyNoWrapLabelClearsPreviouslyPaintedGlyphs(t *testing.T) {
	checkNoPaintShadowMismatch(t)
	value := NewSignal("Previous")
	d := NewDriver(func(c *Context) {
		DropZone(c, func(bool) {
			Text(c, value.Get(c)).NoWrap().Layout(layout.Size(100, 24))
		})
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)

	glyphs := func() int {
		d.Frame()
		count := 0
		for _, op := range r.List().Ops {
			if draw, ok := op.(paint.Text); ok {
				count += len(draw.Glyphs)
			}
		}
		return count
	}
	if got := glyphs(); got == 0 {
		t.Fatal("first frame had no glyphs")
	}
	value.Set("")
	if got := glyphs(); got != 0 {
		t.Errorf("empty label emitted %d glyphs", got)
	}
	value.Set("New")
	if got := glyphs(); got != 3 {
		t.Errorf("changed label emitted %d glyphs, want 3", got)
	}
}

func checkNoPaintShadowMismatch(t *testing.T) {
	t.Helper()
	t.Setenv("TANGO_PAINT_SHADOW", "1")
	previous := purityReport
	purityReport = func(report string) {
		if strings.Contains(report, "paint shadow") {
			t.Error(report)
		}
	}
	t.Cleanup(func() { purityReport = previous })
}
