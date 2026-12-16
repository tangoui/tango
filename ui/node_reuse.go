package ui

// Stable node index for retained immediate-mode rebuilds. IDs are already the
// widget identity contract; reusing by ID preserves interaction geometry while
// each frame still resets all per-frame fields and child links.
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
	if s.closure {
		if n := s.parent.nodes[id]; n != nil {
			delete(s.parent.nodes, id)
			s.nextNodes[id] = n
			return n
		}
	}
	n := c.allocNode()
	s.nextNodes[id] = n
	return n
}
func resetNode(n *node) {
	box, label := n.boxWidget, n.labelWidget
	*n = node{boxWidget: box, labelWidget: label}
}
