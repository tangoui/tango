package ui

import "fmt"

// Scope runs fn in its own reactive scope. A stable key preserves identity
// when sibling scopes are reordered.
func Scope(c *Context, key any, fn func()) {
	c.checkThread()
	s := c.childScope(c.newID("scope", fmt.Sprint(key)))
	s.body = fn
	c.mountScope(s)
	s.inline = true
	s.obs.Run()
}
