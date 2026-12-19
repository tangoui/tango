package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func TestRetainedArtifactsKeepCleanRanges(t *testing.T) {
	changed, steady := NewSignal(uint8(80)), NewSignal(uint8(90))
	var calls int
	g := newDamageRig(t, func(c *Context) {
		for i := range 100 {
			tint := steady
			if i == 49 {
				tint = changed
			}
			buildRetainedTestLeaf(c, retainedTestLeaf{tint: tint, calls: &calls})
		}
	}, &damageWin{size: geom.Size{W: 200, H: 1700}, scale: 1}, RunnerOptions{Renderer: nopRenderer{}})
	t.Cleanup(g.r.Close)
	g.frame(t)
	c := g.r.c
	firstHit, firstFocus := &c.hits[0], &c.focusList[0]
	changed.Set(81)
	g.frame(t)
	if got := len(c.hits); got != 100 {
		t.Fatalf("got %d hits, want 100", got)
	}
	if &c.hits[0] != firstHit || &c.focusList[0] != firstFocus {
		t.Fatal("stable hit and focus ranges were rebuilt in a second buffer")
	}
}
