package ui

import (
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
)

// Resizing a frameless window from its edges. A window without its system
// title bar keeps no native resize border outside macOS, so the page
// resizes it: presses within ResizeBorder of an edge go to the window
// manager instead of the widgets there, which also lose their hover and
// cursor to the resize arrows. Like all pointer handling it follows the
// window frame as of the latest frame.

// edgeState is the edge resizing of the current frame.
type edgeState struct {
	resizer WindowResizer // nil while the edges do not resize the window
	hot     string        // the edge under the pointer ("" for none)
}

// updateEdges reads whether the window resizes from its edges now: a
// frame that can resize, says so, and is neither maximized nor full
// screen (the window manager ignores resizes then).
func (c *Context) updateEdges() {
	c.edges.resizer = nil
	f := c.windowFrame()
	if f == nil {
		return
	}
	r, ok := f.(WindowResizer)
	if info := f.FrameInfo(); ok && info.ResizeEdges && info.State == WindowNormal {
		c.edges.resizer = r
	}
}

// edgeAt returns the edge whose band contains p, or "". A press already
// in progress (a drag) keeps the pointer: its widget stays hot.
func (c *Context) edgeAt(p geom.Point) string {
	if c.edges.resizer == nil || c.active != 0 {
		return ""
	}
	w, h := c.size.W, c.size.H
	var v, hz string
	switch {
	case p.Y < ResizeBorder:
		v = "n"
	case p.Y >= h-ResizeBorder:
		v = "s"
	}
	switch {
	case p.X < ResizeBorder:
		hz = "w"
	case p.X >= w-ResizeBorder:
		hz = "e"
	}
	return v + hz
}

// edgeBands returns the bands along the window's edges that resize it,
// in logical pixels, or nil.
func (c *Context) edgeBands() []geom.Rect {
	if c.edges.resizer == nil {
		return nil
	}
	w, h := c.size.W, c.size.H
	return []geom.Rect{
		{W: w, H: ResizeBorder},
		{Y: h - ResizeBorder, W: w, H: ResizeBorder},
		{W: ResizeBorder, H: h},
		{X: w - ResizeBorder, W: ResizeBorder, H: h},
	}
}

// edgeCursor is the pointer shape over the band of edge.
func edgeCursor(edge string) input.Cursor {
	switch edge {
	case "n", "s":
		return input.CursorResizeNS
	case "e", "w":
		return input.CursorResizeEW
	case "nw", "se":
		return input.CursorResizeNWSE
	}
	return input.CursorResizeNESW // "ne", "sw"
}
