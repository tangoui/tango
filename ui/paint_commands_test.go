package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

func TestRetainedCommandsStayInRendererBuffer(t *testing.T) {
	changed := NewSignal(uint8(80))
	steady := NewSignal(uint8(100))
	var calls int
	g := newDamageRig(t, func(c *Context) {
		for i := range 100 {
			tint := steady
			if i == 50 {
				tint = changed
			}
			buildRetainedTestLeaf(c, retainedTestLeaf{tint: tint, calls: &calls})
		}
	}, &damageWin{size: geom.Size{W: 240, H: 1800}, scale: 1}, RunnerOptions{Renderer: nopRenderer{}})
	t.Cleanup(g.r.Close)
	g.frame(t)
	changed.Set(99)
	g.frame(t)
	if got := len(g.r.paintBuffer.work); got > 4 {
		t.Fatalf("recorded %d commands while changing one fill, expected only the changed commands and hints", got)
	}
	if got := len(drawingCommands(g.r.List().Ops)); got != 100 {
		t.Fatalf("renderer received %d draws, expected 100", got)
	}
}

func TestCustomPaintReadsRetainedPrefix(t *testing.T) {
	tint := NewSignal(uint8(73))
	var calls int
	precedingFill := false
	g := newDamageRig(t, func(c *Context) {
		buildRetainedTestLeaf(c, retainedTestLeaf{tint: tint, calls: &calls})
		Div(c, layout.Size(20, 16)).Paint(func(list *paint.List, _ geom.Rect) {
			precedingFill = false
			for _, op := range list.Ops {
				if fill, ok := op.(paint.FillRect); ok && fill.Color.R == 73 {
					precedingFill = true
				}
			}
		})
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}})
	t.Cleanup(g.r.Close)
	g.frame(t)
	calls = 0
	g.frame(t)
	if !precedingFill || calls != 0 {
		t.Fatalf("custom painter saw retained fill=%t, retained painter ran %d times", precedingFill, calls)
	}
}
