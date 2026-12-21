package terminal

import (
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/terminal/vt"
)

func TestOutputRowWork(t *testing.T) {
	type work struct{ redraw, page int }
	measure := func(history int) work {
		var page int
		g := newViewRig(t, 400, 200, func(c *ui.Context, view func()) {
			page++
			ui.Scope(c, "terminal", view)
		})
		defer g.d.Runner().Close()
		term := g.term.Lock()
		_, rows := term.Screen().Size()
		g.term.Unlock()
		initial := "\x1b[?25l" + strings.Repeat("old\r\n", history+rows-1) + "old"
		g.output(initial, func(v *vt.Terminal) bool {
			return v.Screen().ScrollbackLen() == history && rowText(v, rows-1) == "old"
		})
		g.d.Frame()
		before := page
		g.output("\r\nnew", func(v *vt.Terminal) bool { return rowText(v, rows-1) == "new" })

		view, lh := g.vw.Box().Rect(), g.vw.vs.m.lineH
		redrawn := make(map[int]bool)
		shifts := 0
		for _, op := range g.d.Runner().List().Ops {
			switch damage := op.(type) {
			case paint.Damage:
				// The center excludes the scrollbar and the overhang
				// padding around a damaged row.
				for y := range rows {
					center := geom.Pt(view.Center().X, view.Y+(float32(y)+0.5)*lh)
					if damage.Rect.Contains(center) {
						redrawn[y] = true
					}
				}
			case paint.ScrollRegion:
				if damage.Delta != geom.Pt(0, -lh) {
					t.Fatalf("unexpected scroll shift: %+v", damage)
				}
				shifts++
			}
		}
		if shifts != 1 || !redrawn[rows-1] {
			t.Fatalf("%d history rows: shifts = %d, redrawn rows = %v", history, shifts, redrawn)
		}
		return work{redraw: len(redrawn), page: page - before}
	}
	small, large := measure(1000), measure(10000)
	t.Logf("1,000 history rows: %+v. 10,000 history rows: %+v", small, large)
	if small != large || small.redraw > 2 || small.page != 0 {
		t.Fatal("outputting one line should redraw at most two rows without rebuilding the page")
	}
}
