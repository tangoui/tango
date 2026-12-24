package ui

import (
	"math"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/paintstate"
	"github.com/tangoui/tango/ui/internal/reactive"
	"github.com/tangoui/tango/ui/paint"
)

// paintKeyFunc captures a fluent widget's final paint settings after build.
type paintKeyFunc func() any

func (key paintKeyFunc) paintInputs() any { return key() }

type paintKeySource interface {
	paintInputs() any
}

type paintGeometry struct {
	rect, clip geom.Rect
	transform  geom.Affine
	opacity    float32
	layer      int
	valid      bool
}

// Only nodes visited by paint need this state. The allocation blocks contain
// scalar data, so retaining a node cannot keep its neighbors alive through
// the block.
type nodePaintState struct {
	geometry paintGeometry
	index    retainedPaintIndex
}

func (c *Context) nodePaintState(n *node) *nodePaintState {
	if n.paintState == nil {
		if len(c.paintStateFree) == 0 {
			size := min(32, max(4, 2*cap(c.paintStateFree)))
			c.paintStateFree = make([]nodePaintState, size)
		}
		last := len(c.paintStateFree) - 1
		n.paintState = &c.paintStateFree[last]
		c.paintStateFree = c.paintStateFree[:last]
	}
	return n.paintState
}

func (n *node) paintGeometry() paintGeometry {
	if n.paintState != nil {
		return n.paintState.geometry
	}
	return paintGeometry{}
}

func (n *node) retainedPaint() retainedPaintIndex {
	if n.paintState != nil {
		return n.paintState.index
	}
	return retainedPaintIndex{}
}

func (g paintGeometry) equal(other paintGeometry) bool {
	return g.valid == other.valid && g.layer == other.layer &&
		paintRectBits(g.rect) == paintRectBits(other.rect) && paintRectBits(g.clip) == paintRectBits(other.clip) &&
		paintAffineBits(g.transform) == paintAffineBits(other.transform) &&
		paintFloat(g.opacity) == paintFloat(other.opacity)
}

func paintRectBits(r geom.Rect) [4]uint32 {
	return [4]uint32{paintFloat(r.X), paintFloat(r.Y), paintFloat(r.W), paintFloat(r.H)}
}

func paintAffineBits(x geom.Affine) [6]uint32 {
	return [6]uint32{paintFloat(x.A), paintFloat(x.B), paintFloat(x.C), paintFloat(x.D), paintFloat(x.E), paintFloat(x.F)}
}

type paintNodeDeps struct {
	observer *reactive.Observer
	sources  map[any]struct{}
	visual   map[nodeRead]paintVisualRead
	input    inputReads
	state    paintInputState
	clock    bool
	effect   bool
}

// Other inputs describe frame events and consumption, so their painters
// still run on every frame.
const paintStateReads = visualInputReads | readWindowFocus

// readPaintOption records the input that also drives the list's active row.
// Some list painters resolve the hovered option just before painting rows.
func (c *Context) readPaintOption() {
	c.readInput(readHot | readPointerPos)
}

type paintVisualRead struct {
	value   bool
	subtree *node
}

func init() {
	paintstate.Transformed = func(context any) bool { return context.(*Context).paintXfOn }
	initScrollCoverage()
}

func (c *Context) paintTransform() geom.Affine {
	if c.paintXfOn {
		return c.paintXf
	}
	return geom.Affine{A: 1, D: 1}
}

func (c *Context) markPaintDirty(n *node) {
	if !c.fullPaint && !c.inFullLayoutFrame && n != nil && !n.paintDirty {
		n.paintDirty = true
		c.notePaintBranch(n)
		c.paintMarked = append(c.paintMarked, n)
	}
}

func (c *Context) beginPaintFrame(clockChanged bool) {
	c.paintEpoch++
	c.paintSubtrees.tailDirty = false
	c.paintSubtrees.scrollTailDirty = false
	for _, n := range c.paintMarked {
		n.paintDirty = false
	}
	clear(c.paintMarked)
	c.paintMarked = c.paintMarked[:0]
	if clockChanged {
		for n := range c.paintClock {
			c.markPaintDirty(n)
		}
	}
}

func (c *Context) preparePaint(n *node, touch layoutTouch) {
	if c.fullPaint {
		return
	}
	changed := c.resolvePaintKey(n)
	if !c.inFullLayoutFrame && touch.rebuilt && (changed || n.paintKey == nil || !reactiveEqual(touch.paintKey, n.paintKey) || touch.paintEnv != n.env) {
		c.markPaintDirty(n)
	}
}

func (c *Context) resolvePaintKey(n *node) bool {
	if _, ok := n.paintKey.(retainedLabelKey); ok {
		label := n.labelWidget
		var inputs labelPaintKey
		var valid bool
		if n.env != nil && n.env != c.env {
			prev, th := c.enterEnv(n.env)
			inputs, valid = label.labelPaintInputs()
			c.leaveEnv(prev, th)
		} else {
			inputs, valid = label.labelPaintInputs()
		}
		if !valid {
			n.paintKey = nil
			label.paintMemo = labelPaintKey{}
			return true
		}
		changed := inputs != label.paintMemo
		label.paintMemo = inputs
		return changed
	}
	if key, ok := n.paintKey.(paintKeySource); ok {
		if n.env != nil && n.env != c.env {
			prev, th := c.enterEnv(n.env)
			n.paintKey = key.paintInputs()
			c.leaveEnv(prev, th)
		} else {
			n.paintKey = key.paintInputs()
		}
	}
	return false
}

func (c *Context) updatePaintGeometry(n *node, rect, clip geom.Rect, layer int) {
	g := paintGeometry{rect, clip, c.paintTransform(), c.paintOpacity, layer, true}
	if c.inFullLayoutFrame {
		c.nodePaintState(n).geometry = g
		return
	}
	if !g.equal(n.paintGeometry()) {
		c.markPaintDirty(n)
		c.nodePaintState(n).geometry = g
	}
}

func (c *Context) depsForPaint(n *node) *paintNodeDeps {
	d := c.paintDeps[n]
	if d == nil {
		if c.paintDeps == nil {
			c.paintDeps = make(map[*node]*paintNodeDeps)
		}
		d = new(paintNodeDeps)
		c.paintDeps[n] = d
	}
	return d
}

func (c *Context) beginNodePaint(n *node) {
	d := c.paintDeps[n]
	if d == nil {
		return
	}
	if !c.fullPaint && c.paintVisualChanged(n) {
		c.markPaintDirty(n)
	}
	clear(d.visual)
	d.effect = false
	d.input = 0
	if d.clock {
		delete(c.paintClock, n)
		d.clock = false
	}
	if d.observer != nil {
		clear(d.sources)
		c.paintResetting = true
		d.observer.Run()
		c.paintResetting = false
	}
}

func (c *Context) paintVisualChanged(n *node) bool {
	if d := c.paintDeps[n]; d != nil {
		if d.state.changed(c, d.input) {
			return true
		}
		for read, prev := range d.visual {
			if c.paintVisualValue(read, prev.subtree) != prev.value {
				return true
			}
		}
	}
	return false
}

func (c *Context) notePaintEffect() {
	if c.painting != nil {
		c.depsForPaint(c.painting).effect = true
	}
}

func (c *Context) paintVisualValue(read nodeRead, subtree *node) bool {
	if subtree == nil {
		return c.nodeStateValue(read.kind, read.id)
	}
	if read.kind == nodePointerInHoveredParent {
		return c.nodeStateValue(nodePointerBounds, read.id) && !subtree.disabled && c.hoveredValue(subtree.id)
	}
	value := (read.kind == nodeFocusWithin || c.focusVisible) && findFocused(subtree, c.focus) != nil
	return value || read.kind == nodeHoverOrFocusVisibleWithin && !subtree.disabled && c.hoveredValue(read.id)
}

func (c *Context) recordPaintVisual(kind visualRead, id ID, value bool, subtree *node) {
	d := c.depsForPaint(c.painting)
	if d.visual == nil {
		d.visual = make(map[nodeRead]paintVisualRead)
	}
	d.visual[nodeRead{id, kind}] = paintVisualRead{value, subtree}
}

func (c *Context) runPaint(n *node, list *paint.List, r, vis geom.Rect) {
	if c.shadowPainter(n, list, r, vis, false) {
		return
	}
	if c.paintSubtrees.omitted != 0 && n.paintKey == nil && (n.paintClipped != nil || n.labelPainter() != nil || !appendOnlyPainter(n.paint, boxPaintCode)) {
		c.materializePaintPrefix(list)
	}
	c.beginNodePaint(n)
	c.painting = n
	n.paintSelf(list, r)
	if n.paintClipped != nil {
		n.paintClipped(list, r, vis)
	}
	c.painting = nil
	if c.scrollPaint != nil && c.scrollPaint.current >= 0 && c.runner.scrollPaint.coverage != nil {
		c.recordAnimatingPainter(n, list.RoundShapeBounds)
	}
}

func (c *Context) runPaintOver(n *node, list *paint.List, r geom.Rect) {
	if c.shadowPainter(n, list, r, geom.Rect{}, true) {
		return
	}
	if c.paintSubtrees.omitted != 0 && n.paintKey == nil && !appendOnlyPainter(n.over, scrollPaintCode) {
		c.materializePaintPrefix(list)
	}
	c.painting = n
	n.over(list, r)
	c.painting = nil
}

func readPaintSignal[T any](c *Context, source any, read func(*reactive.Graph) T) T {
	n := c.painting
	if n == nil {
		return readLayoutSignal(c, source, read)
	}
	// Computeds collect their own dependencies while evaluating.
	c.painting = nil
	defer func() { c.painting = n }()
	d := c.depsForPaint(n)
	if d.observer == nil {
		if c.paintObservers == nil {
			c.paintObservers = make(map[*reactive.Observer]bool)
		}
		d.sources = make(map[any]struct{})
		d.observer = c.graph.NewObserver(0, func() {
			if !c.paintResetting {
				c.markPaintDirty(n)
			}
		})
		c.paintObservers[d.observer] = true
	}
	if _, seen := d.sources[source]; seen {
		return read(c.graph)
	}
	var value T
	d.observer.TrackMore(func() { value = read(c.graph) })
	d.sources[source] = struct{}{}
	return value
}

func (c *Context) retirePaintDeps(n *node) {
	if d := c.paintDeps[n]; d != nil {
		if d.observer != nil {
			d.observer.Dispose()
			delete(c.paintObservers, d.observer)
		}
		delete(c.paintClock, n)
		delete(c.paintDeps, n)
	}
}

func (c *Context) readPaintClock() {
	n := c.painting
	d := c.depsForPaint(n)
	if !d.clock {
		d.clock = true
		if c.paintClock == nil {
			c.paintClock = make(map[*node]struct{})
		}
		c.paintClock[n] = struct{}{}
	}
}

func paintFloat(x float32) uint32 { return math.Float32bits(x) }
