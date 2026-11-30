package terminal

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/terminal/vt"
)

func TestViewMouseRouting(t *testing.T) {
	g := newViewRig(t, 400, 200, nil)
	g.output("\x1b[?1002;1006h", func(v *vt.Terminal) bool { return v.Modes().MouseTracking == vt.MouseTrackingButton })
	r := g.vw.Box().Rect()
	p := geom.Pt(r.X+1, r.Y+1)
	for _, e := range []input.Pointer{
		{Kind: input.Press, Pos: p, Button: input.ButtonRight},
		{Kind: input.Release, Pos: p, Button: input.ButtonRight},
		{Kind: input.Press, Pos: p, Mods: input.ModShift},
		{Kind: input.Release, Pos: p, Mods: input.ModShift},
	} {
		g.d.Inject(e)
	}
	g.d.Frame()
	g.waitInput("\x1b[<2;1;1M\x1b[<2;1;1m")
}

func TestViewFocusReports(t *testing.T) {
	g := newViewRig(t, 400, 200, nil)
	g.output("\x1b[?1004h", func(v *vt.Terminal) bool { return v.Modes().FocusReporting })
	g.focus()
	g.waitInput("\x1b[I")
	g.d.Inject(input.WindowFocus{Focused: false})
	g.d.Frame()
	g.d.Frame()
	g.waitInput("\x1b[I\x1b[O")
	g.d.Inject(input.WindowFocus{Focused: true})
	g.d.Frame()
	g.waitInput("\x1b[I\x1b[O\x1b[I")
}

func TestViewAlternateScroll(t *testing.T) {
	g := newViewRig(t, 400, 200, nil)
	g.output("\x1b[?1049;1007;1h", func(v *vt.Terminal) bool { return v.Modes().AlternateScreen })
	r, m := g.vw.Box().Rect(), g.vw.vs.m
	g.d.Scroll(geom.Pt(r.X+3, r.Y+3), -2*m.lineH)
	g.waitInput("\x1bOB\x1bOB")
}
