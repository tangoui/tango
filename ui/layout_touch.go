package ui

import "github.com/tangoui/tango/ui/internal/flexbox"

type layoutTouch struct {
	style    flexbox.Style
	env      *env
	key      any
	measured bool
	rebuilt  bool
}

func (c *Context) touchLayout(n *node) *layoutTouch {
	index, ok := c.layoutTouched[n]
	if !ok {
		if c.layoutTouched == nil {
			c.layoutTouched = make(map[*node]int)
		}
		index = len(c.layoutTouchInputs)
		c.layoutTouched[n] = index
		c.layoutTouchInputs = append(c.layoutTouchInputs, layoutTouch{})
	}
	return &c.layoutTouchInputs[index]
}

func (c *Context) linkTouched() {
	var children map[*node][]*flexbox.Node
	var moved map[*flexbox.Node]*flexbox.Node
	for n := range c.layoutTouched {
		c.collectLayoutChildren(n, &children, &moved)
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
		if len(c.layoutMeasures) != 0 {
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
	c.retireOverlayMeasurements()
	for n, index := range c.layoutTouched {
		touch := c.layoutTouchInputs[index]
		if touch.rebuilt {
			style := n.ln.Style
			n.ln.Style = touch.style
			n.ln.SetStyle(style)
		}
		c.prepareMeasure(n, touch)
	}
	clear(c.layoutTouched)
	clear(c.layoutTouchInputs)
	c.layoutTouchInputs = c.layoutTouchInputs[:0]
}

func (c *Context) collectLayoutChildren(n *node, children *map[*node][]*flexbox.Node, moved *map[*flexbox.Node]*flexbox.Node) {
	same := len(n.kids) == len(n.ln.Children)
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
