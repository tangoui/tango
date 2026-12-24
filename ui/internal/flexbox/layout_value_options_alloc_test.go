package flexbox

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
)

func TestApplyDynamicOptionsWithoutAllocating(t *testing.T) {
	var style Style
	value := float32(0)
	got := testing.AllocsPerRun(100, func() {
		value++
		style = Style{}
		Apply(&style, layout.W(value), layout.H(value+1), layout.Gap(value+2), layout.PadSE(value, 4, 5))
	})
	if got != 0 {
		t.Fatalf("dynamic layout options allocated %.0f objects, want zero", got)
	}
	if style.Width != value || style.Height != value+1 || style.Gap != value+2 ||
		style.LineGap != value+2 || style.Padding != (geom.Insets{Left: 4, Right: 5, Top: value, Bottom: value}) {
		t.Fatalf("options produced %+v", style)
	}
}
