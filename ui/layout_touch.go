package ui

import "github.com/tangoui/tango/ui/internal/flexbox"

type layoutTouch struct {
	style   flexbox.Style
	rebuilt bool
}

func (c *Context) touchLayout(n *node) {
	if c.layoutTouched == nil {
		c.layoutTouched = make(map[*node]layoutTouch)
	}
	if _, ok := c.layoutTouched[n]; !ok {
		c.layoutTouched[n] = layoutTouch{}
	}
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
	for n, kids := range children {
		n.ln.SetChildren(kids)
	}
	for n, touch := range c.layoutTouched {
		if touch.rebuilt {
			style := n.ln.Style
			n.ln.Style = touch.style
			n.ln.SetStyle(style)
		}
		wrapMeasure(n)
	}
	clear(c.layoutTouched)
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
