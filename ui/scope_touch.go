package ui

import "weak"

// touch schedules the scope whose internal state changed.
func (c *Context) touch() {
	if c.recording != nil {
		c.rs.obs.MarkDirty()
		return
	}
	c.wakeScope()()
}

// wakeScope returns a reusable background-safe wake for the scope currently
// building, or for the root when called outside a build.
func (c *Context) wakeScope() func() {
	s := c.rootScope
	if c.recording != nil {
		s = c.rs
	}
	if s.wake == nil {
		scope, graph := weak.Make(s), weak.Make(c.graph)
		mark := func() {
			if live := scope.Value(); live != nil {
				live.obs.MarkDirty()
			}
		}
		s.wake = func() {
			if live := scope.Value(); live != nil && !live.wakeRetired.Load() {
				if g := graph.Value(); g != nil {
					g.Post(mark)
				}
			}
		}
	}
	return s.wake
}
