package terminal

import (
	"math"
	"testing"

	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/terminal/vt"
)

func TestViewBoxDrawingSeams(t *testing.T) {
	for _, size := range []float32{13, 20} {
		g := newViewRig(t, 360, 160, nil, func(w *ViewW) { w.FontSize(size) })
		g.output("\x1b[?25l──█", func(v *vt.Terminal) bool { x, _, _ := v.Cursor(); return x == 3 })
		r, m := g.vw.Box().Rect(), g.vw.vs.m
		var count int
		for _, op := range g.d.Runner().List().Ops {
			if fill, ok := op.(paint.FillRect); ok && math.Abs(float64(fill.Rect.W-m.cellW)) < 0.01 {
				if fill.Rect.X >= r.X && fill.Rect.X < r.X+3*m.cellW && fill.Rect.Y < r.Y+m.lineH {
					count++
				}
			}
		}
		if count != 3 {
			t.Fatalf("font size %g: got %d full-cell fills, want three abutting fills", size, count)
		}
	}
}

func TestViewDoubleHeightClips(t *testing.T) {
	g := newViewRig(t, 360, 160, nil)
	g.output("\x1b#3upper\r\n\x1b#4lower", func(v *vt.Terminal) bool { x, y, _ := v.Cursor(); return x == 5 && y == 1 })
	var doubled int
	for _, op := range g.d.Runner().List().Ops {
		if tx, ok := op.(paint.PushTransform); ok && tx.M.A == 2 && tx.M.D == 2 {
			doubled++
		}
	}
	if doubled != 2 {
		t.Fatalf("found %d doubled rows, want 2 independently clipped halves", doubled)
	}
}
