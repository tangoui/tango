package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func TestDamageMatchesDirtyRecordGaps(t *testing.T) {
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
	changed.Set(81)
	g.frame(t)
	if got := g.r.c.fp.matchedRecords; got < 1 || got > 3 {
		t.Fatalf("matched %d paint records for one changed leaf and its host", got)
	}
	if len(g.r.lastDirty) != 1 {
		t.Fatalf("damage = %v, want one changed rectangle", g.r.lastDirty)
	}
}
