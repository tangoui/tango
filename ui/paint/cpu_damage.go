package paint

import (
	"image"
	"image/draw"
	"slices"

	"github.com/tangoui/tango/ui/geom"
)

// RenderDamage updates the existing frame by replaying the list within the
// supplied device-pixel rectangles. The caller must cover all changed pixels,
// including ScrollRegion destinations. Nil requests a full render. An empty,
// non-nil slice retains the frame when its geometry and background match.
// The return value reports whether replay was restricted to the supplied
// damage. A presenter can use its own damage tracking after a full replay.
func (r *CPU) RenderDamage(l *List, size geom.Size, scale float32, dirty []image.Rectangle) (bool, error) {
	if scale <= 0 {
		scale = 1
	}
	if dirty == nil || r.img == nil || size != r.size || scale != r.frameScale ||
		l.Background != r.background || r.TextGamma != r.frameGamma {
		return false, r.Render(l, size, scale)
	}

	r.repaintPixels, r.repaintCommands = 0, 0
	r.animationReplayOps = 0
	r.prepare(scale)
	original := l
	var next map[uint64]*cpuScrollLayer
	var flat List
	if slices.ContainsFunc(l.Ops, isLayerOp) {
		next = r.scanScrollLayers(l)
		FlattenLayersExcept(&flat, l, nil, animationKind)
		l = &flat
	}
	for _, op := range original.Ops {
		switch o := op.(type) {
		case BackdropBlur, ExternalTexture:
			return false, r.Render(original, size, scale)
		case Image:
			if src, ok := o.Img.(*image.RGBA); ok && src != nil && imagePixelsOverlap(src, r.img) {
				return false, r.Render(original, size, scale)
			}
		}
	}
	if len(next) != 0 || len(r.scrollLayers) != 0 {
		dirty = r.shiftScrollLayers(next, dirty)
	}
	r.scrollLayers = next
	var rects [16]image.Rectangle
	n, area := 0, 0
	for _, rect := range dirty {
		rect = rect.Intersect(r.img.Rect)
		if rect.Empty() {
			continue
		}
		if n == len(rects) {
			return false, r.Render(original, size, scale)
		}
		rects[n] = rect
		n++
		area += rect.Dx() * rect.Dy()
	}
	if area > r.img.Rect.Dx()*r.img.Rect.Dy()/2 {
		return false, r.Render(original, size, scale)
	}
	if n == 0 {
		// A frame can change content outside the window. Its local damage
		// must invalidate an animation bitmap before that content moves in.
		if len(r.animationLayers) > 0 {
			r.gen++
		}
		return true, nil
	}
	r.prepare(scale)
	r.gen++
	for _, rect := range rects[:n] {
		target := r.img.SubImage(rect).(*image.RGBA)
		r.drawFrame(l, target)
	}
	r.cur = r.img
	r.trimCaches()
	return true, nil
}

func (r *CPU) drawFrame(l *List, dst *image.RGBA) {
	r.repaintPixels += dst.Rect.Dx() * dst.Rect.Dy()
	r.repaintCommands += len(l.Ops)
	draw.Draw(dst, dst.Rect, image.NewUniform(l.Background), image.Point{}, draw.Src)
	r.cur, r.clip, r.frame = dst, r.img.Rect, r.img.Rect
	r.cmask = nil
	r.stack = r.stack[:0]
	r.m, r.ident = geom.Identity(), true
	r.replay(l.Ops)
}
