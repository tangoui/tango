package gpu

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"reflect"
	"slices"

	"github.com/tangoui/tango/internal/render/gpu/shaders"
	"github.com/tangoui/tango/internal/render/shader/sl"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

type retainedTexture struct {
	view  image.Rectangle
	size  image.Point
	clear color.NRGBA
	body  []paint.Op
}

type retainedLayers struct {
	enabled, verifying bool
	previous, next     map[uint64]retainedTexture
	targets            map[uint64]int
	reserved           map[uint64]int64
	reservedBytes      int64
	frameSize          image.Point
	scale              float32
	budget, used       int64
	demoted            int
}

func (r *Renderer) SupportsLayers() bool {
	d, ok := r.dev.(RetainedLayerDevice)
	return ok && d.MaxRetainedBytes() > 0
}

// RoundedLayerClip is opt-in per device. All devices share Quad's
// LayerComposite shader, but each must pass offscreen pixel checks.
func (r *Renderer) RoundedLayerClip() bool {
	d, ok := r.dev.(interface{ RoundedLayerClip() bool })
	return ok && d.RoundedLayerClip() && r.SupportsLayers()
}

func isLayerCommand(op paint.Op) bool {
	switch op.(type) {
	case paint.PushLayer, paint.PopLayer:
		return true
	}
	return false
}

func (s *retainedLayers) beginFrame(device Device, size image.Point, scale float32) {
	if size != s.frameSize || scale != s.scale {
		clear(s.previous)
	}
	s.frameSize, s.scale = size, scale
	s.used, s.demoted, s.reservedBytes = 0, 0, 0
	if !s.enabled {
		return
	}
	d := device.(RetainedLayerDevice)
	s.budget = min(d.MaxRetainedBytes(), int64(4)*int64(size.X)*int64(size.Y)*4)
	if s.next == nil {
		s.next = make(map[uint64]retainedTexture)
		s.targets = make(map[uint64]int)
	}
	clear(s.next)
	clear(s.targets)
	clear(s.reserved)
}

// reserveRecentLayers gives last frame's composited textures priority over
// first-use layers. Equal recency is resolved in paint order.
func (r *Renderer) reserveRecentLayers(ops []paint.Op) {
	s := &r.retained
	if !s.enabled || len(s.previous) == 0 {
		return
	}
	if s.reserved == nil {
		s.reserved = make(map[uint64]int64)
	}
	for i, cmd := range ops {
		layer, ok := cmd.(paint.PushLayer)
		if !ok {
			continue
		}
		if _, resident := s.previous[layer.ID]; !resident || s.reserved[layer.ID] != 0 {
			continue
		}
		alpha := retainedAlpha(layer.Opacity)
		if layer.Opacity <= 0 || layer.Clear.A != 255 && alpha >= 1 ||
			!retainableBody(ops[i+1:closeLayer(ops, i)]) {
			continue
		}
		view := r.devRect(layer.Viewport)
		bytes := int64(alignRing(view.Dx())) * int64(alignRing(view.Dy())) * 4
		if bytes > 0 && s.reservedBytes+bytes <= s.budget {
			s.reserved[layer.ID] = bytes
			s.reservedBytes += bytes
		}
	}
}

func retainedAlpha(opacity float32) float32 {
	return float32(math.Round(float64(min(1, opacity)*255))) / 255
}

func (s *retainedLayers) finishFrame() {
	if s.enabled {
		s.previous, s.next = s.next, s.previous
	} else {
		clear(s.previous)
	}
	if s.next == nil && s.previous != nil {
		s.next = make(map[uint64]retainedTexture)
	}
}

func (s *retainedLayers) invalidate() {
	clear(s.previous)
	clear(s.next)
	clear(s.targets)
	clear(s.reserved)
	s.used, s.demoted, s.reservedBytes = 0, 0, 0
}

func closeLayer(ops []paint.Op, start int) int {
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

func (r *Renderer) drawRetained(op paint.PushLayer, ops []paint.Op, start int) int {
	end := closeLayer(ops, start)
	body := ops[start+1 : end]
	offset := r.retainedOffset(op.Offset)
	dst := r.devRect(op.Viewport)
	if dst.Empty() || op.Opacity <= 0 {
		return end
	}
	view := dst.Sub(offset)
	size := image.Pt(alignRing(view.Dx()), alignRing(view.Dy()))
	bytes := int64(size.X) * int64(size.Y) * 4
	s := &r.retained
	alpha := retainedAlpha(op.Opacity)
	target := s.targets[op.ID]
	if target == 0 {
		s.reservedBytes -= s.reserved[op.ID]
		delete(s.reserved, op.ID)
		overBudget := s.used+bytes+s.reservedBytes > s.budget
		if overBudget || op.ID == 0 || op.Clear.A != 255 && alpha >= 1 ||
			r.clip().xf || op.Clear.A == 255 && r.clip().rect.Z > 0 && !r.RoundedLayerClip() || !retainableBody(body) {
			if overBudget {
				s.demoted++
			}
			var fallback paint.List
			paint.FlattenLayers(&fallback, &paint.List{Ops: ops[start:min(end+1, len(ops))]}, nil)
			r.drawOps(fallback.Ops)
			return end
		}
		target = len(r.frame.Layers) + 1
		r.frame.Layers = append(r.frame.Layers, LayerDesc{Size: size, Bounds: image.Rectangle{Max: size}})
		r.layerDrawn = append(r.layerDrawn, false)
		s.targets[op.ID] = target
		s.used += bytes

		old, exists := s.previous[op.ID]
		var dirty []image.Rectangle
		tracked := false
		for i := 0; i < len(body); i++ {
			switch cmd := body[i].(type) {
			case paint.PushLayer:
				i = closeLayer(body, i)
			case paint.Damage:
				tracked = true
				if !cmd.Rect.Empty() {
					dirty = append(dirty, r.outBounds(cmd.Rect, 0).Intersect(view))
				}
			}
		}
		contentChanged := !tracked && !reflect.DeepEqual(old.body, body)
		texture := retainedTexture{view: view, size: size, clear: op.Clear}
		if !tracked {
			texture.body = old.body
			if contentChanged {
				texture.body = slices.Clone(body)
			}
		}
		s.next[op.ID] = texture
		if !exists || old.size != size || old.clear != op.Clear || contentChanged {
			dirty = []image.Rectangle{view}
		} else {
			dirty = unionRetainedRects(append(dirty, ringExposed(view, old.view)...))
		}
		if op.Clear.A != 255 && len(dirty) != 0 {
			dirty = []image.Rectangle{view}
		}
		retained := RetainedLayer{ID: op.ID, Size: size, Origin: ringPoint(view.Min, size),
			Target: target, Fresh: !exists || old.size != size || old.clear != op.Clear || len(dirty) != 0 && op.Clear.A != 255}
		for _, rect := range dirty {
			retained.UpdatedPixels += rect.Dx() * rect.Dy()
			walkRing(rect, size, func(local, texels image.Rectangle) {
				r.drawRetainedPart(target, size, body, local, texels, op.Clear)
			})
		}
		r.frame.Retained = append(r.frame.Retained, retained)
	}
	texture := s.next[op.ID]
	a := alpha
	compositeClip := r.clip()
	compositeClip.scissor = compositeClip.scissor.Intersect(dst)
	// Applying the mask once to preblended content differs from flat
	// per-op coverage where primitives overlap. Replay the corner bands
	// under the original clip, keeping the opaque interior in the ring.
	if op.Clear.A == 255 && compositeClip.rect.Z > 0 {
		rad := compositeClip.radii
		n := min((dst.Dy()+1)/2, clampInt(math.Ceil(float64(max(rad.X, rad.Y, rad.Z, rad.W))))+1)
		// Straight sides can also have partial coverage at fractional DPI.
		middle := dst
		middle.Min.X++
		middle.Max.X--
		middle.Min.Y += n
		middle.Max.Y -= n
		var flat paint.List
		paint.FlattenLayers(&flat, &paint.List{Ops: ops[start:min(end+1, len(ops))]}, nil)
		for _, band := range ringExposed(dst, middle) {
			clip := compositeClip
			clip.scissor = clip.scissor.Intersect(band)
			if !clip.scissor.Empty() {
				r.clips = append(r.clips, clip)
				r.drawOps(flat.Ops)
				r.clips = r.clips[:len(r.clips)-1]
			}
		}
		compositeClip.scissor = compositeClip.scissor.Intersect(middle)
	}
	r.clips = append(r.clips, compositeClip)
	walkRing(view.Intersect(texture.view), texture.size, func(local, texels image.Rectangle) {
		dest := local.Add(offset)
		r.clips[len(r.clips)-1].scissor = compositeClip.scissor.Intersect(dest)
		tw, th := float32(texture.size.X), float32(texture.size.Y)
		r.emitTex(shaders.Instance{
			Rect: rectV4(dest), Color: sl.V4(a, a, a, a),
			UV: sl.V4(float32(texels.Min.X)/tw, float32(texels.Min.Y)/th,
				float32(texels.Dx())/tw, float32(texels.Dy())/th),
			Kind: sl.V4(shaders.KindPatch, 0.5/tw, 0.5/th, 1),
		}, dest, 0, target)
	})
	r.clips = r.clips[:len(r.clips)-1]
	return end
}

func retainableBody(body []paint.Op) bool {
	for _, op := range body {
		switch op.(type) {
		case paint.BackdropBlur, paint.ExternalTexture, paint.ScrollRegion,
			paint.Gradient, paint.LinearGradient:
			return false
		}
	}
	return true
}

func (r *Renderer) retainedOffset(p geom.Point) image.Point {
	return image.Pt(clampInt(math.Round(float64(p.X)*float64(r.scale))),
		clampInt(math.Round(float64(p.Y)*float64(r.scale))))
}

func (r *Renderer) drawRetainedPart(target int, size image.Point, body []paint.Op, local, texels image.Rectangle, clearColor color.NRGBA) {
	oldTarget, oldAlpha := r.target, r.alpha
	oldFull, oldRoot := r.full, r.root
	oldPartial := r.partial
	oldClips := len(r.clips)
	r.full, r.root = image.Rectangle{Max: size}, texels
	r.partial = false // Texture updates have their own scissor.
	r.target, r.alpha = target, 1
	r.clips = append(r.clips, clipState{scissor: texels, full: r.full})
	if clearColor.A == 255 {
		r.emit(shaders.Instance{
			Rect: rectV4(texels), Color: premul(clearColor), Kind: sl.V4(shaders.KindSolid, 0, 0, 0),
		}, texels)
	}
	d := texels.Min.Sub(local.Min)
	dx, dy := float32(d.X)/r.scale, float32(d.Y)/r.scale
	translated := make([]paint.Op, 0, len(body))
	for _, op := range body {
		if child, ok := op.(paint.PushLayer); ok {
			child.Viewport = child.Viewport.Offset(dx, dy)
			child.Offset = child.Offset.Add(geom.Pt(dx, dy))
			translated = append(translated, child)
		} else {
			translated = append(translated, translateRetainedOp(op, geom.Pt(dx, dy)))
		}
	}
	r.drawOps(translated)
	r.clips = r.clips[:oldClips]
	r.target, r.alpha = oldTarget, oldAlpha
	r.full, r.root = oldFull, oldRoot
	r.partial = oldPartial
}

func alignRing(n int) int { return (n + 63) &^ 63 }

func ringPoint(p, size image.Point) image.Point {
	return image.Pt((p.X%size.X+size.X)%size.X, (p.Y%size.Y+size.Y)%size.Y)
}

func walkRing(rect image.Rectangle, size image.Point, visit func(local, texels image.Rectangle)) {
	for y := rect.Min.Y; y < rect.Max.Y; {
		origin := ringPoint(image.Pt(rect.Min.X, y), size)
		height := min(size.Y-origin.Y, rect.Max.Y-y)
		for x := rect.Min.X; x < rect.Max.X; {
			p := ringPoint(image.Pt(x, y), size)
			width := min(size.X-p.X, rect.Max.X-x)
			dim := image.Pt(width, height)
			visit(image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x, y).Add(dim)},
				image.Rectangle{Min: p, Max: p.Add(dim)})
			x += width
		}
		y += height
	}
}

func ringExposed(view, old image.Rectangle) []image.Rectangle {
	common := view.Intersect(old)
	if common.Empty() {
		return []image.Rectangle{view}
	}
	return []image.Rectangle{
		image.Rect(view.Min.X, view.Min.Y, view.Max.X, common.Min.Y),
		image.Rect(view.Min.X, common.Max.Y, view.Max.X, view.Max.Y),
		image.Rect(view.Min.X, common.Min.Y, common.Min.X, common.Max.Y),
		image.Rect(common.Max.X, common.Min.Y, view.Max.X, common.Max.Y),
	}
}

func unionRetainedRects(rects []image.Rectangle) []image.Rectangle {
	var result []image.Rectangle
	for _, rect := range rects {
		if rect.Empty() {
			continue
		}
		for i := 0; i < len(result); {
			if rect.Overlaps(result[i]) {
				rect = rect.Union(result[i])
				result = append(result[:i], result[i+1:]...)
				i = 0
			} else {
				i++
			}
		}
		result = append(result, rect)
	}
	return result
}

func (r *Renderer) verifyRetained(bg color.NRGBA, ops []paint.Op, size image.Point, scale float32) error {
	reader, ok := r.dev.(PixelReader)
	if !ok {
		return nil
	}
	got, err := reader.ReadPixels()
	if err != nil {
		return err
	}
	var flat paint.List
	paint.FlattenLayers(&flat, &paint.List{Ops: ops}, nil)
	r.retained.verifying = true
	err = r.frame1(bg, flat.Ops, size, scale, false)
	r.retained.verifying = false
	if err != nil {
		return err
	}
	want, err := reader.ReadPixels()
	if err != nil {
		return err
	}
	if got.Rect != want.Rect || len(got.Pix) != len(want.Pix) {
		return fmt.Errorf("gpu: retained redraw bounds differ: %v and %v", got.Rect, want.Rect)
	}
	mismatch := 0
	for i, a := range got.Pix {
		if absInt(int(a)-int(want.Pix[i])) > verifyCopyTolerance {
			mismatch++
		}
	}

	var ids []uint64
	for id := range r.retained.next {
		ids = append(ids, id)
	}
	if mismatch != 0 {
		r.retained.invalidate()
		return fmt.Errorf("gpu: retained layers %v differ from redraw in %d channels", ids, mismatch)
	}
	return nil
}

func translateRetainedOp(op paint.Op, delta geom.Point) paint.Op {
	if delta == (geom.Point{}) {
		return op
	}
	m := geom.Translate(delta.X, delta.Y)
	switch o := op.(type) {
	case paint.FillPath:
		if o.Path != nil {
			o.Path = o.Path.Transform(m)
		}
		return o
	case paint.Text:
		o.Origin = o.Origin.Add(delta)
		return o
	case paint.Checker:
		o.Rect = o.Rect.Offset(delta.X, delta.Y)
		return o
	case paint.PushTransform:
		o.M = m.Mul(o.M).Mul(geom.Translate(-delta.X, -delta.Y))
		return o
	default:
		return mapOp(op, m)
	}
}
