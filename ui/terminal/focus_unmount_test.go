package terminal

import (
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/terminal/vt"
)

func TestViewFocusReportsOnUnmount(t *testing.T) {
	show := ui.NewSignal(true)
	g := newViewRig(t, 400, 200, func(c *ui.Context, view func()) {
		if show.Get(c) {
			view()
		}
	})
	g.output("\x1b[?1004h", func(v *vt.Terminal) bool { return v.Modes().FocusReporting })
	g.focus()
	g.waitInput("\x1b[I")
	show.Set(false)
	g.d.Frame()
	g.d.Frame()
	g.waitInput("\x1b[I\x1b[O")
}

func TestSharedTerminalFocusTransfer(t *testing.T) {
	showFirst := true
	var second *ViewW
	var term *Terminal
	g := newViewRig(t, 400, 200, func(c *ui.Context, view func()) {
		if showFirst {
			ui.Key(c, "first", func() {
				view()
			})
		}
		if term != nil {
			ui.Key(c, "second", func() {
				second = View(c, term).Layout(layout.Grow(1))
			})
		}
	})
	term = g.term
	g.d.Frame()
	g.output("\x1b[?1004h", func(v *vt.Terminal) bool { return v.Modes().FocusReporting })
	click := func(w *ViewW) {
		r := w.Box().Rect()
		g.d.Click(geom.Pt(r.X+r.W/2, r.Y+r.H/2))
	}
	click(g.vw)
	g.waitInput("\x1b[I")
	click(second)
	showFirst = false
	g.d.Frame()
	g.term.Send([]byte("switch"))
	g.waitInput("\x1b[Iswitch")
	g.d.Inject(input.WindowFocus{Focused: false})
	g.d.Frame()
	g.d.Inject(input.WindowFocus{Focused: true})
	g.d.Frame()
	g.waitInput("\x1b[Iswitch\x1b[O\x1b[I")
}
