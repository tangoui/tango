package paint

import (
	"math"

	"github.com/tangoui/tango/ui/geom"
)

// Visible reports whether the outline has positive finite width and visible ink.
func (s TextStroke) Visible() bool {
	return s.Color.A != 0 && s.Width > 0 && !math.IsInf(float64(s.Width), 0)
}

// StrokePath returns the filled stroke geometry in logical coordinates,
// or nil when the text has no visible stroke. Renderers draw it before the fill.
func (o Text) StrokePath() *Path {
	if !o.Stroke.Visible() {
		return nil
	}
	out := NewPath()
	for _, g := range o.Glyphs {
		if g.Src == nil {
			continue
		}
		p := g.Src.GlyphPath(g.ID, g.Size)
		if p == nil || len(p.Segs) == 0 {
			continue
		}
		if g.Skew != 0 {
			p = p.Skewed(g.Skew)
		}
		outline := StrokeToFill(p, StrokeStyle{Width: 2 * o.Stroke.Width})
		outline = outline.Transform(geom.Translate(o.Origin.X+g.X, o.Origin.Y+g.Y))
		// StrokeToFill gives the polygons a common winding, so one fill
		// joins overlapping outlines without blending their ink twice.
		out.Segs = append(out.Segs, outline.Segs...)
	}
	if len(out.Segs) == 0 {
		return nil
	}
	return out
}

func (r *CPU) drawTextStroke(o Text) {
	if p := o.StrokePath(); p != nil {
		if !r.ident {
			p = p.Transform(r.m)
		}
		r.fill(p, o.Stroke.Color)
	}
}
