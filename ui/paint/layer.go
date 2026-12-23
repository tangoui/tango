package paint

import (
	"image/color"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/paintstate"
)

// LayerKind identifies the purpose of a retained layer.
//
// Experimental: layer kinds may change in a future release.
type LayerKind uint8

const (
	LayerScroll LayerKind = iota
	LayerOpacity
	LayerTranslate
)

// PushLayer opens a uniquely identified layer. Its Viewport clips it in the
// enclosing coordinate space. Offset translates its local drawing commands
// into that space and must be aligned to device pixels. Content is its local
// content extent. Opacity is the group's alpha in [0, 1].
//
// Experimental: available to renderers that opt into layer support.
type PushLayer struct {
	ID       uint64
	Kind     LayerKind
	Viewport geom.Rect
	Offset   geom.Point
	Opacity  float32
	Content  geom.Rect
	// Clear is the verified uniform backdrop of an opaque scrolling layer.
	// Expanded commands already draw over this backdrop in the parent.
	Clear color.NRGBA
}

// PopLayer closes the nearest PushLayer.
//
// Experimental: available to renderers that opt into layer support.
type PopLayer struct{}

func (PushLayer) isOp() {}
func (PopLayer) isOp()  {}

// PushLayer appends a layer opener. Pair it with PopLayer.
//
// Experimental: available to renderers that opt into layer support.
func (l *List) PushLayer(layer PushLayer) { l.Add(layer) }

// PopLayer closes the innermost layer.
//
// Experimental: available to renderers that opt into layer support.
func (l *List) PopLayer() { l.Add(PopLayer{}) }

// LayerRenderer reports whether a Renderer accepts PushLayer and PopLayer.
//
// Experimental: layer support may change in a future release.
type LayerRenderer interface {
	SupportsLayers() bool
}

// LayerKindRenderer optionally limits layer support to particular kinds.
// A LayerRenderer without this interface supports all kinds.
//
// Experimental: layer support may change in a future release.
type LayerKindRenderer interface {
	LayerRenderer
	SupportsLayerKind(LayerKind) bool
}

// FlattenCache retains the translated commands of live layers between calls.
// Like List, it borrows immutable resources referenced by recorded commands.
//
// Experimental: the zero value is ready to use.
type FlattenCache struct {
	layers map[uint64]*flattenedLayer
	frame  uint64
}

type flattenedLayer struct {
	offset geom.Point
	frame  uint64
	ops    []flattenedOp
}

type flattenedOp struct {
	source, translated Op
	local              bool
}

// FlattenLayers expands src into an ordinary display list. dst and src must
// be distinct lists with independent Ops backing arrays. An optional cache
// can be reused across frames from the same producer.
//
// Experimental: accepts lists containing PushLayer and PopLayer.
func FlattenLayers(dst, src *List, cache *FlattenCache) {
	FlattenLayersExcept(dst, src, cache, nil)
}

// FlattenLayersExcept expands layers for which keep returns false, retaining
// the coordinate space of layers that remain. A nil keep expands every layer.
// dst and src must have independent Ops backing arrays.
//
// Experimental: accepts lists containing PushLayer and PopLayer.
func FlattenLayersExcept(dst, src *List, cache *FlattenCache, keep func(LayerKind) bool) {
	clear(dst.Ops)
	out := dst.Ops[:0]
	*dst = *src
	if cache != nil {
		cache.frame++
		if cache.layers == nil {
			cache.layers = make(map[uint64]*flattenedLayer)
		}
	}
	dst.Ops, _ = flattenLayerOps(out, src.Ops, geom.Point{}, nil, cache, keep)
	if cache != nil {
		for id, layer := range cache.layers {
			if layer.frame != cache.frame {
				delete(cache.layers, id)
			}
		}
	}
}

func (c *FlattenCache) begin(id uint64, offset geom.Point) *flattenedLayer {
	if c == nil {
		return nil
	}
	layer := c.layers[id]
	if layer == nil {
		layer = new(flattenedLayer)
		c.layers[id] = layer
	}
	if layer.offset != offset {
		clear(layer.ops)
		layer.ops = layer.ops[:0]
		layer.offset = offset
	}
	layer.frame = c.frame
	return layer
}

func (c *flattenedLayer) translate(op Op, index int, local bool) Op {
	if index < len(c.ops) {
		entry := &c.ops[index]
		if local != entry.local || !equalOp(op, entry.source) {
			*entry = flattenedOp{op, translateScopedOp(op, c.offset, local), local}
		}
		return entry.translated
	}
	translated := translateScopedOp(op, c.offset, local)
	c.ops = append(c.ops, flattenedOp{op, translated, local})
	return translated
}

func flattenLayerOps(out, ops []Op, offset geom.Point, layer *flattenedLayer, cache *FlattenCache, keep func(LayerKind) bool) ([]Op, []Op) {
	n := 0
	var localDepth int
	for len(ops) != 0 {
		op := ops[0]
		ops = ops[1:]
		switch o := op.(type) {
		case PushLayer:
			out, ops = flattenChildLayer(out, ops, scopedOffset(offset, localDepth != 0), o, cache, keep)
		case *PushLayer:
			if o != nil {
				out, ops = flattenChildLayer(out, ops, scopedOffset(offset, localDepth != 0), *o, cache, keep)
			}
		case PopLayer, *PopLayer:
			if layer != nil {
				clear(layer.ops[n:])
				layer.ops = layer.ops[:n]
			}
			return out, ops
		default:
			local := offset != (geom.Point{}) && inLocalSpace(op, &localDepth)
			if layer != nil {
				out = append(out, layer.translate(op, n, local))
				n++
			} else {
				out = append(out, translateScopedOp(op, offset, local))
			}
		}
	}
	if layer != nil {
		clear(layer.ops[n:])
		layer.ops = layer.ops[:n]
	}
	return out, nil
}

func flattenChildLayer(out, ops []Op, offset geom.Point, child PushLayer, cache *FlattenCache, keep func(LayerKind) bool) ([]Op, []Op) {
	if keep != nil && keep(child.Kind) {
		child.Viewport = child.Viewport.Offset(offset.X, offset.Y)
		child.Offset = child.Offset.Add(offset)
		out = append(out, child)
		out, ops = flattenLayerOps(out, ops, geom.Point{}, nil, cache, keep)
		return append(out, PopLayer{}), ops
	}
	out = append(out, PushClip{Rect: child.Viewport.Offset(offset.X, offset.Y)})
	if child.Opacity < 1 {
		out = append(out, PushOpacity{Alpha: child.Opacity})
	}
	d := offset.Add(child.Offset)
	out, ops = flattenLayerOps(out, ops, d, cache.begin(child.ID, d), cache, keep)
	if child.Opacity < 1 {
		out = append(out, Pop{})
	}
	return append(out, Pop{}), ops
}

// inLocalSpace tracks the transform stack. A clip or opacity pushed below
// a transform also uses its local coordinate space, until the matching Pop.
func inLocalSpace(op Op, depth *int) bool {
	local := *depth != 0
	if local {
		switch op.(type) {
		case PushClip, PushTransform, PushOpacity:
			*depth++
		case Pop:
			*depth--
		}
	} else if _, ok := op.(PushTransform); ok {
		*depth = 1
	}
	return local
}

func scopedOffset(offset geom.Point, local bool) geom.Point {
	if local {
		return geom.Point{}
	}
	return offset
}

func translateScopedOp(op Op, d geom.Point, local bool) Op {
	if local || d == (geom.Point{}) {
		return op
	}
	if o, ok := op.(PushTransform); ok {
		o.M.E += d.X
		o.M.F += d.Y
		return o
	}
	return translateLayerOp(op, d)
}

func translateLayerOp(op Op, d geom.Point) Op {
	if d == (geom.Point{}) {
		return op
	}
	rect := func(r geom.Rect) geom.Rect { return r.Offset(d.X, d.Y) }
	path := func(p *Path) *Path {
		if p == nil {
			return nil
		}
		return p.Transformed(1, d.X, d.Y)
	}
	switch o := op.(type) {
	case FillRect:
		o.Rect = rect(o.Rect)
		return o
	case StrokeRect:
		o.Rect = rect(o.Rect)
		return o
	case ShadowRect:
		o.Rect = rect(o.Rect)
		return o
	case FillPath:
		o.Path = path(o.Path)
		return o
	case LinearGradient:
		o.Rect, o.P0, o.P1 = rect(o.Rect), o.P0.Add(d), o.P1.Add(d)
		return o
	case Gradient:
		o.Rect, o.Path, o.Start, o.End = rect(o.Rect), path(o.Path), o.Start.Add(d), o.End.Add(d)
		return o
	case Checker:
		o.Rect = rect(o.Rect)
		return o
	case Text:
		o.Origin = o.Origin.Add(d)
		return o
	case Image:
		o.Rect = rect(o.Rect)
		return o
	case ExternalTexture:
		o.Rect = rect(o.Rect)
		return o
	case BackdropBlur:
		o.Rect = rect(o.Rect)
		return o
	case PushClip:
		o.Rect = rect(o.Rect)
		return o
	case PushTransform:
		// Geometry below this transform was also translated by d.
		// Conjugation keeps it in the translated coordinate space.
		o.M = geom.Translate(d.X, d.Y).Mul(o.M).Mul(geom.Translate(-d.X, -d.Y))
		return o
	case Damage:
		o.Rect = rect(o.Rect)
		return o
	case ScrollRegion:
		o.Rect = rect(o.Rect)
		return o
	default:
		return op
	}
}

func isLayerOp(op Op) bool {
	switch op.(type) {
	case PushLayer, PopLayer, *PushLayer, *PopLayer:
		return true
	}
	return false
}

func init() {
	paintstate.TranslateOp = func(op any, dx, dy float32) any {
		return translateLayerOp(op.(Op), geom.Pt(dx, dy))
	}
}
