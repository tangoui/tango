package ui

import (
	"fmt"
	"reflect"
)

// Scope runs fn in its own reactive scope. A stable key preserves identity
// when sibling scopes are reordered.
func Scope(c *Context, key any, fn func()) {
	c.checkThread()
	s := c.childScope(c.newID("scope", fmt.Sprint(key)))
	recordScopeSite(s)
	s.body = fn
	c.mountScope(s, c.scopeEntry())
	s.inline = true
	s.obs.Run()
}

// Comp runs fn in its own reactive scope. Its output is retained while the
// dependencies, props and inherited environment are unchanged.
func Comp[P comparable](c *Context, fn func(c *Context, p P), p P) {
	c.checkThread()
	code := reflect.ValueOf(fn).Pointer()
	id := c.newID("comp", fmt.Sprintf("%x", code))
	s := c.childScope(id)
	recordScopeSite(s)
	entry := c.scopeEntry()
	keep := s.runs != 0 && !s.obs.Dirty() && s.entry.equal(entry) && propsEqual(s.props, p)
	oldHost, oldAt := s.host, 0
	if keep {
		oldAt = s.slot.at
	}
	c.mountScope(s, entry)
	if keep {
		s.retainOutput(c, oldHost, s.slot.at-oldAt)
		s.log.replay(c)
		return
	}
	s.props = p
	s.body = func() { fn(c, p) }
	s.inline = true
	s.obs.Run()
}

func propsEqual(a, b any) bool {
	equal := reactiveEqual(a, b)
	if !equal {
		reportUncomparableProps(b)
	}
	return equal
}
