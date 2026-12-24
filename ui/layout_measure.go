package ui

import (
	"github.com/tangoui/tango/ui/internal/flexbox"
	"github.com/tangoui/tango/ui/internal/reactive"
)

// layoutMeasureKey reads the final settings of a fluent widget after build.
type layoutMeasureKey func() any

func (key layoutMeasureKey) layoutKey() any { return key() }

type layoutKeySource interface {
	layoutKey() any
}

type layoutMeasureDeps struct {
	observer *reactive.Observer
	sources  map[any]struct{}
}

func (c *Context) prepareMeasure(n *node, old layoutTouch) {
	changed := false
	if _, ok := n.measureKey.(retainedLabelKey); ok {
		label := n.labelWidget
		var inputs labelMeasureKey
		if n.env != nil && n.env != c.env {
			prev, th := c.enterEnv(n.env)
			inputs = label.measureInputs()
			c.leaveEnv(prev, th)
		} else {
			inputs = label.measureInputs()
		}
		changed = inputs != label.measureMemo
		label.measureMemo = inputs
	} else if key, ok := n.measureKey.(layoutKeySource); ok {
		if n.env != nil && n.env != c.env {
			prev, th := c.enterEnv(n.env)
			n.measureKey = key.layoutKey()
			c.leaveEnv(prev, th)
		} else {
			n.measureKey = key.layoutKey()
		}
	}
	measured := n.ln.Measured()
	if old.rebuilt && (measured || old.measured) &&
		(measured != old.measured || n.env != old.env || changed || n.measureKey == nil || old.key != n.measureKey) {
		if len(c.layoutMeasures) != 0 {
			c.disposeLayoutMeasurement(n)
		}
		if !c.inFullLayoutFrame {
			resized := true
			if n.labelPainter() != nil && old.measured && measured && old.env == n.env {
				c.withEnv(n.env, func() { resized = n.ln.MeasuredSizeChanged() })
			}
			if resized {
				n.ln.MarkDirty()
			}
		}
	}
	if n.ln.Measure != nil {
		c.wrapNodeMeasure(n)
	}
}

func (c *Context) wrapNodeMeasure(n *node) {
	if n.env != nil {
		wrapMeasure(n)
		return
	}
	// Private parts created without add measured in the root environment.
	n.env = c.rootEnvPtr()
	wrapMeasure(n)
	n.env = nil
}

func readLayoutSignal[T any](c *Context, source any, read func(*reactive.Graph) T) T {
	n := c.measuring
	if n == nil || c.checkingLayoutShadow() {
		return read(c.graph)
	}
	// Reads inside a computed are its dependencies.
	c.measuring = nil
	defer func() { c.measuring = n }()
	deps := c.layoutMeasures[n]
	if deps == nil {
		if c.layoutMeasures == nil {
			c.layoutMeasures = make(map[*node]*layoutMeasureDeps)
			c.layoutMeasureNodes = make(map[*reactive.Observer]bool)
		}
		deps = &layoutMeasureDeps{sources: make(map[any]struct{})}
		deps.observer = c.graph.NewObserver(0, func() {
			clear(deps.sources)
			c.notePaintBranch(n)
			n.ln.MarkDirty()
			if c.runner != nil && !c.paintFrameBegun {
				// The next frame advances the paint epoch before solving.
				// Carry the invalidation into its traversal as well.
				c.markLayoutDirty(n)
			}
		})
		c.layoutMeasures[n] = deps
		c.layoutMeasureNodes[deps.observer] = true
	}
	if _, tracked := deps.sources[source]; tracked {
		return read(c.graph)
	}
	var value T
	deps.observer.TrackMore(func() { value = read(c.graph) })
	deps.sources[source] = struct{}{}
	return value
}

func (c *Context) disposeLayoutMeasurement(n *node) {
	if deps := c.layoutMeasures[n]; deps != nil {
		deps.observer.Dispose()
		delete(c.layoutMeasureNodes, deps.observer)
		delete(c.layoutMeasures, n)
	}
}

func (c *Context) retireLayoutMeasurements(n *flexbox.Node) {
	if len(c.layoutMeasures) == 0 && len(c.paintDeps) == 0 && len(c.paintObservers) == 0 {
		return
	}
	if ref, ok := n.Ref.(*node); ok {
		c.disposeLayoutMeasurement(ref)
		c.retirePaintDeps(ref)
		c.retirePropertyBindings(ref)
	}
	for _, child := range n.Children {
		c.retireLayoutMeasurements(child)
	}
}

// Overlays are independent roots. Retire measurement observers when their
// root leaves the frame, even if no normal parent had a child removed.
func (c *Context) retireOverlayMeasurements() {
	for _, n := range c.layoutOverlayRoots {
		mounted := false
		for _, o := range c.overlays {
			if o.root == n {
				mounted = true
				break
			}
		}
		if !mounted {
			c.retireLayoutMeasurements(&n.ln)
		}
	}
	clear(c.layoutOverlayRoots)
	c.layoutOverlayRoots = c.layoutOverlayRoots[:0]
	for _, o := range c.overlays {
		c.layoutOverlayRoots = append(c.layoutOverlayRoots, o.root)
	}
}

// markLayoutDirty enqueues a measurement change from events or a worker.
// The layout tree is only mutated on the next UI frame.
func (c *Context) markLayoutDirty(n *node) {
	r := c.runner
	if r == nil {
		n.ln.MarkDirty()
		return
	}
	r.layoutDirtyMu.Lock()
	if !r.closed.Load() {
		r.layoutDirty = append(r.layoutDirty, n)
	}
	r.layoutDirtyMu.Unlock()
	r.wakeSignals()
}

func (r *Runner) flushLayoutDirty() {
	r.layoutDirtyMu.Lock()
	for _, n := range r.layoutDirty {
		r.c.notePaintBranch(n)
		n.ln.MarkDirty()
	}
	clear(r.layoutDirty)
	r.layoutDirty = r.layoutDirty[:0]
	r.layoutDirtyMu.Unlock()
}

// measuredChild retains private leaf nodes with IDs derived from a widget.
func (c *Context) measuredChild(parent *node, id ID) *node {
	var n *node
	for _, child := range parent.ln.Children {
		if prior, ok := child.Ref.(*node); ok && prior.id == id {
			n = prior
			c.resetNode(n)
			break
		}
	}
	if n == nil {
		n = c.allocNode()
	}
	n.id, n.parent, n.disabled = id, parent, parent.disabled
	n.ln.Ref = n
	parent.kids = append(parent.kids, n)
	c.touchLayout(n)
	return n
}
