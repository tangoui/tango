package ui

import "github.com/tangoui/tango/ui/internal/flexbox"

type layoutTouch struct {
	node       *node
	styleIndex int
	env        *env
	key        any
	measured   bool
	rebuilt    bool
	paintKey   any
	paintEnv   *env
}

func (c *Context) touchLayout(n *node) *layoutTouch {
	if n.layoutTouchIndex == 0 {
		c.layoutTouchInputs = append(c.layoutTouchInputs, layoutTouch{node: n})
		n.layoutTouchIndex = len(c.layoutTouchInputs)
	}
	return &c.layoutTouchInputs[n.layoutTouchIndex-1]
}

func (c *Context) linkTouched() {
	if c.inFullLayoutFrame && len(c.layoutMeasures) == 0 && len(c.paintDeps) == 0 {
		// The solver will refresh parent links and memo generations. The
		// incremental path below also retires detached measurement observers.
		for i := range c.layoutTouchInputs {
			c.linkFullLayoutChildren(c.layoutTouchInputs[i].node)
		}
		c.finishLayoutTouches()
		return
	}
	var children map[*node][]*flexbox.Node
	var moved map[*flexbox.Node]*flexbox.Node
	for i := range c.layoutTouchInputs {
		c.collectLayoutChildren(c.layoutTouchInputs[i].node, &children, &moved)
	}

	// A retained child may move to a different host in the same build.
	// Detach all such children before installing any of the new lists.
	var detached map[*flexbox.Node]struct{}
	for _, old := range moved {
		if _, ok := detached[old]; ok {
			continue
		}
		if detached == nil {
			detached = make(map[*flexbox.Node]struct{})
		}
		detached[old] = struct{}{}
		kept := make([]*flexbox.Node, 0, len(old.Children))
		for _, child := range old.Children {
			if moved[child] != old {
				kept = append(kept, child)
			}
		}
		old.SetChildren(kept)
	}
	var removed []*flexbox.Node
	for n, kids := range children {
		old := n.ln.Children
		n.ln.SetChildren(kids)
		if len(c.layoutMeasures) != 0 || len(c.paintDeps) != 0 || len(c.paintObservers) != 0 {
			for _, child := range old {
				if child.Parent() == nil {
					removed = append(removed, child)
				}
			}
		}
	}
	for _, child := range removed {
		if child.Parent() == nil {
			c.retireLayoutMeasurements(child)
		}
	}
	c.finishLayoutTouches()
}

func (c *Context) finishLayoutTouches() {
	c.retireOverlayMeasurements()
	for i := range c.layoutTouchInputs {
		touch := c.layoutTouchInputs[i]
		n := touch.node
		if touch.styleIndex != 0 && !c.inFullLayoutFrame {
			n.ln.InvalidateStyleChange(&c.layoutTouchStyles[touch.styleIndex-1])
		}
		c.notePaintBranch(n)
		c.prepareMeasure(n, touch)
		c.preparePaint(n, touch)
		n.layoutTouchIndex = 0
	}
	clear(c.layoutTouchInputs)
	c.layoutTouchInputs = c.layoutTouchInputs[:0]
	c.layoutTouchStyles = c.layoutTouchStyles[:0]
}

func (c *Context) linkFullLayoutChildren(n *node) {
	old := n.ln.Children
	kids := old[:0]
	for _, child := range n.kids {
		kids = append(kids, &child.ln)
		if !child.layoutLinked {
			c.touchLayout(child)
			c.linkFullLayoutChildren(child)
		}
	}
	if len(kids) < len(old) {
		clear(old[len(kids):])
	}
	n.ln.Children = kids
	n.layoutLinked = true
}

func (c *Context) collectLayoutChildren(n *node, children *map[*node][]*flexbox.Node, moved *map[*flexbox.Node]*flexbox.Node) {
	same := len(n.kids) == len(n.ln.Children)
	if same {
		for i, child := range n.kids {
			if n.ln.Children[i] != &child.ln || !child.layoutLinked {
				same = false
				break
			}
		}
		if same {
			n.layoutLinked = true
			return
		}
	}
	same = len(n.kids) == len(n.ln.Children)
	for i, child := range n.kids {
		same = same && n.ln.Children[i] == &child.ln
		if old := child.ln.Parent(); old != nil && old != &n.ln {
			if *moved == nil {
				*moved = make(map[*flexbox.Node]*flexbox.Node)
			}
			(*moved)[&child.ln] = old
		}
		// Some widgets assemble small private parts without Context.add.
		if !child.layoutLinked {
			c.touchLayout(child)
			c.collectLayoutChildren(child, children, moved)
		}
	}
	n.layoutLinked = true
	if same {
		return
	}
	kids := make([]*flexbox.Node, len(n.kids))
	for i, child := range n.kids {
		kids[i] = &child.ln
	}
	if *children == nil {
		*children = make(map[*node][]*flexbox.Node)
	}
	(*children)[n] = kids
}
