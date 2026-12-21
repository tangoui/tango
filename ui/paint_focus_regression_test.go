package ui

import (
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/paint"
)

func TestRetainedFocusUsesParentPainterTabStop(t *testing.T) {
	skip := NewSignal(false)
	var child ID
	g := newDamageRig(t, func(c *Context) {
		group := c.add("focus-group", "")
		c.inlineBody(group, func() {
			n := c.add("focus-item", "")
			child = n.id
			n.ln.Width, n.ln.Height = 40, 20
			c.interact(n, true, input.CursorPointer)
			group.paint = func(*paint.List, geom.Rect) {
				n.noTab = skip.Get(c)
			}
		})
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)

	for frame, noTab := range []bool{false, true, false} {
		skip.Set(noTab)
		g.frame(t)
		want := focusEntry{id: child, tab: !noTab}
		if got := g.r.c.focusList; !slices.Equal(got, []focusEntry{want}) {
			t.Fatalf("frame %d focus = %v, want [%v]", frame, got, want)
		}
	}
}
