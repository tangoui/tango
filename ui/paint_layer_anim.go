package ui

import (
	"image/color"
	"math"
	"slices"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/paintstate"
	"github.com/tangoui/tango/ui/paint"
)

type animationLayerState struct {
	body         []paint.Op
	shift        geom.Point
	alpha        float32
	moving, idle int
	active       bool
	kind         paint.LayerKind
	frame        uint64
}

func (c *Context) priorAnimationPaint(n *node, rect, clip geom.Rect, old paintGeometry, dirty bool) (fpNode, bool) {
	r := c.runner
	if r == nil || c.inFullLayoutFrame || dirty || !old.valid || n.scroll != nil ||
		n.paintClipped != nil || !n.translationInvariantPaint && (n.labelPainter() != nil || !appendOnlyPainter(n.paint, boxPaintCode)) ||
		!appendOnlyPainter(n.over, scrollPaintCode) || c.paintVisualChanged(n) ||
		old.rect != rect || old.clip.Intersect(rect) != rect || clip.Intersect(rect) != rect {
		return fpNode{}, false
	}
	for ancestor := n.parent; ancestor != nil; ancestor = ancestor.parent {
		anim, ok := r.animLayers[ancestor.id]
		if !ok || !anim.active {
			continue
		}
		index := n.retainedPaint()
		_, rec, ok := c.previousPaintRecord(n, index)
		if !ok {
			break
		}
		if !rec.culled && !rec.self && !rec.paintEffects {
			return rec, true
		}
		break
	}
	return fpNode{}, false
}

func (r *Runner) recordAnimationLayers() {
	c := r.c
	if c.fullPaint {
		clear(r.animLayers)
		clear(r.animationNodes)
		r.animationNodes = r.animationNodes[:0]
		return
	}
	if c.inFullLayoutFrame {
		clear(r.animLayers)
	}
	if len(r.animationNodes) == 0 && len(r.animationNext) == 0 && len(r.animLayers) == 0 {
		return
	}
	// Nodes visited by paint and candidates retained from an earlier frame
	// both have a current record index. Sorting preserves paint order when
	// an ancestor and its descendant are both animation candidates.
	r.animationIndices = r.animationIndices[:0]
	for _, nodes := range [][]*node{r.animationNodes, r.animationNext} {
		for _, n := range nodes {
			if at, ok := c.currentPaintIndex(n, true); ok {
				r.animationIndices = append(r.animationIndices, at)
			}
		}
	}
	slices.Sort(r.animationIndices)
	r.animationIndices = slices.Compact(r.animationIndices)
	clear(r.animationNodes)
	r.animationNodes = r.animationNodes[:0]
	commands := c.paintCommands(r.list.Ops)
	var scratch []paint.Op
	last := 0
	for _, i := range r.animationIndices {
		r.animationRecordsVisited++
		rec := c.fp.currentRecord(i)
		n := rec.n
		before, known := r.animLayers[rec.id]
		if !known && n.xf == nil && n.opacity == 0 {
			continue
		}
		r.animationNodes = append(r.animationNodes, n)
		if int(rec.a0) < last || rec.b1 <= rec.a0 || n.scroll != nil {
			continue
		}
		if rec.parent >= 0 && c.fp.currentRecord(rec.parent).xfOn || rec.xfOn && n.xf == nil {
			continue
		}
		mode := geom.Identity()
		if rec.xfOn {
			mode = rec.xf
			if mode.A != 1 || mode.D != 1 || mode.B != 0 || mode.C != 0 {
				delete(r.animLayers, rec.id)
				continue
			}
		}
		if n.xf != nil && roundAnimationClip(c.fp.currentRecord, rec.parent) {
			delete(r.animLayers, rec.id)
			continue
		}
		shift := geom.Pt(mode.E, mode.F)
		alpha := n.opacity
		if alpha == 0 {
			alpha = 1
		}
		if shift != (geom.Point{}) && alpha != 1 {
			delete(r.animLayers, rec.id)
			continue
		}
		begin, end := int(rec.a0), int(rec.b1)
		bodyBegin, bodyEnd := begin, end
		if alpha != 1 {
			bodyBegin++
			bodyEnd--
		}
		if shift != (geom.Point{}) {
			begin--
			end++
		}
		if begin < 0 || end > c.fp.paintEnd || bodyBegin >= bodyEnd {
			continue
		}
		if slices.ContainsFunc(r.scrollPaint.frame.layers, func(layer scrollLayer) bool {
			return layer.eligible && begin < layer.end && layer.begin < end
		}) {
			continue
		}
		scratch = scratch[:0]
		commands.visit(bodyBegin, bodyEnd, func(ops []paint.Op) {
			scratch = append(scratch, ops...)
		})
		viewport, clearColor, ok := animationLayerBounds(scratch, rec, shift, n.xf != nil, r.renderScale)
		if !ok {
			delete(r.animLayers, rec.id)
			continue
		}
		if !known && n.xf == nil && alpha < 1 && rec.priorIndex >= 0 {
			old := c.fp.previousRecord(rec.priorIndex)
			if old.opacity == 0 && !old.xfOn {
				before.body = c.fp.prevOps[old.a0:old.b1]
				before.alpha = 1
				known = true
			}
		}
		same := len(before.body) == len(scratch)
		if same {
			for i, op := range scratch {
				if !paintstate.EqualOp(before.body[i], op) {
					same = false
					break
				}
			}
		}
		changed := before.alpha != alpha || before.shift != shift
		active, moving, idle := before.active, before.moving, before.idle
		switch {
		case !known || !same:
			active, moving, idle = false, 0, 0
		case changed:
			moving++
			idle = 0
			active = active || moving >= 2
		default:
			moving = 0
			idle++
			active = active && idle < 30
		}
		if r.animLayers == nil {
			r.animLayers = make(map[ID]animationLayerState)
		}
		if !same || before.frame == 0 {
			before.body = slices.Clone(scratch)
		}
		kind := paint.LayerOpacity
		if n.xf != nil || alpha == 1 && before.kind == paint.LayerTranslate {
			kind = paint.LayerTranslate
		}
		before.kind = kind
		before.shift, before.alpha, before.frame = shift, alpha, c.frameSeq
		before.active, before.moving, before.idle = active, moving, idle
		r.animLayers[rec.id] = before
		if !active {
			continue
		}
		last = end
		localBounds := viewport.Offset(-shift.X, -shift.Y)
		layer := scrollLayer{
			scrollLayerInfo: scrollLayerInfo{ID: rec.id, Viewport: viewport, Offset: shift},
			content:         localBounds, clear: clearColor, opacity: alpha, animation: true, kind: kind,
			begin: begin, end: end, bodyBegin: bodyBegin, bodyEnd: bodyEnd, eligible: true,
		}
		if !same {
			layer.Damage = []geom.Rect{localBounds}
		}
		r.scrollPaint.frame.layers = append(r.scrollPaint.frame.layers, layer)
	}
	for id, layer := range r.animLayers {
		if layer.frame != c.frameSeq {
			delete(r.animLayers, id)
		}
	}
	slices.SortStableFunc(r.scrollPaint.frame.layers, func(a, b scrollLayer) int { return a.begin - b.begin })
}

func animationLayerBounds(ops []paint.Op, rec fpNode, shift geom.Point, translated bool, scale float32) (geom.Rect, color.NRGBA, bool) {
	var state fpState
	state.stack = append(state.stack, geom.Identity())
	var bounds geom.Rect
	depth := 0
	for _, op := range ops {
		switch op.(type) {
		case paint.PushClip, paint.PushOpacity, paint.PushTransform:
			depth++
		case paint.Pop:
			if depth == 0 {
				return geom.Rect{}, color.NRGBA{}, false
			}
			depth--
		case paint.FillRect, paint.StrokeRect, paint.ShadowRect, paint.FillPath,
			paint.LinearGradient, paint.Gradient, paint.Checker, paint.Text, paint.Image:
		default:
			return geom.Rect{}, color.NRGBA{}, false
		}
		_, bounds = state.scan(&fpNode{}, []paint.Op{op}, 0, bounds)
	}
	if depth != 0 || state.unbounded || bounds.Empty() {
		return geom.Rect{}, color.NRGBA{}, false
	}
	if !translated {
		view := bounds.Union(rec.rect).Intersect(rec.clip)
		return view, color.NRGBA{}, !view.Empty()
	}
	first, ok := ops[0].(paint.FillRect)
	root := rec.rect.Offset(-shift.X, -shift.Y)
	pixelsX, pixelsY := float64(shift.X*scale), float64(shift.Y*scale)
	if !ok || !first.Radii.IsZero() || first.Color.A != 255 || first.Rect.Intersect(root) != root ||
		bounds.Intersect(root) != bounds || pixelsX != math.Round(pixelsX) || pixelsY != math.Round(pixelsY) {
		return geom.Rect{}, color.NRGBA{}, false
	}
	view := rec.rect.Intersect(rec.clip)
	return view, first.Color, !view.Empty()
}

func roundAnimationClip(at func(int32) fpNode, parent int32) bool {
	for parent >= 0 {
		rec := at(parent)
		if !rec.clipRadii.IsZero() {
			return true
		}
		parent = rec.parent
	}
	return false
}
