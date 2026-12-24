package text

import (
	"slices"

	"github.com/tangoui/tango/ui/internal/textshape"
)

func init() {
	textshape.Label = func(s string, st Style, opt Options) *Layout {
		return shapeInto(nil, s, st, opt, true)
	}
}

// finishDirectNumeric fills hit-testing slices for callers of Shape and
// ShapeInto. Labels only read the line metrics and borrow the glyphs.
func finishDirectNumeric(layout *Layout, old Layout, s string, width, baseline float32, paintOnly bool) {
	line := Line{End: len(s), Width: width, Baseline: baseline}
	if !paintOnly {
		n := len(s)
		layout.Runes = slices.Grow(old.Runes[:0], n)[:n]
		layout.GlyphCluster = slices.Grow(old.GlyphCluster[:0], n)[:n]
		layout.GlyphRun = slices.Grow(old.GlyphRun[:0], n)[:n]
		clear(layout.GlyphRun)
		if len(old.Lines) > 0 {
			line.carets = old.Lines[0].carets[:0]
		}
		line.carets = slices.Grow(line.carets, n+1)[:n+1]
		for i, g := range layout.Glyphs {
			layout.Runes[i] = rune(s[i])
			layout.GlyphCluster[i] = int32(i)
			line.carets[i] = g.X
		}
		line.carets[n] = width
	}
	layout.Lines = append(old.Lines[:0], line)
	layout.Width = width
}
