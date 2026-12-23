package paint

import (
	"image"
	"image/draw"
	"slices"

	"github.com/tangoui/tango/ui/geom"
)

type cpuAnimationLayer struct {
	bitmap *image.RGBA
	kind   LayerKind
	local  image.Rectangle
	offset image.Point
	body   []Op
	frame  uint32
	used   uint64
}

func animationKind(kind LayerKind) bool {
	return kind == LayerOpacity || kind == LayerTranslate
}

func (r *CPU) dropAnimation(id uint64) {
	if entry := r.animationLayers[id]; entry != nil {
		r.animationBytes -= len(entry.bitmap.Pix)
		delete(r.animationLayers, id)
	}
}

func (r *CPU) clearAnimations() {
	clear(r.animationLayers)
	r.animationBytes = 0
}

func (r *CPU) reserveAnimation(bytes int) bool {
	budget := len(r.img.Pix) * 4
	if r.animationBudget > 0 {
		budget = min(budget, r.animationBudget)
	}
	if bytes > budget {
		return false
	}
	for r.animationBytes+bytes > budget {
		var oldest uint64
		var used uint64
		for id, entry := range r.animationLayers {
			if oldest == 0 || entry.used < used {
				oldest, used = id, entry.used
			}
		}
		r.dropAnimation(oldest)
		r.animationEvictions++
	}
	return true
}

// animationBitmap retains the same premultiplied group that PushOpacity
// would composite, or a fully opaque rectangle for a pure translation.
func (r *CPU) animationBitmap(layer PushLayer, body []Op) *image.RGBA {
	if layer.ID == 0 || !r.ident || r.img == nil || !animationKind(layer.Kind) {
		return nil
	}
	offset, aligned := r.scrollPixelOffset(layer.Offset)
	if !aligned {
		return nil
	}
	view := r.devRect(layer.Viewport)
	local := view.Sub(offset)
	if view.Empty() || !view.Overlaps(r.clip.Intersect(r.cur.Rect)) {
		return nil
	}
	if layer.Kind == LayerTranslate {
		if layer.Opacity != 1 || r.cmask != nil || !r.integralScrollRect(layer.Viewport) || len(body) == 0 {
			return nil
		}
		fill, ok := body[0].(FillRect)
		localView := layer.Viewport.Offset(-layer.Offset.X, -layer.Offset.Y)
		if !ok || fill.Color.A != 255 || !fill.Radii.IsZero() || fill.Rect.Intersect(localView) != localView {
			return nil
		}
	}
	var damage []image.Rectangle
	tracked := false
	commands := make([]Op, 0, len(body))
	for _, op := range body {
		switch o := op.(type) {
		case Damage:
			tracked = true
			if !o.Rect.Empty() {
				damage = append(damage, r.groupRectBounds(o.Rect, local).Intersect(local))
			}
			continue
		case BackdropBlur, ExternalTexture, Image, PushLayer, PopLayer, *PushLayer, *PopLayer, ScrollRegion:
			return nil
		}
		if layer.Kind == LayerTranslate {
			switch o := op.(type) {
			case PushClip:
				if !o.Radii.IsZero() || !r.integralScrollRect(o.Rect) {
					return nil
				}
			case Pop:
			default:
				if !r.scrollInvariantOp(op, translateLayerOp(op, layer.Offset), offset) {
					return nil
				}
			}
		}
		commands = append(commands, op)
	}
	entry := r.animationLayers[layer.ID]
	if entry != nil && (entry.kind != layer.Kind || entry.local != local ||
		entry.frame != r.gen && entry.frame+1 != r.gen ||
		layer.Kind == LayerOpacity && entry.offset != offset) {
		r.dropAnimation(layer.ID)
		entry = nil
	}
	if entry != nil && entry.frame != r.gen {
		same := slices.EqualFunc(commands, entry.body, equalOp)
		if !same && (!tracked || len(damage) == 0) {
			r.dropAnimation(layer.ID)
			entry = nil
		}
	}
	if entry == nil {
		bytes := int64(local.Dx()) * int64(local.Dy()) * 4
		if bytes <= 0 || bytes > int64(len(r.img.Pix))*4 || !r.reserveAnimation(int(bytes)) {
			return nil
		}
		if r.animationLayers == nil {
			r.animationLayers = make(map[uint64]*cpuAnimationLayer)
		}
		// Opacity layers keep their absolute coordinates. Translation layers
		// can be rasterized locally once, then rebased by an integer move.
		raster := local
		rasterOps := commands
		if layer.Kind == LayerOpacity {
			raster = view
			rasterOps = translatedAnimationOps(commands, layer.Offset)
		}
		bitmap := r.RenderRegion(rasterOps, raster, r.scale)
		r.animationReplayOps += len(commands)
		entry = &cpuAnimationLayer{bitmap: bitmap, kind: layer.Kind, local: local, offset: offset, body: slices.Clone(commands), frame: r.gen}
		r.animationLayers[layer.ID] = entry
		r.animationBytes += len(bitmap.Pix)
	} else if entry.frame != r.gen && len(damage) > 0 {
		for _, rect := range distinctScrollRects(damage, local) {
			rasterOps := commands
			if layer.Kind == LayerOpacity {
				rect = rect.Add(offset)
				rasterOps = translatedAnimationOps(commands, layer.Offset)
			}
			pixels := r.RenderRegion(rasterOps, rect, r.scale)
			draw.Draw(entry.bitmap, rect, pixels, rect.Min, draw.Src)
			r.animationReplayOps += len(commands)
		}
		entry.body = slices.Clone(commands)
	}
	entry.frame = r.gen
	r.animationUse++
	entry.used = r.animationUse
	bitmap := *entry.bitmap
	if layer.Kind == LayerTranslate {
		bitmap.Rect = bitmap.Rect.Add(offset)
	}
	return &bitmap
}

func translatedAnimationOps(ops []Op, offset geom.Point) []Op {
	if offset == (geom.Point{}) {
		return ops
	}
	out := make([]Op, len(ops))
	var depth int
	for i, op := range ops {
		out[i] = translateScopedOp(op, offset, inLocalSpace(op, &depth))
	}
	return out
}

func animationLayerEnd(ops []Op, start int) int {
	depth := 1
	for i := start + 1; i < len(ops); i++ {
		switch ops[i].(type) {
		case PushLayer, *PushLayer:
			depth++
		case PopLayer, *PopLayer:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(ops)
}

func (r *CPU) replayAnimation(layer PushLayer, body []Op) {
	bitmap := r.animationBitmap(layer, body)
	if bitmap != nil && (layer.Kind == LayerTranslate || layer.Opacity < 1) {
		if layer.Kind == LayerTranslate {
			clip := bitmap.Rect.Intersect(r.clip).Intersect(r.cur.Rect)
			draw.Draw(r.cur, clip, bitmap, clip.Min, draw.Src)
		} else {
			compositeLayer(r.cur, bitmap, r.cmask, r.cmaskAt, layer.Opacity, r.clip)
		}
		return
	}
	// At opacity one FlattenLayers intentionally omits the group. Keep its
	// direct blend semantics (including integer source-over quantization),
	// while warming the group for the subsequent opacity-only frames.
	if r.devRect(layer.Viewport).Overlaps(r.clip.Intersect(r.cur.Rect)) {
		r.animationReplayOps += len(body)
	}
	var flat []Op
	flat, _ = flattenChildLayer(flat, append(slices.Clone(body), PopLayer{}), geom.Point{}, layer, nil, nil)
	r.replay(flat)
}
