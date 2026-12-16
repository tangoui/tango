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
	readPointerMods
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

type visualRead uint8

const (
	nodeHover visualRead = iota
	nodePress
	nodeFocus
	nodeFocusVisible
	visualReadCount
)

type nodeRead struct {
	id   ID
	kind visualRead
}

type visualReaders struct {
	scopes map[*rscope]struct{}
	value  bool
}

func (c *Context) nodeState(kind visualRead, id ID) bool {
	switch kind {
	case nodeHover:
		return c.hovered(id)
	case nodePress:
		return c.active == id && c.hot == id
	case nodeFocus:
		return c.focus == id
	default:
		return c.focus == id && c.focusVisible
	}
}

func (c *Context) readNodeState(kind visualRead, id ID, value bool) {
	if c.recording == nil && !c.renderingGlobals {
		return
	}
	nodes := c.nodeReaders[kind]
	if nodes == nil {
		nodes = make(map[ID]*visualReaders)
		c.nodeReaders[kind] = nodes
	}
	readers := nodes[id]
	if readers == nil {
		readers = &visualReaders{scopes: make(map[*rscope]struct{}), value: value}
		nodes[id] = readers
	}
	if _, exists := readers.scopes[c.rs]; !exists {
		readers.scopes[c.rs] = struct{}{}
		c.rs.nodeReads = append(c.rs.nodeReads, nodeRead{id, kind})
	}
}

func (c *Context) clearNodeReads(s *rscope) {
	for _, read := range s.nodeReads {
		nodes := c.nodeReaders[read.kind]
		readers := nodes[read.id]
		delete(readers.scopes, s)
		if len(readers.scopes) == 0 {
			delete(nodes, read.id)
		}
	}
	s.nodeReads = s.nodeReads[:0]
}

func (c *Context) dirtyNodeReaders(kind visualRead, id ID, readers *visualReaders) bool {
	value := c.nodeState(kind, id)
	if value == readers.value {
		return false
	}
	readers.value = value
	for s := range readers.scopes {
		s.obs.MarkDirty()
	}
	return true
}

func (c *Context) dirtyHoverReaders() (marked bool) {
	for id, readers := range c.nodeReaders[nodeHover] {
		marked = c.dirtyNodeReaders(nodeHover, id, readers) || marked
	}
	return marked
}

func (c *Context) dirtyVisualNodes(kind visualRead, a, b ID) (marked bool) {
	nodes := c.nodeReaders[kind]
	if readers := nodes[a]; readers != nil {
		marked = c.dirtyNodeReaders(kind, a, readers)
	}
	if readers := nodes[b]; b != a && readers != nil {
		marked = c.dirtyNodeReaders(kind, b, readers) || marked
	}
	return marked
}

func (c *Context) readInput(read inputReads) {
	if c.recording == nil && !c.renderingGlobals {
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
	old := c.focus
	c.focus = id
	c.dirtyVisualNodes(nodeFocus, old, id)
	c.dirtyVisualNodes(nodeFocusVisible, old, id)
	c.dirtyReaders(readFocus)
	return true
}

func (c *Context) setFocusVisible(visible bool) {
	if c.focusVisible != visible {
		c.focusVisible = visible
		c.dirtyVisualNodes(nodeFocusVisible, c.focus, c.focus)
		c.dirtyReaders(readFocus)
	}
}

type eventTargets struct {
	hot, active, focus ID
	focusVisible       bool
	mods               input.Modifiers
}

func (r *Runner) dirtyForEvent(e input.Event, old eventTargets) {
	c := r.c
	if old.mods != c.pointerMods {
		c.dirtyReaders(readPointerMods)
	}
	if old.hot != c.hot {
		c.dirtyReaders(readHot)
	}
	if old.focus != c.focus || old.focusVisible != c.focusVisible {
		c.dirtyVisualNodes(nodeFocus, old.focus, c.focus)
		c.dirtyVisualNodes(nodeFocusVisible, old.focus, c.focus)
		c.dirtyReaders(readFocus)
	}
	if old.active != c.active {
		c.dirtyReaders(readActive)
	}
	if old.active != c.active || old.hot != c.hot {
		c.dirtyVisualNodes(nodePress, old.active, c.active)
	}
	switch event := e.(type) {
	case input.Pointer:
		c.dirtyHoverReaders()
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
