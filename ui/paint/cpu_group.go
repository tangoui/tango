package paint

import (
	"image"
	"math"

	"github.com/tangoui/tango/ui/geom"
)

// Keep scratch storage local to the renderer. Active targets never enter the
// cache, so nested groups may use the same size without sharing any pixels.
const (
	groupCacheBytes = 16 << 20
	groupCacheCount = 32
)

func (r *CPU) acquireGroup(bounds image.Rectangle) *image.RGBA {
	for i := len(r.groups) - 1; i >= 0; i-- {
		buf := r.groups[i]
		if buf.Rect.Size() == bounds.Size() {
			last := len(r.groups) - 1
			r.groups[i], r.groups[last] = r.groups[last], nil
			r.groups = r.groups[:last]
			r.groupBytes -= len(buf.Pix)
			buf.Rect = bounds
			clear(buf.Pix)
			return buf
		}
	}
	return image.NewRGBA(bounds)
}

func (r *CPU) releaseGroup(buf *image.RGBA) {
	n := len(buf.Pix)
	if n > groupCacheBytes {
		return
	}
	for len(r.groups) == groupCacheCount || r.groupBytes+n > groupCacheBytes {
		r.groupBytes -= len(r.groups[0].Pix)
		copy(r.groups, r.groups[1:])
		r.groups[len(r.groups)-1] = nil
		r.groups = r.groups[:len(r.groups)-1]
	}
	r.groups = append(r.groups, buf)
	r.groupBytes += n
}

func (r *CPU) replay(ops []Op) {
	base := len(r.stack)
	for i := 0; i < len(ops); i++ {
		op := ops[i]
		if layer, ok := op.(PushLayer); ok {
			end := animationLayerEnd(ops, i)
			r.replayAnimation(layer, ops[i+1:end])
			i = end
			continue
		}
		if group, ok := op.(PushOpacity); ok {
			// Rounded clips outside the group are applied at composite time.
			// Keep the logical scissor so path rasterization uses the same
			// grid and arithmetic as with a parent-sized target.
			bounds := r.groupBounds(ops[i+1:])
			r.pushGroup(bounds, group.Alpha, r.cmask, r.cmaskAt)
			continue
		}
		r.exec(op)
	}
	for len(r.stack) > base {
		r.pop()
	}
}

type boundsState struct {
	m    geom.Affine
	clip image.Rectangle
}

// groupBounds walks the group until its Pop (or end of the list). When an
// operation can sample the target, retain the original parent-sized target.
func (r *CPU) groupBounds(ops []Op) image.Rectangle {
	clip := r.clip.Intersect(r.cur.Rect)
	if clip.Empty() {
		return image.Rectangle{}
	}
	var local [16]boundsState
	stack := local[:0]
	state := boundsState{m: r.m, clip: clip}
	var bounds image.Rectangle
	for _, op := range ops {
		switch o := op.(type) {
		case PushTransform:
			stack = append(stack, state)
			state.m = state.m.Mul(o.M)
		case PushClip:
			stack = append(stack, state)
			if state.m.AxisAligned() && state.m.A == state.m.D {
				state.clip = state.clip.Intersect(r.devRect(state.m.Bounds(o.Rect)))
			} else {
				path := NewPath().RRect(o.Rect, o.Radii).Transform(state.m)
				state.clip = state.clip.Intersect(r.devBounds(path))
			}
		case PushOpacity:
			stack = append(stack, state)
		case Pop:
			if len(stack) == 0 {
				return bounds
			}
			state = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
		case BackdropBlur:
			return clip
		default:
			bounds = bounds.Union(r.groupOpBounds(op, state).Intersect(state.clip))
			if bounds == clip {
				return clip
			}
		}
	}
	return bounds
}

func (r *CPU) groupOpBounds(op Op, state boundsState) image.Rectangle {
	m := state.m
	uniform := m.AxisAligned() && m.A == m.D
	var rect geom.Rect
	switch o := op.(type) {
	case FillRect:
		rect = o.Rect
	case StrokeRect:
		if !uniform && len(o.Dash) != 0 {
			return state.clip // a transformed dashed stroke may extend past its rect
		}
		rect = o.Rect
	case FillPath:
		if o.Path == nil {
			return image.Rectangle{}
		}
		rect = o.Path.Bounds()
	case LinearGradient:
		rect = o.Rect
	case Gradient:
		rect = o.Rect
		if o.Path != nil {
			rect = o.Path.Bounds()
		}
	case Checker:
		rect = o.Rect
	case Image:
		rect = o.Rect
	case ShadowRect:
		if !uniform {
			return state.clip
		}
		o.Rect = m.Bounds(o.Rect)
		k := m.A
		o.Radii = geom.Radii{TL: o.Radii.TL * k, TR: o.Radii.TR * k, BR: o.Radii.BR * k, BL: o.Radii.BL * k}
		o.Shadow.X, o.Shadow.Y = o.Shadow.X*k, o.Shadow.Y*k
		o.Shadow.Blur, o.Shadow.Spread = o.Shadow.Blur*k, o.Shadow.Spread*k
		g, blurred := ShadowPlacement(o, r.scale)
		if blurred {
			return g.Rect.Inset(-g.Margin)
		}
		return r.groupRectBounds(g.Shape, state.clip)
	case Text:
		if !uniform || o.Stroke.Visible() || len(o.Shadows) > 0 {
			return state.clip
		}
		var bounds image.Rectangle
		for _, g := range o.Glyphs {
			if gm, at := r.placedGlyph(o.Origin, g, m, m.IsIdentity()); gm != nil {
				bounds = bounds.Union(image.Rectangle{Min: at, Max: at.Add(gm.mask.Rect.Size())})
			}
		}
		return bounds
	case Damage, ScrollRegion:
		return image.Rectangle{}
	default:
		// In particular, an external texture's CPU fallback is caller-owned.
		return state.clip
	}
	return r.groupRectBounds(m.Bounds(rect), state.clip)
}

func (r *CPU) groupRectBounds(rect geom.Rect, clip image.Rectangle) image.Rectangle {
	s := float64(r.scale)
	x0, y0 := float64(rect.X)*s, float64(rect.Y)*s
	x1, y1 := float64(rect.Right())*s, float64(rect.Bottom())*s
	const lim = 1 << 20 // allow for float32 rounding in the drawing paths
	for _, v := range [...]float64{x0, y0, x1, y1} {
		if !(v >= -lim && v <= lim) {
			return clip
		}
	}
	// Include the rasterizer's one-pixel path margin and device rounding.
	return image.Rect(int(math.Floor(x0))-2, int(math.Floor(y0))-2,
		int(math.Ceil(x1))+2, int(math.Ceil(y1))+2)
}
