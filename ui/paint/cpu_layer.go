package paint

import (
	"image"
	"image/color"
	"math"

	"github.com/tangoui/tango/ui/geom"
)

// SupportsLayers reports that CPU accepts retained layers. Experimental.
func (*CPU) SupportsLayers() bool { return true }

// SupportsLayerKind reports the retained layer kinds CPU optimizes. Experimental.
func (*CPU) SupportsLayerKind(kind LayerKind) bool { return kind == LayerScroll || animationKind(kind) }

type cpuScrollLayer struct {
	view    image.Rectangle
	offset  image.Point
	clear   color.NRGBA
	logical geom.Point
	// Later drawing contaminates the pixels used as the source of a move.
	// Unsafe drawing inside the layer has device-position-dependent coverage.
	overlay, unsafe []image.Rectangle
	damage          []image.Rectangle
	tracked         bool
	usable          bool
}

type scrollScanState struct {
	boundsState
	safe    bool
	rounded PushClip
}

func (r *CPU) scanScrollLayers(l *List) map[uint64]*cpuScrollLayer {
	layers := make(map[uint64]*cpuScrollLayer)
	state := scrollScanState{boundsState{geom.Identity(), r.img.Rect}, true, PushClip{}}
	var stack []scrollScanState
	var current, prior *cpuScrollLayer
	var offset, previousOffset geom.Point
	var delta image.Point
	var depth, layerStack, localDepth int
	for _, op := range l.Ops {
		switch o := op.(type) {
		case PushLayer:
			depth++
			if depth > 1 {
				if current != nil {
					current.usable = false
				}
				continue
			}
			view := r.devRect(o.Viewport).Intersect(state.clip)
			at, aligned := r.scrollPixelOffset(o.Offset)
			current = &cpuScrollLayer{view: view, offset: at, clear: o.Clear, logical: o.Offset,
				usable: o.Kind == LayerScroll && o.ID != 0 && o.Opacity == 1 && o.Clear.A == 255 &&
					state.safe && aligned && r.integralScrollRect(o.Viewport)}
			if clip := state.rounded; !clip.Radii.IsZero() {
				current.usable = current.usable && clip.Rect == o.Viewport && view == r.devRect(clip.Rect)
				// The old clipped corners are contaminated source pixels and the
				// new corners need the flat per-op mask. Replay both via unsafe.
				rad := clip.Radii
				n := int(math.Ceil(float64(max(rad.TL, rad.TR, rad.BL, rad.BR)*r.scale))) + 1
				for _, x := range []int{view.Min.X, view.Max.X - n} {
					for _, y := range []int{view.Min.Y, view.Max.Y - n} {
						current.unsafe = addScrollRect(current.unsafe, image.Rect(x, y, x+n, y+n).Intersect(view))
					}
				}
			}
			if _, duplicate := layers[o.ID]; duplicate {
				current.usable = false
				layers[o.ID].usable = false
			} else {
				layers[o.ID] = current
			}
			offset = o.Offset
			localDepth = 0
			previousOffset, delta = offset, image.Point{}
			prior = r.scrollLayers[o.ID]
			if prior != nil {
				previousOffset = prior.logical
				delta = current.offset.Sub(prior.offset)
			}
			layerStack = len(stack)
			stack = append(stack, state)
			state.clip = view
			continue
		case PopLayer:
			if depth > 0 {
				depth--
				if depth == 0 {
					if len(stack) != layerStack+1 {
						return nil
					}
					state = stack[layerStack]
					stack = stack[:layerStack]
					current = nil
					offset = geom.Point{}
				}
			}
			continue
		case *PushLayer, *PopLayer:
			// Pointer layer commands can be expanded, but aren't candidates for copying.
			return nil
		}
		if depth > 1 {
			continue
		}
		localOp := op
		local := inLocalSpace(op, &localDepth)
		op = translateScopedOp(op, offset, local)
		switch o := op.(type) {
		case PushClip:
			stack = append(stack, state)
			if !state.m.IsIdentity() {
				state.clip = state.clip.Intersect(r.devBounds(NewPath().RRect(o.Rect, o.Radii).Transform(state.m)))
			} else {
				state.clip = state.clip.Intersect(r.devRect(o.Rect))
			}
			if current == nil && state.m.IsIdentity() && !o.Radii.IsZero() && state.rounded.Radii.IsZero() {
				state.rounded = o
			} else if !state.m.IsIdentity() || !o.Radii.IsZero() {
				state.safe = false
				if current != nil {
					current.usable = false
				}
			} else if current != nil && !r.integralScrollRect(o.Rect) {
				current.usable = false
			}
		case PushTransform:
			stack = append(stack, state)
			state.m = state.m.Mul(o.M)
			state.safe = false
			if current != nil {
				current.usable = false
			}
		case PushOpacity:
			stack = append(stack, state)
			state.safe = false
			if current != nil {
				current.usable = false
			}
		case Pop:
			if len(stack) != 0 {
				state = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
			}
		case Damage:
			if current != nil {
				current.tracked = true
				if !o.Rect.Empty() {
					current.damage = addScrollRect(current.damage, r.groupRectBounds(o.Rect, current.view).Intersect(current.view))
				}
			}
		case ScrollRegion:
			if current != nil {
				current.usable = false
			}
		default:
			if current != nil {
				before := translateScopedOp(localOp, previousOffset, local)
				if r.scrollInvariantOp(before, op, delta) {
					continue
				}
				bounds := r.groupOpBounds(op, state.boundsState).Intersect(state.clip)
				current.unsafe = addScrollRect(current.unsafe, bounds)
				if prior != nil {
					beforeBounds := r.groupOpBounds(before, boundsState{geom.Identity(), prior.view}).Intersect(prior.view)
					current.damage = addScrollRect(current.damage, beforeBounds.Add(delta).Intersect(current.view))
				}
			} else if len(layers) != 0 {
				bounds := r.groupOpBounds(op, state.boundsState).Intersect(state.clip)
				for _, previous := range layers {
					previous.overlay = addScrollRect(previous.overlay, bounds.Intersect(previous.view))
				}
			}
		}
	}
	// Overlapping scroll layers must not copy each other's already-moved pixels.
	for id, a := range layers {
		for peer, b := range layers {
			if id != peer && a.view.Overlaps(b.view) {
				a.usable, b.usable = false, false
			}
		}
	}
	return layers
}

func (r *CPU) scrollPixelOffset(p geom.Point) (image.Point, bool) {
	x, y := float64(p.X*r.scale), float64(p.Y*r.scale)
	return image.Pt(int(math.Round(x)), int(math.Round(y))),
		x == math.Round(x) && y == math.Round(y)
}

func (r *CPU) integralScrollRect(rect geom.Rect) bool {
	for _, v := range [...]float32{rect.X, rect.Y, rect.Right(), rect.Bottom()} {
		p := float64(v) * float64(r.scale)
		if p != math.Round(p) {
			return false
		}
	}
	return true
}

func (r *CPU) scrollInvariantOp(before, after Op, delta image.Point) bool {
	// Integer-device translations must preserve the exact raster placement.
	// Gradients, paths and other position-dependent coverage are repainted.
	switch o := after.(type) {
	case FillRect:
		old := before.(FillRect)
		return o.Radii.IsZero() && r.integralScrollRect(o.Rect) &&
			r.integralScrollRect(old.Rect) && r.devRect(old.Rect).Add(delta) == r.devRect(o.Rect)
	case Text:
		old := before.(Text)
		if o.Stroke.Visible() || len(o.Shadows) != 0 {
			return false
		}
		for _, glyph := range o.Glyphs {
			x, y, sub := GlyphPlacement(o.Origin, glyph, r.scale)
			px, py, oldSub := GlyphPlacement(old.Origin, glyph, r.scale)
			if x-px != delta.X || y-py != delta.Y || sub != oldSub {
				return false
			}
		}
		return true
	}
	return false
}

// subtractScrollRect partitions a rectangle around its intersection with cut.
func subtractScrollRect(dst []image.Rectangle, rect, cut image.Rectangle) []image.Rectangle {
	same := rect.Intersect(cut)
	if same.Empty() {
		return append(dst, rect)
	}
	for _, part := range [...]image.Rectangle{
		{Min: rect.Min, Max: image.Pt(rect.Max.X, same.Min.Y)},
		{Min: image.Pt(rect.Min.X, same.Max.Y), Max: rect.Max},
		{Min: image.Pt(rect.Min.X, same.Min.Y), Max: image.Pt(same.Min.X, same.Max.Y)},
		{Min: image.Pt(same.Max.X, same.Min.Y), Max: image.Pt(rect.Max.X, same.Max.Y)},
	} {
		if !part.Empty() {
			dst = append(dst, part)
		}
	}
	return dst
}

func addScrollRect(rects []image.Rectangle, rect image.Rectangle) []image.Rectangle {
	if rect.Empty() {
		return rects
	}
	for _, existing := range rects {
		if rect.In(existing) {
			return rects
		}
	}
	return append(rects, rect)
}

// distinctScrollRects makes a non-overlapping union for replay and accounting.
func distinctScrollRects(rects []image.Rectangle, frame image.Rectangle) []image.Rectangle {
	return partitionScrollDamage(rects, frame, false)
}

// A bounded result can stop at a prefix that already requires a full
// replay. Later input only adds disjoint pieces to the union.
func partitionScrollDamage(rects []image.Rectangle, frame image.Rectangle, bounded bool) []image.Rectangle {
	var out []image.Rectangle
	var pixels int
	pixelLimit := cpuDamagePixelLimit(frame)
	for _, rect := range rects {
		rect = rect.Intersect(frame)
		if rect.Empty() {
			continue
		}
		pieces := []image.Rectangle{rect}
		for _, prior := range out {
			var next []image.Rectangle
			for _, piece := range pieces {
				next = subtractScrollRect(next, piece, prior)
			}
			pieces = next
			if len(pieces) == 0 {
				break
			}
		}
		out = append(out, pieces...)
		if bounded {
			for _, piece := range pieces {
				pixels += piece.Dx() * piece.Dy()
			}
			if len(out) > cpuDamageRectLimit || pixels > pixelLimit {
				break
			}
		}
	}
	return out
}

func (r *CPU) shiftScrollLayers(next map[uint64]*cpuScrollLayer, dirty []image.Rectangle) []image.Rectangle {
	for id, layer := range next {
		old := r.scrollLayers[id]
		if old == nil || !old.usable || !layer.usable || !layer.tracked ||
			old.view != layer.view || old.clear != layer.clear || old.offset == layer.offset {
			continue
		}
		delta := layer.offset.Sub(old.offset)
		dest := layer.view.Intersect(old.view.Add(delta))
		if dest.Empty() {
			continue
		}
		var outside []image.Rectangle
		for _, rect := range dirty {
			outside = subtractScrollRect(outside, rect, layer.view)
		}
		// Copy rows in overlap-safe order; copy itself handles the x overlap.
		start, end, step := dest.Min.Y, dest.Max.Y, 1
		if delta.Y > 0 {
			start, end, step = dest.Max.Y-1, dest.Min.Y-1, -1
		}
		for y := start; y != end; y += step {
			dst := r.img.PixOffset(dest.Min.X, y)
			src := r.img.PixOffset(dest.Min.X-delta.X, y-delta.Y)
			n := dest.Dx() * 4
			copy(r.img.Pix[dst:dst+n], r.img.Pix[src:src+n])
		}
		dirty = subtractScrollRect(outside, layer.view, dest)
		dirty = append(dirty, layer.damage...)
		dirty = append(dirty, layer.overlay...)
		dirty = append(dirty, layer.unsafe...)
		for _, rect := range old.overlay {
			dirty = addScrollRect(dirty, rect.Add(delta).Intersect(layer.view))
		}
		for _, rect := range old.unsafe {
			dirty = addScrollRect(dirty, rect.Add(delta).Intersect(layer.view))
		}
	}
	return partitionScrollDamage(dirty, r.img.Rect, true)
}
