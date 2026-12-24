package ui

import (
	"maps"
	"slices"
	"sort"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
)

type scrollRows struct {
	pass  uint64
	valid bool
	rects map[ID]geom.Rect
}

type scrollRowView struct {
	rows   *scrollRows
	origin geom.Point
}

func scrollRowRect(views []scrollRowView, id ID) (geom.Rect, bool) {
	for _, view := range views {
		if rect, ok := view.rows.rects[id]; ok {
			return rect.Offset(view.origin.X, view.origin.Y), true
		}
	}
	return geom.Rect{}, false
}

// scrollPaintRows finds the visible part of a plain vertical list of
// non-interactive leaf boxes. The index also supplies rectangles for
// queries about offscreen boxes between builds.
func (c *Context) scrollPaintRows(n *node, layer int, origin geom.Point, clip geom.Rect) []*node {
	if layer < 0 || !n.scroll.plain || n.ln.Dir != layout.Column || n.ln.ScrollX ||
		len(n.kids) < 128 || c.a11yOn || c.keepFocusIn != 0 ||
		len(c.layoutAfters) != 0 || len(c.layoutUpdates) != 0 {
		return n.kids
	}
	index := n.scroll.paintRows
	if index == nil || index.pass != c.pass || c.paintSubtrees.rootArranged {
		index = indexScrollRows(n.kids, c.pass)
		n.scroll.paintRows = index
	}
	if !index.valid {
		return n.kids
	}
	c.nextScrollRows = append(c.nextScrollRows, scrollRowView{rows: index, origin: origin})
	y0, y1 := clip.Y, clip.Bottom()
	start := sort.Search(len(n.kids), func(i int) bool {
		rect := n.kids[i].ln.Rect
		return (rect.Y+origin.Y)+rect.H > y0
	})
	end := start + sort.Search(len(n.kids)-start, func(i int) bool { return n.kids[i+start].ln.Rect.Y+origin.Y >= y1 })
	return n.kids[start:end]
}

func indexScrollRows(children []*node, pass uint64) *scrollRows {
	index := &scrollRows{pass: pass}
	var bottom float32
	for i, n := range children {
		rect := n.ln.Rect
		if n.kind != "div" || n.label != "" || len(n.kids) != 0 || n.hit || n.keepFocus || n.xf != nil ||
			n.paintOffset() != nil || n.ln.Absolute || n.scroll != nil || rect.H <= 0 || i > 0 && rect.Y < bottom {
			return index
		}
		bottom = rect.Bottom()
	}
	index.rects = make(map[ID]geom.Rect, len(children))
	for _, n := range children {
		index.rects[n.id] = n.ln.Rect
	}
	index.valid = true
	return index
}

func (c *Context) oldPaintRect(id ID) geom.Rect {
	rect, _ := c.RectOf(id)
	return rect
}

func (c *Context) nextPaintRect(id ID) (geom.Rect, bool) {
	if rect, ok := scrollRowRect(c.nextScrollRows, id); ok {
		return rect, true
	}
	rect, ok := c.nextRects[id]
	return rect, ok
}

func (c *Context) nextPaintRectValue(id ID) geom.Rect {
	rect, _ := c.nextPaintRect(id)
	return rect
}

func sameScrollRowViews(a, b []scrollRowView) bool {
	return slices.EqualFunc(a, b, func(a, b scrollRowView) bool {
		return a.origin == b.origin && (a.rows == b.rows || maps.Equal(a.rows.rects, b.rows.rects))
	})
}
