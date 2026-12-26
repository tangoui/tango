//go:build tango_dev

package ui

import (
	"strings"
	"testing"
	"time"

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

func TestPaintShadowReportsLeafMismatch(t *testing.T) {
	t.Setenv("TANGO_PAINT_SHADOW", "1")
	previous := purityReport
	var reports []string
	purityReport = func(report string) { reports = append(reports, report) }
	t.Cleanup(func() { purityReport = previous })

	value := NewSignal("8")
	var label *Label
	g := newDamageRig(t, func(c *Context) {
		label = TextOf(c, func() string { return value.Get(c) }).Layout(layout.Size(80, 24))
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)
	g.frame(t)
	g.frame(t)
	reports = nil

	// Damage and the replacement command will use this corrupted cached
	// origin. A traversal derives the origin independently from layout.
	g.r.c.updatePaintGeometry(label.n, label.n.abs.Offset(12, 0), geom.R(0, 0, 400, 300), 0)
	value.Set("9")
	g.frame(t)
	if g.r.c.paintSubtrees.visited != 0 || g.r.paintBuffer.overwrites != 1 {
		t.Fatal("update did not exercise direct leaf painting")
	}
	for _, report := range reports {
		if strings.Contains(report, `paint shadow root/0 kind="text"`) &&
			strings.Contains(report, "differs: incremental paint.Text, full paint.Text") {
			return
		}
	}
	t.Fatalf("expected leaf command mismatch, got %v", reports)
}

func TestPaintShadowReportsLeafDamageMismatch(t *testing.T) {
	t.Setenv("TANGO_PAINT_SHADOW", "")
	previous := purityReport
	var reports []string
	purityReport = func(report string) { reports = append(reports, report) }
	t.Cleanup(func() { purityReport = previous })

	value := NewSignal("8888")
	var label *Label
	g := newDamageRig(t, func(c *Context) {
		label = TextOf(c, func() string { return value.Get(c) }).Layout(layout.Size(100, 24))
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)
	g.frame(t)
	g.frame(t)
	reports = nil

	// The stale clip shrinks the direct frame's damage without changing
	// its commands. The shadow traversal resolves the actual clip again.
	c := g.r.c
	index, ok := c.currentPaintIndex(label.n, true)
	if !ok {
		t.Fatal("missing retained leaf record")
	}
	slot, _ := c.fp.ranges.store.at(index)
	c.fp.ranges.store.slot(slot).record.clip.W = 1
	value.Set("7")
	g.frame(t)
	if c.paintSubtrees.visited != 0 || g.r.paintBuffer.overwrites != 1 {
		t.Fatal("update did not exercise direct leaf painting")
	}
	for _, report := range reports {
		if strings.Contains(report, "misses fingerprint bounds") {
			return
		}
	}
	t.Fatalf("expected leaf damage mismatch, got %v", reports)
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

type pausingRenderer struct{ pause bool }

func (r *pausingRenderer) Render(*paint.List, geom.Size, float32) error {
	if r.pause {
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

// The check restores the whole context when it is done, so Close must not
// read the context while a frame runs. Only the race detector sees it, and
// only if nothing orders the two: hence the sleeps.
func TestCloseDuringPaintShadow(t *testing.T) {
	t.Setenv("TANGO_PAINT_SHADOW", "1")
	value := NewSignal("8")
	renderer := &pausingRenderer{}
	g := newDamageRig(t, func(c *Context) { Text(c, value.Get(c)) }, newWin(), RunnerOptions{Renderer: renderer, NoAnimations: true})
	g.frame(t)
	g.frame(t)
	value.Set("9")
	renderer.pause = true
	done := make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(50 * time.Millisecond)
		g.r.Close()
	}()
	g.frame(t)
	<-done
}
