package quartz

import (
	"image"
	"math"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

func pureTranslation(m geom.Affine) bool {
	return m.A == 1 && m.D == 1 && m.B == 0 && m.C == 0 && finite(m.E) && finite(m.F)
}

// translatedBoundsOp maps the geometry used for planning. Raster patches
// replay the original leaf under m, retaining CPU sampling and rounding for
// transformed gradients, checkers, paths, glyphs and images.
func translatedBoundsOp(op paint.Op, m geom.Affine) paint.Op {
	switch o := op.(type) {
	case paint.FillRect:
		o.Rect = m.Bounds(o.Rect)
		return o
	case paint.StrokeRect:
		o.Rect = m.Bounds(o.Rect)
		return o
	case paint.ShadowRect:
		o.Rect = m.Bounds(o.Rect)
		return o
	case paint.FillPath:
		if o.Path != nil {
			o.Path = o.Path.Transform(m)
		}
		return o
	case paint.LinearGradient:
		o.Rect = m.Bounds(o.Rect)
		return o
	case paint.Gradient:
		o.Rect = m.Bounds(o.Rect)
		if o.Path != nil {
			o.Path = o.Path.Transform(m)
		}
		return o
	case paint.Checker:
		o.Rect = m.Bounds(o.Rect)
		return o
	case paint.Image:
		o.Rect = m.Bounds(o.Rect)
		return o
	case paint.ExternalTexture:
		o.Rect = m.Bounds(o.Rect)
		return o
	default:
		return op
	}
}

func (s *scene) planTransformedLeaf(op paint.Op, clip image.Rectangle, lazy bool, m geom.Affine) error {
	if m.IsIdentity() {
		return s.planLeaf(op, clip, lazy)
	}
	var frame image.Rectangle
	if text, ok := op.(paint.Text); ok {
		frame = s.translatedTextBounds(text, m)
	} else {
		mapped := translatedBoundsOp(op, m)
		if fill, ok := mapped.(paint.FillRect); ok && fill.Radii.IsZero() && integralRect(fill.Rect, s.scale) {
			return s.planLeaf(fill, clip, false)
		}
		var visible bool
		frame, visible = s.opBounds(mapped)
		if !visible {
			return nil
		}
		// CPU uses path coverage for transformed rectangle gradients and
		// checkers. Keep the rasterizer's one-pixel border so clipping the
		// patch does not shift its fixed-point coverage grid.
		switch mapped.(type) {
		case paint.LinearGradient, paint.Checker:
			frame = frame.Inset(-1)
		case paint.Gradient:
			if mapped.(paint.Gradient).Path == nil {
				frame = frame.Inset(-1)
			}
		}
	}
	frame = frame.Intersect(clip).Intersect(s.bounds)
	if frame.Empty() {
		return nil
	}
	key, refs, err := s.patchKey(op, frame, clip)
	if err != nil {
		return err
	}
	// Preserve the original inputs as well as the translation. In particular,
	// inverse-transform gradient sampling and glyph placement can differ from
	// drawing an already shifted leaf with nominally equal bounds.
	k := keyData{}
	k.tag(248)
	k.i(len(key))
	k = append(k, key...)
	k.f(m.E)
	k.f(m.F)
	if text, ok := op.(paint.Text); ok {
		k.f(text.Origin.X)
		k.f(text.Origin.Y)
		for _, g := range text.Glyphs {
			k.f(g.X)
			k.f(g.Y)
		}
	}
	s.items = append(s.items, item{kind: itemPatch, key: string(k), frame: frame, op: op, transform: m, clip: clip, refs: refs})
	return nil
}

func (s *scene) translatedTextBounds(op paint.Text, m geom.Affine) image.Rectangle {
	var b image.Rectangle
	if path := op.StrokePath(); path != nil {
		b = rectBounds(path.Transform(m).Bounds(), s.scale).Inset(-1)
	}
	if len(op.Shadows) != 0 {
		b = b.Union(op.ShadowBounds(m, s.scale))
	}
	for _, g := range op.Glyphs {
		if g.Src == nil {
			continue
		}
		// Mirror paint.CPU.placedGlyph's uniform-transform placement,
		// including the order of the floating-point arithmetic.
		px := float64((op.Origin.X+g.X)*s.scale + s.scale*m.E)
		py := math.Round(float64((op.Origin.Y+g.Y)*s.scale + s.scale*m.F))
		fx := math.Floor(px)
		sub := uint8(math.Floor((px - fx) * 4))
		mask, off := s.cpu.GlyphMask(g, g.Size*s.scale, sub)
		if mask != nil {
			b = b.Union(mask.Rect.Add(image.Pt(int(fx), int(py)).Add(off)))
		}
	}
	return b
}
