package ui

import (
	"math/bits"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
)

type paintInputState struct {
	focus, hot, active                  ID
	pointer                             geom.Point
	mods                                input.Modifiers
	topLayer                            int
	pointerIn, focusVisible, winBlurred bool
}

func (c *Context) trackPaintInput(read inputReads) {
	d := c.depsForPaint(c.painting)
	d.input |= read
	if read&paintStateReads != 0 {
		d.state = paintInputState{
			focus: c.focus, hot: c.hot, active: c.active,
			pointer: c.pointer, mods: c.pointerMods, topLayer: c.topLayer,
			pointerIn: c.pointerIn, focusVisible: c.focusVisible, winBlurred: c.winBlurred,
		}
	}
}

func (s paintInputState) changed(c *Context, reads inputReads) bool {
	return reads&readFocus != 0 && s.focus != c.focus ||
		reads&readHot != 0 && s.hot != c.hot ||
		reads&readActive != 0 && s.active != c.active ||
		reads&readPointerPos != 0 && (s.pointer != c.pointer || s.pointerIn != c.pointerIn || s.topLayer != c.topLayer) ||
		reads&readPointerMods != 0 && s.mods != c.pointerMods ||
		reads&readFocusRing != 0 && s.focusVisible != c.focusVisible ||
		reads&readWindowFocus != 0 && s.winBlurred != c.winBlurred
}

type inputReads uint32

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
	readFocusRing
	readPointerEvents
	readTouch
	readCapture
	readWheel
	inputReadCount = iota
)

func (c *Context) focusID() ID {
	c.readInput(readFocus)
	return c.focus
}

func (c *Context) focusedOn(id ID) bool {
	focused := c.focus == id
	c.readNodeState(nodeFocus, id, focused)
	return focused
}

func (c *Context) visibleFocusOn(id ID) bool {
	visible := c.focus == id && c.focusVisible
	c.readNodeState(nodeFocusVisible, id, visible)
	return visible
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

func (c *Context) pointerSnapshot() geom.Point {
	if c.painting != nil {
		c.readInput(readPointerPos)
	}
	return c.pointer
}

func (c *Context) isFocusVisible() bool {
	c.readInput(readFocusRing)
	return c.focusVisible
}

type visualRead uint8

const (
	nodeHover visualRead = iota
	nodePointerBounds
	nodePress
	nodeFocus
	nodeFocusVisible
	nodeFocusWithin
	nodeFocusVisibleWithin
	nodeHoverOrFocusVisibleWithin
	nodePointerInHoveredParent
	nodePointerStructure
	nodeFocusStructure
	nodeScrollbar
	visualReadCount
)

type nodeRead struct {
	id   ID
	kind visualRead
}

const visualInputTrace = 1 << 16
const visualInputReads = readPointerPos | readFocus | readHot | readActive | readPointerMods | readFocusRing

type visualReaders struct {
	first   *rscope
	others  map[*rscope]struct{} // allocated only for a shared read
	value   bool
	subtree *node
	changed func() bool
}

func (c *Context) nodeState(kind visualRead, id ID) bool {
	value := c.nodeStateValue(kind, id)
	if c.painting != nil {
		c.recordPaintVisual(kind, id, value, nil)
	}
	return value
}

func (c *Context) nodeStateValue(kind visualRead, id ID) bool {
	switch kind {
	case nodeHover:
		return c.hoveredValue(id)
	case nodeScrollbar:
		bar, onBar := c.scrollbarAt(c.pointer)
		return c.pointerIn && onBar && bar == id
	case nodePointerBounds:
		r, ok := c.RectOf(id)
		return ok && c.pointerIn && r.Contains(c.pointer)
	case nodePress:
		return c.active == id && c.hot == id
	case nodeFocus:
		return c.focus == id
	default:
		return c.focus == id && c.focusVisible
	}
}

func (c *Context) readNodeState(kind visualRead, id ID, value bool) {
	c.readVisualState(kind, id, value, nil)
}

func (c *Context) watchVisual(kind visualRead, id ID, changed func() bool) {
	if c.recording == nil && !c.renderingGlobals {
		return
	}
	c.readNodeState(kind, id, false)
	nodes := c.nodeReaders[kind]
	readers := nodes[id]
	readers.changed = changed
	nodes[id] = readers
}

func (c *Context) watchPointer(id ID, changed func() bool) {
	c.watchVisual(nodePointerStructure, id, changed)
}

func (c *Context) readVisualState(kind visualRead, id ID, value bool, subtree *node) {
	if c.painting != nil {
		c.recordPaintVisual(kind, id, value, subtree)
		return
	}
	if c.recording == nil && !c.renderingGlobals {
		return
	}
	nodes := c.nodeReaders[kind]
	if nodes == nil {
		nodes = make(map[ID]visualReaders)
		c.nodeReaders[kind] = nodes
	}
	readers, exists := nodes[id]
	if !exists {
		readers.value = value
	}
	readers.subtree = subtree
	if trace := c.visualReadTrace; trace != nil {
		trace(c.rs, c.rs.runs, id, uint32(kind), false)
	}
	if _, shared := readers.others[c.rs]; readers.first != c.rs && !shared {
		if readers.first == nil {
			readers.first = c.rs
		} else {
			if readers.others == nil {
				readers.others = make(map[*rscope]struct{})
			}
			readers.others[c.rs] = struct{}{}
		}
		c.rs.nodeReads = append(c.rs.nodeReads, nodeRead{id, kind})
	}
	nodes[id] = readers
}

func (c *Context) clearNodeReads(s *rscope) {
	for _, read := range s.nodeReads {
		nodes := c.nodeReaders[read.kind]
		readers := nodes[read.id]
		if readers.first == s {
			readers.first = nil
		} else {
			delete(readers.others, s)
		}
		if readers.first == nil && len(readers.others) == 0 {
			delete(nodes, read.id)
		} else {
			nodes[read.id] = readers
		}
	}
	s.nodeReads = s.nodeReads[:0]
}

func (c *Context) dirtyNodeReaders(kind visualRead, id ID, readers visualReaders) bool {
	value := c.nodeState(kind, id)
	if kind == nodePointerStructure || kind == nodeFocusStructure {
		if !readers.changed() {
			return false
		}
		value = true
	} else if kind == nodePointerInHoveredParent {
		value = c.nodeState(nodePointerBounds, id) && !readers.subtree.disabled && c.hovered(readers.subtree.id)
	} else if readers.subtree != nil {
		value = (kind == nodeFocusWithin || c.focusVisible) && findFocused(readers.subtree, c.focus) != nil
		if kind == nodeHoverOrFocusVisibleWithin {
			value = value || !readers.subtree.disabled && c.hovered(id)
		}
	}
	if value == readers.value {
		return false
	}
	readers.value = value
	c.nodeReaders[kind][id] = readers
	mark := func(s *rscope) {
		if trace := c.visualReadTrace; trace != nil {
			trace(s, s.runs, id, uint32(kind), true)
		}
		s.obs.MarkDirty()
	}
	if readers.first != nil {
		mark(readers.first)
	}
	for s := range readers.others {
		mark(s)
	}
	return true
}

func (c *Context) dirtyFocusWithinReaders() (marked bool) {
	for _, kind := range []visualRead{nodeFocusWithin, nodeFocusVisibleWithin, nodeHoverOrFocusVisibleWithin, nodeFocusStructure} {
		for id, readers := range c.nodeReaders[kind] {
			marked = c.dirtyNodeReaders(kind, id, readers) || marked
		}
	}
	return marked
}

func (c *Context) dirtyHoverReaders() (marked bool) {
	for _, kind := range []visualRead{nodeHover, nodePointerBounds, nodeHoverOrFocusVisibleWithin, nodePointerInHoveredParent, nodePointerStructure} {
		for id, readers := range c.nodeReaders[kind] {
			marked = c.dirtyNodeReaders(kind, id, readers) || marked
		}
	}
	return marked
}

func (c *Context) dirtyVisualNodes(kind visualRead, a, b ID) (marked bool) {
	nodes := c.nodeReaders[kind]
	if readers, ok := nodes[a]; ok {
		marked = c.dirtyNodeReaders(kind, a, readers)
	}
	if readers, ok := nodes[b]; b != a && ok {
		marked = c.dirtyNodeReaders(kind, b, readers) || marked
	}
	return marked
}

func (c *Context) readInput(read inputReads) {
	if c.painting != nil {
		c.trackPaintInput(read)
		return
	}
	if c.recording == nil && !c.renderingGlobals {
		return
	}
	if trace := c.visualReadTrace; trace != nil {
		for pending := read & visualInputReads; pending != 0; pending &= pending - 1 {
			trace(c.rs, c.rs.runs, 0, visualInputTrace|uint32(pending&-pending), false)
		}
	}
	for pending := read &^ c.rs.inputReads; pending != 0; pending &= pending - 1 {
		i := bits.TrailingZeros32(uint32(pending))
		if c.inputReaders[i] == nil {
			c.inputReaders[i] = make(map[*rscope]struct{})
		}
		c.inputReaders[i][c.rs] = struct{}{}
	}
	c.rs.inputReads |= read
}

func (c *Context) clearInputReads(s *rscope) {
	for pending := s.inputReads; pending != 0; pending &= pending - 1 {
		delete(c.inputReaders[bits.TrailingZeros32(uint32(pending))], s)
	}
	s.inputReads = 0
}

func (c *Context) dirtyReaders(read inputReads) bool {
	marked := false
	for pending := read; pending != 0; pending &= pending - 1 {
		for s := range c.inputReaders[bits.TrailingZeros32(uint32(pending))] {
			if trace := c.visualReadTrace; trace != nil && pending&-pending&visualInputReads != 0 {
				trace(s, s.runs, 0, visualInputTrace|uint32(pending&-pending), true)
			}
			s.obs.MarkDirty()
			marked = true
		}
	}
	return marked
}

func (c *Context) dirtyOwners(ids ...ID) bool {
	marked := false
	for _, id := range ids {
		if id == 0 {
			continue
		}
		s := c.owner[id]
		if c.owner == nil {
			// The root-only tree already indexes its nodes. Rects also
			// includes overlay roots, which are built outside that index.
			_, painted := c.RectOf(id)
			if c.rootScope.nextNodes[id] != nil || painted || c.scrollTargetOf(id) != nil {
				s = c.rootScope
			}
		}
		if s != nil {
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
	c.dirtyFocusWithinReaders()
	c.dirtyReaders(readFocus)
	return true
}

func (c *Context) setFocusVisible(visible bool) {
	if c.focusVisible != visible {
		c.focusVisible = visible
		c.dirtyVisualNodes(nodeFocusVisible, c.focus, c.focus)
		c.dirtyFocusWithinReaders()
		c.dirtyReaders(readFocusRing)
	}
}

type eventTargets struct {
	hot, active, focus ID
	focusVisible       bool
	mods               input.Modifiers
	keys               int
	pointer            geom.Point
	pointerIn          bool
	captureLost        ID
	captureTaken       ID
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
		c.dirtyFocusWithinReaders()
		if old.focus != c.focus {
			c.dirtyReaders(readFocus)
		}
		if old.focusVisible != c.focusVisible {
			c.dirtyReaders(readFocusRing)
		}
	}
	if old.active != c.active {
		c.dirtyReaders(readActive)
	}
	if old.active != c.active || old.hot != c.hot {
		c.dirtyVisualNodes(nodePress, old.active, c.active)
	}
	if old.pointer != c.pointer || old.pointerIn != c.pointerIn {
		c.dirtyReaders(readPointerPos)
	}
	if old.captureLost != c.ptr.cap.lost || old.captureTaken != c.ptr.cap.takenBy {
		c.dirtyReaders(readCapture)
	}
	switch event := e.(type) {
	case input.Pointer:
		c.dirtyHoverReaders()
		c.dirtyReaders(readPointerEvents)
		if event.Kind == input.Move || event.Kind == input.Leave {
			c.dirtyOwners(old.active, c.active)
			c.dirtySubtreeInput(c.active, false)
		} else {
			c.dirtyOwners(c.hot, old.active, c.active)
			c.dirtyReaders(readPointers)
			c.dirtySubtreeInput(c.hot, c.clicked[c.hot] != 0)
			c.dirtySubtreeInput(old.active, false)
		}
	case input.KeyEvent:
		if event.Key == input.KeyTab && old.keys == len(c.keys) {
			return
		}
		c.dirtyOwners(c.focus)
		c.dirtySubtreeInput(c.focus, false)
		c.dirtyReaders(readKeys)
		if event.Key == input.KeyEscape {
			c.dirtyReaders(readEscape)
		}
	case input.TextInput, input.Composition, input.TextEdit, input.SelectionChange:
		c.dirtyOwners(c.focus)
		c.dirtySubtreeInput(c.focus, false)
		c.dirtyReaders(readText)
	case input.Scroll:
		c.dirtyHoverReaders()
		c.dirtyReaders(readScroll)
	case input.TouchEvent:
		c.dirtyReaders(readTouch)
	case input.WindowFocus:
		if old.active != c.active {
			c.dirtyOwners(old.active, c.active)
			c.dirtyReaders(readPointers)
		}
	}
}
