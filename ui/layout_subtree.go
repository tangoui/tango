package ui

import (
	"slices"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/flexbox"
)

type layoutAfter struct {
	owner *node
	apply func()
}

func (c *Context) runLayoutUpdates() {
	for _, update := range c.layoutUpdates {
		update()
	}
}

// afterLayout places solved boxes on the owning layer before it paints.
func (c *Context) afterLayout(owner *node, apply func()) {
	hook := layoutAfter{owner, apply}
	c.layoutAfters = append(c.layoutAfters, hook)
	c.record(logEntry{apply: func(c *Context) {
		c.layoutAfters = append(c.layoutAfters, hook)
	}})
}

func (c *Context) runAfterLayout(root *node) {
	if len(c.layoutAfters) == 0 {
		return
	}
	// Outer hooks can place or resize a subtree containing other hooks.
	type placement struct {
		hook  layoutAfter
		depth int
	}
	var stack [8]placement
	placements := stack[:0]
	for _, hook := range c.layoutAfters {
		depth := 0
		n := hook.owner
		for n != root && n != nil {
			depth++
			n = n.parent
		}
		if n == root {
			placements = append(placements, placement{hook, depth})
		}
	}
	slices.SortStableFunc(placements, func(a, b placement) int { return a.depth - b.depth })
	for _, placement := range placements {
		hook := placement.hook
		c.withEnv(hook.owner.env, hook.apply)
	}
}

type layoutSubtree struct {
	root *node
	tree *flexbox.Node
}

func cloneLayoutTree(n *flexbox.Node) *flexbox.Node {
	copy := &flexbox.Node{Style: n.Style, Measure: n.Measure, DirectMeasure: n.DirectMeasure, Ref: n.Ref}
	if len(n.Children) != 0 {
		copy.Children = make([]*flexbox.Node, len(n.Children))
		for i, child := range n.Children {
			copy.Children[i] = cloneLayoutTree(child)
		}
	}
	return copy
}

// A measured subtree has a separate layout cache. The rendered nodes retain
// their own geometry and can subsequently be arranged in their overlay.
func (c *Context) measureSubtree(host, root *node, w, h float32, fw, fh bool) geom.Size {
	if c.checkingLayoutShadow() {
		return flexbox.SolveAt(cloneLayoutTree(&root.ln), w, h, fw, fh)
	}
	if c.layoutSubtrees == nil {
		c.layoutSubtrees = make(map[*node]*layoutSubtree)
	}
	cache := c.layoutSubtrees[host]
	if cache == nil || cache.root != root {
		cache = &layoutSubtree{root: root, tree: cloneLayoutTree(&root.ln)}
		c.layoutSubtrees[host] = cache
	}
	return flexbox.SolveAtIncremental(cache.tree, w, h, fw, fh)
}

func (c *Context) syncLayoutSubtrees() {
	for host, cache := range c.layoutSubtrees {
		if host.ln.Parent() == nil || !host.ln.Measured() {
			delete(c.layoutSubtrees, host)
			continue
		}
		if self, descendants := cache.root.ln.Dirty(); self || descendants {
			cache.tree = cloneLayoutTree(&cache.root.ln)
			host.ln.MarkDirty()
		}
	}
}

func (c *Context) placeLayoutRect(n *node, rect geom.Rect) {
	c.layoutBoxNode(n).Rect = rect
}

func (c *Context) solveLayoutBox(n *node, w, h float32) {
	flexbox.Solve(c.layoutBoxNode(n), w, h)
}

func (c *Context) solveLayoutBoxAt(n *node, w, h float32, fw, fh bool) geom.Size {
	return flexbox.SolveAt(c.layoutBoxNode(n), w, h, fw, fh)
}

func (c *Context) fullFrameLayout() bool {
	return c.checkingLayoutShadow() || c.runner != nil && c.runner.layoutFull
}

func (c *Context) solveFrameBox(n *node, w, h float32) bool {
	ln := c.layoutBoxNode(n)
	if c.fullFrameLayout() {
		flexbox.Solve(ln, w, h)
		return true
	}
	return flexbox.SolveIncremental(ln, w, h)
}

func (c *Context) solveFrameBoxAt(n *node, w, h float32, fw, fh bool) geom.Size {
	ln := c.layoutBoxNode(n)
	if c.fullFrameLayout() {
		return flexbox.SolveAt(ln, w, h, fw, fh)
	}
	return flexbox.SolveAtIncremental(ln, w, h, fw, fh)
}

// layoutAbsoluteRect uses the same ancestor arithmetic as paintNode.
func (c *Context) layoutAbsoluteRect(n *node) geom.Rect {
	rect := c.layoutBoxNode(n).Rect
	if p := n.parent; p != nil {
		parent := c.layoutAbsoluteRect(p)
		if s := p.scroll; s != nil {
			sx, sy := s.shift(parent.Size(), c.layoutBoxNode(p).Content)
			parent.X, parent.Y = parent.X-sx, parent.Y-sy
		}
		rect.X, rect.Y = rect.X+parent.X, rect.Y+parent.Y
	}
	return rect
}
