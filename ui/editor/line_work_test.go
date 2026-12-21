package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/editor/theme"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/paint"
)

func TestEditLineWork(t *testing.T) {
	goText(t)
	type work struct{ reflow, redraw, page int }
	measure := func(n int) work {
		st := NewState(strings.TrimSuffix(manyLines(n), "\n"), "line-work.txt", theme.Base("vs"))
		defer st.Close()
		st.Options.WordWrap = WrapOn
		var page int
		var view *ViewW
		d := ui.NewDriver(func(c *ui.Context) {
			page++
			ui.Scope(c, "editor", func() { view = View(c, st) })
		}, ui.DriverOptions{Width: 600, Height: 300})
		defer d.Runner().Close()
		d.Settle()
		line := n / 2
		st.RevealLine(line, RevealCenter)
		d.Frame()
		d.Click(view.vs.text.Center())
		offset := st.Snapshot().LineStart(line)
		st.SetSelections([]Selection{{Anchor: offset, Head: offset}})
		d.Frame()
		d.Frame()

		pageBefore, reflowBefore := page, st.lines().computed
		d.Inject(input.TextInput{Text: "x"})
		d.Frame()
		want := fmt.Sprintf("xline %d of the document", line+1)
		if got := st.Snapshot().Line(line); got != want {
			t.Fatalf("%d lines: edited line = %q, want %q", n, got, want)
		}
		v := st.Viewport
		first, last := st.VisibleLines()
		lh := v.LineHeight
		// Count the row interiors intersecting a damage band. The pad
		// covers overhang at the edge of a neighboring row.
		redrawn := make(map[int]bool)
		for _, op := range d.Runner().List().Ops {
			switch damage := op.(type) {
			case paint.Damage:
				if damage.Rect.Intersect(view.vs.text).Empty() {
					continue
				}
				for k := first; k <= last; k++ {
					y := view.vs.text.Y - v.OffsetY + (float32(k-v.TopLine)+0.5)*lh
					if damage.Rect.Y <= y && y < damage.Rect.Bottom() {
						redrawn[k] = true
					}
				}
			case paint.ScrollRegion:
				t.Fatalf("edit scrolled the viewport: %+v", damage)
			}
		}
		return work{reflow: int(st.lines().computed - reflowBefore), redraw: len(redrawn), page: page - pageBefore}
	}
	small, large := measure(1000), measure(10000)
	t.Logf("1,000 lines: %+v. 10,000 lines: %+v", small, large)
	if small != large || small.reflow < 1 || small.reflow > 3 || small.redraw < 1 || small.redraw > 3 || small.page != 0 {
		t.Fatal("editing one line should reflow and redraw at most three rows without rebuilding the page")
	}
}
