package ui

import (
	"math/bits"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
)

type inputReads uint16

const (
	readKeys inputReads = 1 << iota
	readText
	readEscape
	readPointers
	readPointerPos
	readScroll
	readFocus
	readHot
	readActive
	readSize
	readScale
	readSafeArea
	readKeyboard
	readWindowFocus
	inputReadCount = iota
)

func (c *Context) focusID() ID {
	c.readInput(readFocus)
	return c.focus
}

func (c *Context) hotID() ID {
	c.readInput(readHot)
	return c.hot
}

func (c *Context) activeID() ID {
	c.readInput(readActive)
	return c.active
}

func (c *Context) pointerPos() geom.Point {
	c.readInput(readPointerPos)
	return c.pointer
}

func (c *Context) isFocusVisible() bool {
	c.readInput(readFocus)
	return c.focusVisible
}

func (c *Context) nodeInteraction(n *node) (hovered, pressed, focused, focusVisible bool) {
	// Input routing already dirties the node's owner. Track the shared
	// interaction state when a caller is querying a node in another scope.
	if n.rs != nil && n.rs != c.rs {
		c.readInput(readFocus | readHot | readActive | readPointerPos)
	}
	focused = c.focus == n.id
	return c.hovered(n.id), c.active == n.id && c.hot == n.id, focused, focused && c.focusVisible
}

func (c *Context) readInput(read inputReads) {
	if c.recording == nil {
		return
	}
	for pending := read &^ c.rs.inputReads; pending != 0; pending &= pending - 1 {
		i := bits.TrailingZeros16(uint16(pending))
		if c.inputReaders[i] == nil {
			c.inputReaders[i] = make(map[*rscope]struct{})
		}
		c.inputReaders[i][c.rs] = struct{}{}
	}
	c.rs.inputReads |= read
}

func (c *Context) clearInputReads(s *rscope) {
	for pending := s.inputReads; pending != 0; pending &= pending - 1 {
		delete(c.inputReaders[bits.TrailingZeros16(uint16(pending))], s)
	}
	s.inputReads = 0
}

func (c *Context) dirtyReaders(read inputReads) bool {
	marked := false
	for pending := read; pending != 0; pending &= pending - 1 {
		for s := range c.inputReaders[bits.TrailingZeros16(uint16(pending))] {
			s.obs.MarkDirty()
			marked = true
		}
	}
	return marked
}

func (c *Context) dirtyOwners(ids ...ID) bool {
	marked := false
	for _, id := range ids {
		if s := c.owner[id]; s != nil {
			s.obs.MarkDirty()
			marked = true
		}
	}
	return marked
}

func (c *Context) hasChildScopes() bool { return len(c.rootScope.kids) > 0 }

func (c *Context) focusFromPointer(id ID) {
	if !c.hasChildScopes() {
		c.SetFocus(id)
		return
	}
	c.changeFocus(id)
}

func (c *Context) changeFocus(id ID) bool {
	if c.focus == id {
		return false
	}
	c.dirtyOwners(c.focus, id)
	c.focus = id
	c.dirtyReaders(readFocus)
	return true
}

func (c *Context) setFocusVisible(visible bool) {
	if c.focusVisible != visible {
		c.focusVisible = visible
		c.dirtyOwners(c.focus)
		c.dirtyReaders(readFocus)
	}
}

type eventTargets struct {
	hot, active, focus ID
	focusVisible       bool
}

func (r *Runner) dirtyForEvent(e input.Event, old eventTargets) {
	c := r.c
	if old.hot != c.hot {
		c.dirtyOwners(old.hot, c.hot)
		c.dirtyReaders(readHot)
	}
	if old.focus != c.focus || old.focusVisible != c.focusVisible {
		c.dirtyOwners(old.focus, c.focus)
		c.dirtyReaders(readFocus)
	}
	if old.active != c.active {
		c.dirtyReaders(readActive)
	}
	switch event := e.(type) {
	case input.Pointer:
		if event.Kind == input.Move || event.Kind == input.Leave {
			c.dirtyOwners(old.active, c.active)
			c.dirtyReaders(readPointerPos)
		} else {
			c.dirtyOwners(c.hot, old.active, c.active)
			c.dirtyReaders(readPointers | readPointerPos)
		}
	case input.KeyEvent:
		c.dirtyOwners(c.focus)
		c.dirtyReaders(readKeys)
		if event.Key == input.KeyEscape {
			c.dirtyReaders(readEscape)
		}
	case input.TextInput, input.Composition, input.TextEdit, input.SelectionChange:
		c.dirtyOwners(c.focus)
		c.dirtyReaders(readText)
	case input.Scroll:
		c.dirtyReaders(readScroll | readPointerPos)
	case input.WindowFocus:
		if old.active != c.active {
			c.dirtyOwners(old.active, c.active)
			c.dirtyReaders(readPointers)
		}
	}
}
