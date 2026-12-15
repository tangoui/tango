package ui

import "github.com/tangoui/tango/ui/input"

type inputReads uint8

const (
	readKeys inputReads = 1 << iota
	readText
	readEscape
	readPointers
	readPointerPos
	readScroll
)

func (c *Context) readInput(bits inputReads) {
	if c.recording == nil {
		return
	}
	for i := range c.inputReaders {
		bit := inputReads(1) << i
		if bits&bit == 0 || c.rs.inputReads&bit != 0 {
			continue
		}
		if c.inputReaders[i] == nil {
			c.inputReaders[i] = make(map[*rscope]struct{})
		}
		c.inputReaders[i][c.rs] = struct{}{}
	}
	c.rs.inputReads |= bits
}

func (c *Context) clearInputReads(s *rscope) {
	for i := range c.inputReaders {
		if s.inputReads&(inputReads(1)<<i) != 0 {
			delete(c.inputReaders[i], s)
		}
	}
	s.inputReads = 0
}

func (c *Context) dirtyReaders(bits inputReads) {
	for i, readers := range c.inputReaders {
		if bits&(inputReads(1)<<i) != 0 {
			for s := range readers {
				s.obs.MarkDirty()
			}
		}
	}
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
	if c.focus != id {
		c.dirtyOwners(c.focus, id)
		c.focus = id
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
	}
	if old.focus != c.focus || old.focusVisible != c.focusVisible {
		c.dirtyOwners(old.focus, c.focus)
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
		c.dirtyOwners(c.focus, old.active)
		c.dirtyReaders(readKeys | readText | readPointers)
	}
}
