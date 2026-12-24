package ui

import "github.com/tangoui/tango/ui/internal/flexbox"

// Stable node index for retained immediate-mode rebuilds. IDs are already the
// widget identity contract; reusing by ID preserves interaction geometry while
// each build still resets the per-build widget fields.
func (c *Context) beginNodeReuse() {
	s := c.rs
	if s.nodes == nil {
		s.nodes = map[ID]*node{}
		s.nextNodes = map[ID]*node{}
		return
	}
	clear(s.nodes)
	s.nodes, s.nextNodes = s.nextNodes, s.nodes
}
func (c *Context) finishNodeReuse() {}
func (c *Context) takeNode(id ID) *node {
	s := c.rs
	if n := s.nodes[id]; n != nil {
		delete(s.nodes, id)
		s.nextNodes[id] = n
		return n
	}
	// A nested closure may have folded through multiple enclosing closures.
	// Its old nodes then belong to the first ancestor that survived that build.
	for child := s; child.closure && child.parent != nil; child = child.parent {
		parent := child.parent
		if n := parent.nodes[id]; n != nil {
			delete(parent.nodes, id)
			s.nextNodes[id] = n
			return n
		}
	}
	n := c.allocNode()
	s.nextNodes[id] = n
	return n
}
func (c *Context) resetNode(n *node) {
	if n.bindings != nil {
		c.retirePropertyBindings(n)
	}
	touch := c.touchLayout(n)
	if !touch.rebuilt {
		touch.rebuilt = true
		touch.paintKey, touch.paintEnv = n.paintKey, n.env
		if !c.inFullLayoutFrame && n.layoutLinked {
			c.layoutTouchStyles = append(c.layoutTouchStyles, n.ln.Style)
			touch.styleIndex = len(c.layoutTouchStyles)
		}
		if !c.inFullLayoutFrame || len(c.layoutMeasures) != 0 {
			touch.env, touch.key, touch.measured = n.env, n.measureKey, n.ln.Measure != nil
		}
	}
	ln := n.ln
	ln.Style, ln.Measure = flexbox.Style{}, nil
	clear(n.slots)
	*n = node{
		ln: ln, layoutLinked: n.layoutLinked, layoutTouchIndex: n.layoutTouchIndex,
		layoutDeferredRoot: n.layoutDeferredRoot, layoutRequired: n.layoutRequired,
		slots:      n.slots[:0],
		paintDirty: n.paintDirty, paintGeometry: n.paintGeometry, retainedPaint: n.retainedPaint, paintBranch: n.paintBranch,
		boxWidget: n.boxWidget, labelWidget: n.labelWidget, measureWrapper: n.measureWrapper,
	}
}
