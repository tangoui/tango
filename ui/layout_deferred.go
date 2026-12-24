package ui

import (
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/flexbox"
	"github.com/tangoui/tango/ui/layout"
)

type deferredLayoutState struct {
	nodes    map[ID]*node
	queries  []deferredLayoutQuery
	resolved map[ID]geom.Rect
}
type deferredLayoutQuery struct {
	id    ID
	node  *node
	scope *rscope
}

// DeferLayoutChild is called by the solver after choosing the row border box.
func (n *node) DeferLayoutChild(child *flexbox.Node) bool {
	return n.env != nil && n.env.c != nil && n.env.c.deferScrollRow(n, child)
}

func (c *Context) deferredLayoutAllowed() bool {
	return !c.checkingLayoutShadow() && !c.a11yOn && !c.animating && !c.transitioning &&
		len(c.overlays) == 0 && len(c.layoutUpdates) == 0 && len(c.layoutAfters) == 0
}

func (c *Context) deferScrollRow(parent *node, child *flexbox.Node) bool {
	if !c.deferredLayoutAllowed() || !deferredScrollAncestors(parent) {
		return false
	}
	sc := parent.parent
	row, ok := child.Ref.(*node)
	if !ok || row.layoutRequired || child.Height <= 0 || child.Rect.W <= 0 ||
		child.Rect.H <= 0 || child.Grow != 0 || child.Dir != layout.Row || child.Absolute ||
		child.Measure != nil || child.ScrollX || child.ScrollY {
		return false
	}
	top := float32(sc.scroll.off.Y-sc.scroll.base.Y) - parent.ln.Rect.Y
	margin := child.Rect.H
	if child.Rect.Y < top+sc.ln.Rect.H+margin && child.Rect.Bottom() > top-margin {
		return false
	}
	return deferredPlainTree(row)
}

func deferredScrollContainer(parent *node) bool {
	if parent == nil || parent.ln.Dir != layout.Column || len(parent.kids) < flexbox.MinDeferredChildren || parent.scroll != nil || parent.ln.Wrap {
		return false
	}
	sc := parent.parent
	return sc != nil && sc.scroll != nil && sc.scroll.plain && sc.ln.ScrollY && !sc.ln.ScrollX
}

// The row's border box is clipped by a single plain vertical scroll.
func deferredScrollAncestors(parent *node) bool {
	if !deferredScrollContainer(parent) || parent.parent.ln.Rect.H <= 0 {
		return false
	}
	sc := parent.parent
	for ancestor := parent; ancestor != nil; ancestor = ancestor.parent {
		if ancestor.xf != nil || ancestor.paintOffset() != nil || ancestor.keepFocus ||
			ancestor.opacity != 0 || ancestor.ln.RTL || (ancestor != sc && ancestor.scroll != nil) {
			return false
		}
	}
	return true
}

func deferredPlainTree(n *node) bool {
	if n.xf != nil || n.paintOffset() != nil || n.scroll != nil || n.hit || n.focus ||
		n.keepFocus || n.over != nil || n.paintClipped != nil || n.ln.Absolute || n.opacity != 0 ||
		n.ln.ScrollX || n.ln.ScrollY {
		return false
	}
	if n.labelWidget != nil && n.labelWidget.n == n && n.ln.Measure != nil {
		if len(n.kids) != 0 || !appendOnlyPainter(n.paint, labelPaintCode) {
			return false
		}
	} else if n.boxWidget == nil || n.ln.Measure != nil || !appendOnlyPainter(n.paint, boxPaintCode) {
		return false
	}
	for _, k := range n.kids {
		if !deferredPlainTree(k) {
			return false
		}
	}
	return true
}

func (c *Context) indexDeferredRects(root *node) {
	root.layoutDeferredRoot = true
	if c.deferredLayout.nodes == nil {
		c.deferredLayout.nodes = make(map[ID]*node)
	}
	var walk func(*node)
	walk = func(n *node) {
		c.deferredLayout.nodes[n.id] = n
		for _, k := range n.kids {
			walk(k)
		}
	}
	for _, child := range root.kids {
		walk(child)
	}
}

func deferredRow(n *node) *node {
	for p := n.parent; p != nil; p = p.parent {
		if p.layoutDeferredRoot {
			return p
		}
	}
	return nil
}

func (c *Context) deferredRect(id ID) (geom.Rect, bool, bool) {
	s := &c.deferredLayout
	if rect, ok := s.resolved[id]; ok {
		if c.running {
			c.rs.usesState = true
		}
		return rect, true, true
	}
	n := s.nodes[id]
	if n == nil {
		return geom.Rect{}, false, false
	}
	if c.running {
		c.rs.usesState = true
		for _, q := range s.queries {
			if q.id == id && q.scope == c.rs {
				return geom.Rect{}, false, true
			}
		}
		s.queries = append(s.queries, deferredLayoutQuery{id, n, c.rs})
		return geom.Rect{}, false, true
	}
	if n.rs == nil || n.rs.disposed || n.rs.nextNodes[id] != n {
		delete(s.nodes, id)
		return geom.Rect{}, false, true
	}
	row := deferredRow(n)
	if row == nil {
		delete(s.nodes, id)
		return geom.Rect{}, false, false
	}
	row.ln.RealizeDeferred()
	rect := n.ln.Rect
	for p := n.parent; p != nil; p = p.parent {
		if p == row {
			return rect.Offset(p.abs.X, p.abs.Y), true, true
		}
		rect = rect.Offset(p.ln.Rect.X, p.ln.Rect.Y)
	}
	return geom.Rect{}, false, true
}

func (c *Context) resolveDeferredQueries() bool {
	s := &c.deferredLayout
	changed := false
	for _, q := range s.queries {
		n := q.node
		if n.rs == nil || n.rs.disposed || n.rs.nextNodes[q.id] != n {
			continue
		}
		row := deferredRow(n)
		if row == nil || q.scope.disposed {
			continue
		}
		row.layoutRequired = true
		row.ln.RealizeDeferred()
		c.notePaintBranch(row)
		if s.resolved == nil {
			s.resolved = make(map[ID]geom.Rect)
		}
		s.resolved[q.id] = c.layoutAbsoluteRect(n)
		q.scope.obs.MarkDirty()
		changed = true
	}
	clear(s.queries)
	s.queries = s.queries[:0]
	return changed
}

// Removed build nodes can outlive their scope through the deferred index.
// Only remove entries still owned by that scope, since folding can move nodes
// to the parent scope during the same build.
func (c *Context) retireDeferredNodes(scope *rscope, nodes map[ID]*node) {
	if len(c.deferredLayout.nodes) == 0 {
		return
	}
	for id, n := range nodes {
		if n.rs == scope && c.deferredLayout.nodes[id] == n {
			delete(c.deferredLayout.nodes, id)
		}
	}
}

// A newly mounted overlay or layout hook may need an offscreen anchor even if
// an otherwise unchanged scroll subtree was not visited by the incremental
// solver. Realize those pending rows before recording the frame.
func (c *Context) realizeUnsafeDeferredRows() {
	if c.deferredLayoutAllowed() {
		return
	}
	for _, n := range c.deferredLayout.nodes {
		row := deferredRow(n)
		if row != nil {
			row.ln.RealizeDeferred()
			c.notePaintBranch(row)
		}
	}
}
