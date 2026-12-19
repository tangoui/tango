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

type paintGeometry struct {
	rect, clip geom.Rect
	transform  geom.Affine
	opacity    float32
	layer      int
	valid      bool
}

type paintNodeDeps struct {
	observer *reactive.Observer
	sources  map[any]struct{}
	visual   map[nodeRead]paintVisualRead
	input    inputReads
	clock    bool
}

type paintVisualRead struct {
	value   bool
	subtree *node
}

func init() {
	paintstate.Transformed = func(context any) bool { return context.(*Context).paintXfOn }
}

func (c *Context) paintTransform() geom.Affine {
	if c.paintXfOn {
		return c.paintXf
	}
	return geom.Affine{A: 1, D: 1}
}

func (c *Context) markPaintDirty(n *node) {
	if n != nil && !n.paintDirty {
		n.paintDirty = true
		c.paintMarked = append(c.paintMarked, n)
	}
}

func (c *Context) beginPaintFrame(clockChanged bool) {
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
	if key, ok := n.paintKey.(paintKeyFunc); ok {
		if n.env != nil && n.env != c.env {
			prev, th := c.enterEnv(n.env)
			n.paintKey = key()
			c.leaveEnv(prev, th)
		} else {
			n.paintKey = key()
		}
	}
	if touch.rebuilt && (n.paintKey == nil || !reactiveEqual(touch.paintKey, n.paintKey) || touch.paintEnv != n.env) {
		c.markPaintDirty(n)
	}
}

func (c *Context) updatePaintGeometry(n *node, rect, clip geom.Rect, layer int) {
	g := paintGeometry{rect, clip, c.paintTransform(), c.paintOpacity, layer, true}
	if g != n.paintGeometry {
		c.markPaintDirty(n)
		n.paintGeometry = g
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
	for read, previous := range d.visual {
		if c.paintVisualValue(read, previous.subtree) != previous.value {
			c.markPaintDirty(n)
		}
	}
	clear(d.visual)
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

func (c *Context) paintVisualValue(read nodeRead, subtree *node) bool {
	if subtree == nil {
		return c.nodeState(read.kind, read.id)
	}
	if read.kind == nodePointerInHoveredParent {
		return c.nodeState(nodePointerBounds, read.id) && !subtree.disabled && c.hovered(subtree.id)
	}
	value := (read.kind == nodeFocusWithin || c.focusVisible) && findFocused(subtree, c.focus) != nil
	return value || read.kind == nodeHoverOrFocusVisibleWithin && !subtree.disabled && c.hovered(read.id)
}

func (c *Context) recordPaintVisual(kind visualRead, id ID, value bool, subtree *node) {
	d := c.depsForPaint(c.painting)
	if d.visual == nil {
		d.visual = make(map[nodeRead]paintVisualRead)
	}
	d.visual[nodeRead{id, kind}] = paintVisualRead{value, subtree}
}

func (c *Context) runPaint(n *node, list *paint.List, r, vis geom.Rect) {
	c.beginNodePaint(n)
	c.painting = n
	if n.paint != nil {
		n.paint(list, r)
	}
	if n.paintClipped != nil {
		n.paintClipped(list, r, vis)
	}
	c.painting = nil
}

func (c *Context) runPaintOver(n *node, list *paint.List, r geom.Rect) {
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
