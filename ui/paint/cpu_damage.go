package paint

import (
	"image"
	"image/color"
	"image/draw"
	"slices"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/paintstate"
)

const cpuDamageRectLimit = 16

func init() {
	paintstate.RetainCPUFrame = func(renderer any, size geom.Size, scale float32, background color.NRGBA) bool {
		r := renderer.(*CPU)
		if r.img == nil || r.size != size || r.frameScale != scale || r.background != background || r.frameGamma != r.TextGamma {
			return false
		}
		r.repaintPixels, r.repaintCommands = 0, 0
		r.animationReplayOps = 0
		// Keep scroll metadata for the pixels that are still on screen.
		// Animation textures may also include off-screen content.
		if len(r.animationLayers) > 0 {
			r.gen++
		}
		return true
	}
}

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
	original := l
	hasLayers := slices.ContainsFunc(l.Ops, isLayerOp)
	var next map[uint64]*cpuScrollLayer
	var flat List
	if hasLayers {
		// Cross-target reads require a full frame before any in-place move.
		if r.requiresFullReplay(l) {
			return false, r.Render(l, size, scale)
		}
		r.prepare(scale)
		next = r.scanScrollLayers(l)
		FlattenLayersExcept(&flat, l, nil, animationKind)
		l = &flat
		dirty = r.shiftScrollLayers(next, dirty)
	}
	r.scrollLayers = next
	var rects [cpuDamageRectLimit]image.Rectangle
	n, area := 0, 0
	for i, rect := range dirty {
		rect = rect.Intersect(r.img.Rect)
		if rect.Empty() {
			continue
		}
		if n == len(rects) {
			// Scroll damage partitioning may stop at a prefix that already
			// exceeds the replay budget. Only ordinary lists have the complete
			// sequence of damage rectangles available here.
			if hasLayers {
				return false, r.Render(original, size, scale)
			}
			// A dense local region (such as a rebuilt toolbar) can have
			// many small damage rectangles. Replay their bounding box once
			// if it still fits the existing pixel budget.
			bounds := rect
			for _, prior := range rects {
				bounds = bounds.Union(prior)
			}
			for _, remaining := range dirty[i+1:] {
				bounds = bounds.Union(remaining.Intersect(r.img.Rect))
			}
			rects[0], n, area = bounds, 1, bounds.Dx()*bounds.Dy()
			break
		}
		rects[n] = rect
		n++
		area += rect.Dx() * rect.Dy()
	}
	if area > cpuDamagePixelLimit(r.img.Rect) {
		return false, r.Render(original, size, scale)
	}
	// For an ordinary list keep the inexpensive damage-area rejection ahead
	// of the resource scan, as in the original partial renderer.
	if !hasLayers && r.requiresFullReplay(l) {
		return false, r.Render(l, size, scale)
	}
	if n == 0 {
		// A frame can change content outside the window. Its local damage
		// must invalidate an animation bitmap before that content moves in.
		if len(r.animationLayers) > 0 {
			r.gen++
		}
		return true, nil
	}
	if !hasLayers {
		r.prepare(scale)
	}
	r.gen++
	for _, rect := range rects[:n] {
		target := r.img.SubImage(rect).(*image.RGBA)
		r.drawFrame(l, target)
	}
	r.cur = r.img
	r.trimCaches()
	return true, nil
}

func cpuDamagePixelLimit(frame image.Rectangle) int {
	return frame.Dx() * frame.Dy() / 2
}

func (r *CPU) requiresFullReplay(l *List) bool {
	for _, op := range l.Ops {
		switch o := op.(type) {
		case BackdropBlur, ExternalTexture:
			return true
		case Image:
			if src, ok := o.Img.(*image.RGBA); ok && src != nil && imagePixelsOverlap(src, r.img) {
				return true
			}
		}
	}
	return false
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
