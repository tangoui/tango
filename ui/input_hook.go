package ui

import "github.com/tangoui/tango/ui/input"

// TerminalEvents declares an experimental fast input path for a focused
// terminal-like control. The handler runs when Runner.HandleEvent receives an
// event, before the event is queued for the next frame. Returning true claims
// the event; returning false leaves it for ordinary frame processing.
//
// The handler must not mutate retained UI state from another goroutine. It
// may enqueue work into a thread-safe application queue such as a terminal's
// input writer.
func (c *Context) TerminalEvents(id ID, fn func(input.Event) bool) {
	if id == 0 {
		return
	}
	if c.terminalEvents == nil {
		c.terminalEvents = make(map[ID]func(input.Event) bool)
	}
	c.terminalEvents[id] = fn
	if c.recording != nil {
		c.record(logEntry{apply: func(c *Context) { c.terminalEvents[id] = fn }})
	}
}

type terminalFocusHooks struct {
	handlers map[ID]func(bool)
	active   ID
	previous func(bool)
}

// TerminalFocus declares an end-of-frame focus callback for a terminal-like
// control. Register it during each build. The callback receives true after a
// frame in which the control and its window have focus. It receives false
// once when that focus ends, including when the control disappears.
// A newly focused control is notified before the previous control loses
// focus, so shared terminal views can transfer ownership.
//
// Experimental: this API may change.
func (c *Context) TerminalFocus(id ID, fn func(bool)) {
	if id == 0 || fn == nil {
		return
	}
	if c.terminalFocus == nil {
		c.terminalFocus = &terminalFocusHooks{handlers: make(map[ID]func(bool))}
	}
	c.terminalFocus.handlers[id] = fn
	if c.recording != nil {
		c.record(logEntry{apply: func(c *Context) { c.terminalFocus.handlers[id] = fn }})
	}
}

func (h *terminalFocusHooks) dispatch(focused ID) {
	next := h.handlers[focused]
	if next != nil {
		next(true)
	} else {
		focused = 0
	}
	if h.previous != nil && h.active != focused {
		h.previous(false)
	}
	h.active, h.previous = focused, next
}
