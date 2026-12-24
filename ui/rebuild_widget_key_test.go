package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func TestRebuildFluentWidgetKeyAllocations(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	t.Setenv("TANGO_PAINT_SHADOW", "0")
	const count = 120
	r := NewRunner(func(c *Context) {
		for range count {
			Text(c, "row").Size(14).NoWrap()
		}
	}, RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	r.Attach(&damageWin{size: geom.Size{W: 240, H: 120}, scale: 1})
	t.Cleanup(r.Close)
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(12, func() {
		r.Invalidate()
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
	})
	if allocs > count*5+40 {
		t.Fatalf("rebuilding %d labels allocated %.0f objects, want at most %d", count, allocs, count*5+40)
	}
}
