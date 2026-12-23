package quartz

import (
	"image"
	"math"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

// Only the container clips against the visible viewport. Child geometry is
// planned in absolute coordinates (preserving raster rounding and dither),
// then expressed in the parent's local device coordinates.
func (s *scene) planLayers(l *paint.List, size geom.Size, lazy bool) error {
	window := s.bounds
	if err := s.planLayerOps(s.ops, window, window, image.Point{}, "", lazy, geom.Identity()); err != nil {
		return err
	}
	s.bounds = window
	if s.full {
		return s.fullFrame(l, size)
	}
	return s.finishPlan(l, size, lazy)
}

func scrollPlanEnd(ops []paint.Op, start int) int {
	depth := 1
	for i := start + 1; i < len(ops); i++ {
		switch ops[i].(type) {
		case paint.PushLayer:
			depth++
		case paint.PopLayer:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(ops)
}

var scrollPlanUnbounded = image.Rect(-1<<25, -1<<25, 1<<25, 1<<25)

func (s *scene) planLayerOps(ops []paint.Op, clip, visible image.Rectangle, parentOffset image.Point, parent string, lazy bool, m geom.Affine) error {
	type scope struct {
		clip image.Rectangle
		m    geom.Affine
	}
	var storage [16]scope
	scopes := storage[:0]
	for i := 0; i < len(ops); i++ {
		op := ops[i]
		switch o := op.(type) {
		case paint.PushClip:
			scopes = append(scopes, scope{clip, m})
			rect := o.Rect
			if !m.IsIdentity() {
				rect = m.Bounds(rect)
			}
			clip = clip.Intersect(clipBounds(rect, s.scale))
		case paint.PushTransform:
			scopes = append(scopes, scope{clip, m})
			m = m.Mul(o.M)
			if !pureTranslation(m) {
				s.full = true
				return nil
			}
		case paint.Pop:
			if len(scopes) != 0 {
				last := scopes[len(scopes)-1]
				clip, m = last.clip, last.m
				scopes = scopes[:len(scopes)-1]
			}
		case paint.Damage, paint.ScrollRegion, paint.PopLayer:
		case paint.PushLayer:
			end := scrollPlanEnd(ops, i)
			viewport, origin := o.Viewport, o.Offset
			if !m.IsIdentity() {
				viewport = m.Bounds(viewport)
				origin = m.Apply(origin)
			}
			view := clipBounds(viewport, s.scale).Intersect(clip).Intersect(visible)
			if !view.Empty() {
				x, y := float64(origin.X*s.scale), float64(origin.Y*s.scale)
				offset := image.Pt(int(math.Round(x)), int(math.Round(y)))
				// Offset alignment is part of the layer contract. If an
				// external producer supplied a fractional offset, preserve
				// the expanded CPU rendering semantics.
				aligned := x == math.Round(x) && y == math.Round(y)
				if !aligned && m.IsIdentity() {
					s.full = true
					return nil
				}
				body := paint.List{}
				body.PushLayer(paint.PushLayer{Kind: paint.LayerTranslate, Opacity: 1, Offset: o.Offset})
				body.Ops = append(body.Ops, ops[i+1:end]...)
				body.PopLayer()
				var translated paint.List
				paint.FlattenLayersExcept(&translated, &body, nil, func(kind paint.LayerKind) bool { return kind == paint.LayerScroll })
				if !aligned {
					// A fractional enclosing translation cannot use an integer
					// container origin. Plan its expanded leaves in the parent.
					if err := s.planLayerOps(translated.Ops[1:len(translated.Ops)-1], view, view, parentOffset, parent, false, m); err != nil {
						return err
					}
					if s.full {
						return nil
					}
					i = end
					continue
				}
				key := scrollContainerKey(parent, o.ID)
				s.items = append(s.items, item{kind: itemContainer, key: key, parent: parent, frame: view.Sub(parentOffset), boundsOrigin: view.Min.Sub(offset)})
				// Discard the synthetic opener's clip and matching Pop.
				oldBounds := s.bounds
				s.bounds = scrollPlanUnbounded
				err := s.planLayerOps(translated.Ops[1:len(translated.Ops)-1], scrollPlanUnbounded, view, offset, key, false, m)
				s.bounds = oldBounds
				if err != nil {
					return err
				}
				if s.full {
					return nil
				}
			}
			i = end
		default:
			if clip.Intersect(visible).Empty() {
				continue
			}
			at := len(s.items)
			if err := s.planTransformedLeaf(op, clip, lazy, m); err != nil {
				return err
			}
			if len(s.items) == at {
				continue
			}
			it := &s.items[at]
			if lazy && it.kind == itemText && it.frame.Empty() {
				continue
			}
			// Preserve full item geometry for normal rows. Oversized patches
			// and text backing stores are limited to the visible viewport.
			if parent != "" && it.kind != itemSolid &&
				(it.frame.Dx() > visible.Dx() || it.frame.Dy() > visible.Dy()) {
				*it = item{}
				s.items = s.items[:at]
				if err := s.planTransformedLeaf(op, clip.Intersect(visible), false, m); err != nil {
					return err
				}
				if len(s.items) == at {
					continue
				}
				it = &s.items[at]
			}
			if !it.frame.Overlaps(visible) {
				*it = item{}
				s.items = s.items[:at]
				continue
			}
			if parent != "" {
				it.parent = parent
				it.rasterFrame = it.frame
				it.frame = it.frame.Sub(parentOffset)
				if it.kind == itemPatch {
					it.rasterKey = it.key
				}
				it.key = scrollChildKey(parent, it.key, it.frame.Min)
			}
		}
	}
	return nil
}
