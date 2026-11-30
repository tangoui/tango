package terminal

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/terminal/vt"
	"github.com/tangoui/tango/ui/theme"
)

func TestPaintOSCColors(t *testing.T) {
	g := newViewRig(t, 240, 120, nil)
	g.term.feed([]byte("\x1b]11;#ff0000\x07\x1b]4;200;#80ff80\x07"))
	img := g.d.Frame()
	if got := img.RGBAAt(200, 80); got.R != 255 || got.G != 0 || got.B != 0 {
		t.Fatalf("OSC 11 background = %v", got)
	}
	snap := g.term.Snapshot()
	f := frame{sch: &SchemeDark, overrides: snap.Colors}
	if got := f.resolve(vt.IndexedColor(200), true); got != theme.Hex("#80ff80") {
		t.Fatalf("OSC 4 extended palette color = %v", got)
	}
}

func TestPaintUnderlineStyles(t *testing.T) {
	for _, tc := range []struct {
		style vt.UnderlineStyle
		want  int
	}{
		{vt.UnderlineSingle, 1}, {vt.UnderlineDouble, 2}, {vt.UnderlineCurly, 8},
		{vt.UnderlineDotted, 8}, {vt.UnderlineDashed, 4},
	} {
		var p paint.List
		drawUnderline(&p, geom.Rect{W: 16, H: 18}, tc.style, theme.Hex("#00ff00"), 1)
		if len(p.Ops) != tc.want {
			t.Fatalf("style %d drew %d operations, want %d", tc.style, len(p.Ops), tc.want)
		}
	}
}
