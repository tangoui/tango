package paint

import (
	"image"
	"image/draw"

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

	var rects [16]image.Rectangle
	n, area := 0, 0
	for _, rect := range dirty {
		rect = rect.Intersect(r.img.Rect)
		if rect.Empty() {
			continue
		}
		if n == len(rects) {
			return false, r.Render(l, size, scale)
		}
		rects[n] = rect
		n++
		area += rect.Dx() * rect.Dy()
	}
	if area > r.img.Rect.Dx()*r.img.Rect.Dy()/2 {
		return false, r.Render(l, size, scale)
	}
	for _, op := range l.Ops {
		switch o := op.(type) {
		case PushLayer, PopLayer, *PushLayer, *PopLayer:
			return false, errUnflattenedLayer
		case BackdropBlur, ExternalTexture:
			// Blur reads the current target, and a texture may call back to its
			// owner. Both need the ordinary full-frame replay.
			return false, r.Render(l, size, scale)
		case Image:
			if src, ok := o.Img.(*image.RGBA); ok && src != nil && imagePixelsOverlap(src, r.img) {
				return false, r.Render(l, size, scale)
			}
		}
	}
	if n == 0 {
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
	draw.Draw(dst, dst.Rect, image.NewUniform(l.Background), image.Point{}, draw.Src)
	r.cur, r.clip, r.frame = dst, r.img.Rect, r.img.Rect
	r.cmask = nil
	r.stack = r.stack[:0]
	r.m, r.ident = geom.Identity(), true
	r.replay(l.Ops)
}
