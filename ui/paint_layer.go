package ui

import (
	"image/color"
	"math"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/paintstate"
	"github.com/tangoui/tango/ui/paint"
)

type scrollLayerInfo struct {
	ID       ID
	Viewport geom.Rect
	Offset   geom.Point
	Damage   []geom.Rect
	Exposed  []geom.Rect
}

type scrollLayer struct {
	scrollLayerInfo
	windowBase         vec64
	radii              geom.Radii
	content            geom.Rect
	clear              color.NRGBA
	begin, end         int
	bodyBegin, bodyEnd int
	animation          bool
	kind               paint.LayerKind
	opacity            float32
	parent             int
	shifts             int
	first, last        int
	eligible           bool
	output             bool
	ink                map[ID]scrollLayerInk
}

type scrollLayerInk struct {
	bounds geom.Rect
	origin geom.Point
	sum    uint64
}

type scrollLayerFrame struct {
	priorLayers []scrollLayer
	layers      []scrollLayer
	current     int
	rounded     int
}

type scrollLayerState struct {
	frame           scrollLayerFrame
	previous        map[ID]scrollLayer
	active          []scrollLayerInfo
	list            paint.List
	published       *paint.List
	compositeDamage []geom.Rect
	coverage        *scrollCoverageStats
}

func (r *Runner) layers() []scrollLayerInfo { return r.scrollPaint.active }

func (r *Runner) beginScrollLayers() {
	f := &r.scrollPaint.frame
	clear(f.priorLayers)
	f.layers, f.priorLayers = f.priorLayers[:0], f.layers
	f.current = -1
	f.rounded = 0
	r.c.scrollPaint = f
	if coverage := r.scrollPaint.coverage; coverage != nil {
		coverage.reset()
	}
}

func (c *Context) snapScroll(x, y float32) (float32, float32) {
	scale := c.runner.renderScale
	if !(scale > 0) {
		return x, y
	}
	return float32(math.Round(float64(x*scale))) / scale,
		float32(math.Round(float64(y*scale))) / scale
}

func (c *Context) positionScrollLayer(index int, view geom.Rect, sx, sy float32) (float32, float32) {
	layer := &c.scrollPaint.layers[index]
	if layer.radii.IsZero() {
		sx, sy = c.snapScroll(sx, sy)
	}
	x, y := view.X-sx, view.Y-sy
	ox, oy := c.snapScroll(x, y)
	// Leave fractional axes in screen coordinates. Subtracting a rounded
	// origin and adding it back can move a half-pixel across a raster tie.
	if !layer.radii.IsZero() {
		if x != ox {
			ox = 0
		}
		if y != oy {
			oy = 0
		}
	}
	layer.Offset = geom.Pt(ox, oy)
	return sx, sy
}

// The enclosing PushClip carries the layer mask through flattening and
// composition. CPU is public, so keep its capability internal here.
func roundedLayerClip(renderer paint.Renderer) bool {
	if _, ok := renderer.(*paint.CPU); ok {
		return true
	}
	caps, ok := renderer.(interface{ RoundedLayerClip() bool })
	return ok && caps.RoundedLayerClip()
}

func (c *Context) openScrollLayer(l *paint.List, n *node, view geom.Rect, offset geom.Point) int {
	f := c.scrollPaint
	if f == nil || n.scroll == nil || view.Empty() || len(n.kids) == 0 ||
		!n.ln.ScrollX && !n.ln.ScrollY || c.paintXfOn || l.IconNote != nil {
		return -1
	}
	scroll := n.scroll
	canX := n.ln.ScrollX && scroll.maxX() > 0
	canY := n.ln.ScrollY && scroll.maxY() > 0
	// Nested candidates still participate in the overlap check, even
	// when the inner viewport currently has no scroll range.
	if f.current < 0 && !canX && !canY {
		return -1
	}
	for p := n; p != nil; p = p.parent {
		if (p.scroll != nil || p.clip) && !p.radii.IsZero() &&
			(p != n || f.current >= 0 || c.runner.noScrollLayers || !roundedLayerClip(c.runner.renderer)) {
			f.rounded++
			return -1
		}
		if p.opacity > 0 || p.xf != nil {
			return -1
		}
	}
	for _, shift := range c.shifts {
		for p := shift.content; p != nil; p = p.parent {
			if p == n {
				return -1
			}
		}
	}
	commands := c.paintCommands(l.Ops)
	begin := commands.len()
	backdrop, ok := solidScrollBackdrop(commands, begin, l.Background, view, n.radii)
	if !ok {
		return -1
	}
	i := len(f.layers)
	f.layers = append(f.layers, scrollLayer{
		scrollLayerInfo: scrollLayerInfo{ID: n.id, Viewport: view, Offset: offset},
		content:         geom.Rect{W: n.ln.Content.W, H: n.ln.Content.H},
		clear:           backdrop,
		begin:           begin,
		first:           c.fp.currentLen(),
		parent:          f.current,
		shifts:          len(c.shifts),
		windowBase:      scroll.base,
		radii:           n.radii,
	})
	f.current = i
	return i
}

// solidScrollBackdrop proves a uniform backdrop for every point in view.
// An opaque covering fill reestablishes the proof after earlier drawing.
func solidScrollBackdrop(commands paintCommands, end int, background color.NRGBA, view geom.Rect, radii geom.Radii) (color.NRGBA, bool) {
	// Only the interior needs a uniform backdrop. The enclosing clip is
	// still present when the layer is composited over the actual corners.
	if !radii.IsZero() {
		if end == 0 {
			return color.NRGBA{}, false
		}
		var clip paint.PushClip
		commands.visit(end-1, end, func(ops []paint.Op) { clip, _ = ops[0].(paint.PushClip) })
		if clip.Rect != view || clip.Radii != radii {
			return color.NRGBA{}, false
		}
		end--
	}
	type clipState struct {
		rect geom.Rect
		safe bool
	}
	var local [12]clipState
	stack := append(local[:0], clipState{view, true})
	col := background
	ok := col.A == 255
	commands.visit(0, end, func(ops []paint.Op) {
		for _, op := range ops {
			top := stack[len(stack)-1]
			switch o := op.(type) {
			case paint.PushClip:
				if top.safe {
					top.rect = top.rect.Intersect(o.Rect)
				}
				top.safe = top.safe && o.Radii.IsZero()
				stack = append(stack, top)
			case paint.PushTransform, paint.PushOpacity:
				stack = append(stack, clipState{top.rect, false})
			case paint.Pop:
				if len(stack) > 1 {
					stack = stack[:len(stack)-1]
				} else {
					ok = false
				}
			case paint.Damage, paint.ScrollRegion:
			case paint.FillRect:
				if top.rect.Empty() || top.safe && o.Rect.Intersect(top.rect).Empty() {
					continue
				}
				ok = top.safe && top.rect == view && (o.Radii.IsZero() || o.Rect == view && o.Radii == radii) &&
					o.Color.A == 255 && o.Rect.Intersect(view) == view
				if ok {
					col = o.Color
				}
			default:
				if !top.rect.Empty() && (!top.safe || scrollOpMayTouch(op, top.rect)) {
					ok = false
				}
			}
		}
	})
	top := stack[len(stack)-1]
	return col, ok && top.safe && top.rect == view
}

func scrollOpMayTouch(op paint.Op, view geom.Rect) bool {
	var state fpState
	state.stack = append(state.stack, geom.Identity())
	switch op.(type) {
	case paint.StrokeRect, paint.ShadowRect, paint.FillPath, paint.LinearGradient,
		paint.Gradient, paint.Checker, paint.Text, paint.Image, paint.ExternalTexture, paint.BackdropBlur:
		_, bounds := state.scan(&fpNode{}, []paint.Op{op}, 0, geom.Rect{})
		return state.unbounded || !bounds.Intersect(view).Empty()
	}
	return true
}

func (c *Context) closeScrollLayer(l *paint.List, i int) {
	if i < 0 {
		return
	}
	f := c.scrollPaint
	rec := &f.layers[i]
	f.current = rec.parent
	commands := c.paintCommands(l.Ops)
	rec.end = commands.len()
	rec.last = c.fp.currentLen()
	rec.bodyBegin, rec.bodyEnd = rec.begin, rec.end
	rec.opacity = 1
	rec.eligible = rec.end > rec.begin && len(c.shifts) == rec.shifts
	depth := 0
	commands.visit(rec.begin, rec.end, func(ops []paint.Op) {
		for _, op := range ops {
			switch op.(type) {
			case paint.PushClip, paint.PushOpacity, paint.PushTransform:
				depth++
			case paint.Pop:
				depth--
				rec.eligible = rec.eligible && depth >= 0
			case paint.FillRect, paint.StrokeRect, paint.ShadowRect, paint.FillPath,
				paint.LinearGradient, paint.Gradient, paint.Checker, paint.Text, paint.Image:
			default:
				// Readback, external textures and redraw declarations depend
				// on the original target or its coordinates.
				rec.eligible = false
			}
		}
	})
	rec.eligible = rec.eligible && depth == 0
}

// A rounded viewport contributes its position relative to a child to
// the damage fingerprint. For local paint reuse only, compare at the
// old child position. Keep the actual fingerprint for screen damage.
func (c *Context) sameScrollInheritance(old, current fpNode, layer *scrollLayer) bool {
	if old.inh == current.inh {
		return true
	}
	if current.parent < 0 {
		return false
	}
	parent := c.fp.currentRecord(current.parent)
	if parent.id != layer.ID || parent.clipRadii.IsZero() {
		return false
	}
	current.rect = old.rect
	current.setInheritance(c.fp.currentRecord)
	return current.inh == old.inh
}

func (c *Context) reuseTranslatedPaint(n *node, l *paint.List, r geom.Rect, over, inputChanged bool) bool {
	if c.inFullLayoutFrame || c.scrollPaint == nil || c.scrollPaint.current < 0 ||
		c.runner.noScrollLayers || c.paintXfOn || n.scroll != nil || n.xf != nil || n.paintClipped != nil ||
		inputChanged || c.paintVisualChanged(n) {
		return false
	}
	if deps := c.paintDeps[n]; deps != nil && deps.clock {
		return false
	}
	registered := scrollPaintRegistered(n, over, l.RoundShapeBounds)
	if registered {
		c.verifyTranslationInvariant(n, l, r, over)
	}
	coverage := c.runner.scrollPaint.coverage
	if !registered && coverage == nil {
		return false
	}
	// fpOpen has replaced the node's retained index with the current record.
	index, _ := c.currentPaintIndex(n, false)
	current := c.fp.currentRecord(index)
	if current.priorIndex < 0 {
		return false
	}
	old := c.fp.previousRecord(current.priorIndex)
	layer := &c.scrollPaint.layers[c.scrollPaint.current]
	prev, ok := c.runner.scrollPaint.previous[layer.ID]
	if !ok || old.culled || old.self || old.paintEffects || !c.sameScrollInheritance(old, current, layer) || old.opacity != current.opacity ||
		old.clips != current.clips || old.clipRadii != current.clipRadii || old.rect.Size() != r.Size() {
		return false
	}
	delta := layer.Offset.Sub(prev.Offset)
	if delta.X != 0 && verticalScrollPaint(n) {
		// Table glyph origins round their absolute horizontal position.
		return false
	}
	if delta == (geom.Point{}) || old.rect.Min().Add(delta) != r.Min() ||
		l.RoundShapeBounds && !stablePaintRounding(n, old.rect, r, delta) {
		return false
	}
	lo, hi := old.a0, old.a1
	if over {
		lo, hi = old.b0, old.b1
		if old.clips {
			lo++
		}
		if old.opacity > 0 {
			hi--
		}
	} else {
		if old.opacity > 0 {
			lo++
		}
		if old.clips {
			hi--
		}
	}
	if coverage != nil && lo < hi {
		coverage.record(n, over, registered)
	}
	if !registered {
		return false
	}
	var shift scrollPaintTranslation
	for _, op := range c.fp.prevOps[lo:hi] {
		l.Add(shift.command(op, delta.X, delta.Y))
	}
	return true
}

// Rounded Box geometry is snapped in absolute coordinates. A half-pixel
// tie crossing zero can round differently even after an integer move.
func stablePaintRounding(n *node, old, next geom.Rect, delta geom.Point) bool {
	round := func(x float32) float32 { return float32(math.Round(float64(x))) }
	if delta.X != round(delta.X) || delta.Y != round(delta.Y) {
		return false
	}
	if box := n.boxWidget; box != nil && (!n.radii.IsZero() || len(box.shadows) != 0) {
		return round(old.X)+delta.X == round(next.X) &&
			round(old.Right())+delta.X == round(next.Right()) &&
			round(old.Y)+delta.Y == round(next.Y) &&
			round(old.Bottom())+delta.Y == round(next.Bottom())
	}
	return true
}

// selectRenderLayers separates paint reuse from renderer retention. A nested
// viewport spanning its ancestor's width shares the same vertical clipping
// boundary as it scrolls through the ancestor (for example a sticky Table's
// tbody). Retaining both causes repeated container insertion and removal.
// The kind-aware backends use the ordinary list for that combination. CPU
// also cannot copy overlapping scroll layers independently in its main image.
func (r *Runner) selectRenderLayers() {
	layers := r.scrollPaint.frame.layers
	renderer, ok := r.renderer.(paint.LayerRenderer)
	if !ok || !renderer.SupportsLayers() {
		return
	}
	kinds, perKind := r.renderer.(paint.LayerKindRenderer)
	rebaser, canRebase := r.renderer.(interface{ SupportsRebasedScrollLayers() bool })
	rebased := canRebase && rebaser.SupportsRebasedScrollLayers()
	for i := range layers {
		layer := &layers[i]
		layer.output = layer.eligible && (!perKind || kinds.SupportsLayerKind(layer.kind))
		// The materialized content moved to a different coordinate origin.
		// Pixel-copy renderers need flat output until two consecutive windows
		// share an origin. A replanning renderer can keep its container.
		if layer.kind == paint.LayerScroll && !rebased && r.scrollPaint.previous[layer.ID].windowBase != layer.windowBase {
			layer.output = false
		}
	}
	if !perKind {
		return
	}
	for i := range layers {
		a := &layers[i]
		if !a.output {
			continue
		}
		for j := i + 1; j < len(layers); j++ {
			b := &layers[j]
			if !b.output {
				continue
			}
			nested := !a.animation && !b.animation && a.begin < b.begin && b.end <= a.end &&
				a.Viewport.X == b.Viewport.X && a.Viewport.W == b.Viewport.W &&
				!a.Viewport.Intersect(b.Viewport).Empty()
			if nested || r.cpu != nil && !a.Viewport.Intersect(b.Viewport).Empty() {
				if !a.animation {
					a.output = false
				}
				if !b.animation {
					b.output = false
				}
			}
		}
	}
	if r.cpu != nil {
		for i := range layers {
			layer := &layers[i]
			if !layer.output || layer.kind != paint.LayerScroll {
				continue
			}
			view, frame := layer.Viewport, r.c.size
			// A large shallow viewport may cost more to partition and copy
			// than to repaint, especially when rows are already virtualized.
			if view.W*view.H >= frame.W*frame.H/3 && layer.content.H <= 2*view.H {
				layer.output = false
			}
		}
	}
	if policy, ok := r.renderer.(interface{ MinScrollLayerDeviceArea() float32 }); ok {
		minArea := policy.MinScrollLayerDeviceArea()
		for i := range layers {
			layer := &layers[i]
			if !layer.output || layer.kind != paint.LayerScroll {
				continue
			}
			view := layer.Viewport
			layer.output = view.W*r.renderScale*view.H*r.renderScale >= minArea
		}
	}
}

func (r *Runner) damageScrollLayers() {
	s, c := &r.scrollPaint, r.c
	s.compositeDamage = s.compositeDamage[:0]
	if r.noScrollLayers {
		return
	}
	var state fpState
	r.selectRenderLayers()
	var visible map[ID]struct{}
	for _, old := range s.previous {
		if old.output {
			visible = make(map[ID]struct{}, len(s.previous))
			break
		}
	}
	commands := c.paintCommands(r.list.Ops)
	for i := range s.frame.layers {
		layer := &s.frame.layers[i]
		if !layer.output {
			continue
		}
		old, seen := s.previous[layer.ID]
		rebased := old.windowBase != layer.windowBase
		if visible != nil {
			visible[layer.ID] = struct{}{}
		}
		if !seen || !old.output || rebased || old.Viewport != layer.Viewport || old.radii != layer.radii || old.Offset != layer.Offset || old.clear != layer.clear || old.opacity != layer.opacity {
			s.compositeDamage = append(s.compositeDamage, old.Viewport, layer.Viewport)
		}
		if layer.animation {
			continue
		}
		view := layer.Viewport.Offset(-layer.Offset.X, -layer.Offset.Y)
		oldView := old.Viewport.Offset(-old.Offset.X, -old.Offset.Y)
		common := view.Intersect(oldView)
		if !seen || !old.output || rebased || old.clear != layer.clear || r.layoutFull || c.fullPaint {
			layer.Damage = append(layer.Damage, view)
			common = geom.Rect{}
		}
		if seen && old.output && !old.animation && !rebased && old.ink != nil && !r.layoutFull && !c.fullPaint && !c.seedPaint &&
			c.fp.frameFlags&damageUnbounded == 0 &&
			old.Viewport == layer.Viewport && old.Offset == layer.Offset &&
			old.radii == layer.radii && old.clear == layer.clear && old.opacity == layer.opacity &&
			retainedLayerRecords(c.fp.recordRanges, &old, layer) {
			// The entire layer has identical records, inheritance and geometry.
			// Its previous ink map is immutable and already in local coordinates.
			layer.ink = old.ink
			continue
		}
		layer.ink = make(map[ID]scrollLayerInk, layer.last-layer.first)
		for at := layer.first; at < layer.last; at++ {
			rec := c.fp.currentRecord(int32(at))
			// A direct child's texture does not contain the viewport mask.
			// Hash this copy without the screen-relative corner position.
			if !layer.radii.IsZero() && rec.parent >= 0 && c.fp.currentRecord(rec.parent).id == layer.ID && !rec.xfOn {
				rec.inh = 0
				rec.hashed = false
			}
			state.unbounded = false
			state.hashNode(&rec, commands)
			if state.unbounded {
				layer.Damage = append(layer.Damage, view)
				common = geom.Rect{}
			}
			ink := scrollLayerInk{
				bounds: rec.vis.Offset(-layer.Offset.X, -layer.Offset.Y).Intersect(view),
				origin: rec.org.Sub(layer.Offset),
				sum:    rec.sum,
			}
			before, existed := old.ink[rec.id]
			layer.ink[rec.id] = ink
			if existed && before.sum == ink.sum && before.origin == ink.origin &&
				before.bounds.Intersect(common) == ink.bounds.Intersect(common) {
				continue
			}
			addLayerDamage(layer, before.bounds.Intersect(common))
			addLayerDamage(layer, ink.bounds.Intersect(common))
		}
		for id, before := range old.ink {
			if _, kept := layer.ink[id]; !kept {
				addLayerDamage(layer, before.bounds.Intersect(common))
			}
		}
	}
	if visible != nil {
		for id, old := range s.previous {
			if _, stillVisible := visible[id]; old.output && !stillVisible {
				s.compositeDamage = append(s.compositeDamage, old.Viewport)
			}
		}
	}
}

func retainedLayerRecords(ranges []matchedPaintRecords, old, layer *scrollLayer) bool {
	for _, span := range ranges {
		if span.next.lo <= layer.first && span.next.hi >= layer.last &&
			span.old.lo+layer.first-span.next.lo == old.first &&
			span.old.lo+layer.last-span.next.lo == old.last {
			return true
		}
	}
	return false
}

func addLayerDamage(layer *scrollLayer, dirty geom.Rect) {
	if !dirty.Empty() {
		layer.Damage = append(layer.Damage, dirty)
	}
}

func (r *Runner) publishScrollLayers() {
	s := &r.scrollPaint
	s.published = nil
	clear(s.active)
	s.active = s.active[:0]
	if r.noScrollLayers {
		clear(s.previous)
		clear(s.list.Ops)
		s.list.Ops = s.list.Ops[:0]
		return
	}
	for i := range s.frame.layers {
		layer := &s.frame.layers[i]
		if !layer.eligible {
			continue
		}
		view := layer.Viewport.Offset(-layer.Offset.X, -layer.Offset.Y)
		prev, ok := s.previous[layer.ID]
		if layer.animation {
			layer.Exposed = nil
		} else if !ok || r.layoutFull || r.c.fullPaint || layer.output && prev.windowBase != layer.windowBase || prev.Viewport.Size() != layer.Viewport.Size() {
			layer.Exposed = []geom.Rect{view}
		} else {
			layer.Exposed = appendExposed(layer.Exposed, view,
				prev.Viewport.Offset(-prev.Offset.X, -prev.Offset.Y))
		}
		s.active = append(s.active, layer.scrollLayerInfo)
	}
	if s.previous == nil && len(s.active) != 0 {
		s.previous = make(map[ID]scrollLayer, len(s.active))
	}
	clear(s.previous)
	hasOutput := false
	for _, layer := range s.frame.layers {
		if layer.eligible {
			s.previous[layer.ID] = layer
			hasOutput = hasOutput || layer.output
		}
	}
	if !hasOutput {
		clear(s.list.Ops)
		s.list.Ops = s.list.Ops[:0]
		return
	}

	clear(s.list.Ops)
	list := s.list.Ops[:0]
	ops := r.list.Ops
	next := 0
	var appendRange func(int, int, geom.Point)
	appendRange = func(begin, end int, offset geom.Point) {
		var shift scrollPaintTranslation
		wrapped := false
		for begin < end {
			for next < len(s.frame.layers) && !s.frame.layers[next].output {
				next++
			}
			if next < len(s.frame.layers) {
				layer := &s.frame.layers[next]
				if layer.begin == begin && layer.end <= end {
					next++
					list = append(list, paint.PushLayer{
						ID:       uint64(layer.ID),
						Kind:     layer.kind,
						Viewport: layer.Viewport.Offset(-offset.X, -offset.Y),
						Offset:   layer.Offset.Sub(offset),
						Opacity:  layer.opacity,
						Content:  layer.content,
						Clear:    layer.clear,
					})
					origin := layer.Offset
					if layer.animation {
						origin = geom.Point{}
					}
					appendRange(layer.bodyBegin, layer.bodyEnd, origin)
					// An empty marker states that the layer producer tracks content changes.
					list = append(list, paint.Damage{})
					for _, dirty := range layer.Damage {
						list = append(list, paint.Damage{Rect: dirty})
					}
					list = append(list, paint.PopLayer{})
					begin = layer.end
					continue
				}
			}
			op := ops[begin]
			if offset != (geom.Point{}) {
				local := shift.command(op, -offset.X, -offset.Y)
				if xf, ok := op.(paint.PushTransform); ok && shift.localDepth == 1 {
					moved := local.(paint.PushTransform).M
					if math.Float32bits(moved.E+offset.X) != math.Float32bits(xf.M.E) ||
						math.Float32bits(moved.F+offset.Y) != math.Float32bits(xf.M.F) {
						// A large scroll origin can erase fractional bits of the
						// outer transform. Keep it intact under a separate rebase.
						// Flattening cancels the rebase before composing the matrix.
						list = append(list, paint.PushTransform{M: geom.Translate(-offset.X, -offset.Y)})
						local, wrapped = xf, true
					}
				}
				op = local
			}
			list = append(list, op)
			if wrapped && shift.localDepth == 0 {
				list = append(list, paint.Pop{})
				wrapped = false
			}
			begin++
		}
	}
	appendRange(0, len(ops), geom.Point{})
	s.list = r.list
	s.list.Ops = list
	s.published = &s.list
}

func appendExposed(dst []geom.Rect, view, previous geom.Rect) []geom.Rect {
	same := view.Intersect(previous)
	if same.Empty() {
		return append(dst, view)
	}
	for _, strip := range [...]geom.Rect{
		geom.R(view.X, view.Y, view.W, same.Y-view.Y),
		geom.R(view.X, same.Bottom(), view.W, view.Bottom()-same.Bottom()),
		geom.R(view.X, same.Y, same.X-view.X, same.H),
		geom.R(same.Right(), same.Y, view.Right()-same.Right(), same.H),
	} {
		if !strip.Empty() {
			dst = append(dst, strip)
		}
	}
	return dst
}

// Icons and check marks carry their own local geometry. Move the outer
// transform once and leave its operands in that coordinate space.
type scrollPaintTranslation struct {
	localDepth int
}

func (s *scrollPaintTranslation) command(op paint.Op, dx, dy float32) paint.Op {
	if s.localDepth != 0 {
		switch op.(type) {
		case paint.PushClip, paint.PushTransform, paint.PushOpacity:
			s.localDepth++
		case paint.Pop:
			s.localDepth--
		}
		return op
	}
	if xf, ok := op.(paint.PushTransform); ok {
		s.localDepth = 1
		xf.M.E += dx
		xf.M.F += dy
		return xf
	}
	return paintstate.TranslateOp(op, dx, dy).(paint.Op)
}
