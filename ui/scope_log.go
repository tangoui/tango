package ui

import (
	"slices"

	"github.com/tangoui/tango/ui/internal/flexbox"
)

type scopeLog struct {
	entries []logEntry
}

type logEntry struct {
	child *rscope
	lazy  *lazy
	apply func(*Context)
}

func (l *scopeLog) clear() {
	clear(l.entries)
	l.entries = l.entries[:0]
}

func (l *scopeLog) pruneDisposedChildren() {
	l.entries = slices.DeleteFunc(l.entries, func(entry logEntry) bool {
		if entry.lazy != nil {
			entry.lazy.log.pruneDisposedChildren()
		}
		return entry.child != nil && entry.child.disposed
	})
}

func (c *Context) record(entry logEntry) {
	if c.recording != nil {
		c.recording.entries = append(c.recording.entries, entry)
		if entry.child == nil {
			c.hasScopeRegistrations = true
		}
	}
}

func (c *Context) beforeLayout(update func(), nodes ...*node) {
	if len(nodes) != 0 {
		apply := update
		update = func() {
			if c.inFullLayoutFrame {
				apply()
				return
			}
			var stack [4]flexbox.Style
			previous := stack[:0]
			for _, n := range nodes {
				previous = append(previous, n.ln.Style)
			}
			apply()
			for i, n := range nodes {
				// Rebuilt nodes already have the pre-build snapshot.
				if index := n.layoutTouchIndex; index != 0 && c.layoutTouchInputs[index-1].rebuilt {
					continue
				}
				style := n.ln.Style
				n.ln.Style = previous[i]
				n.ln.SetStyle(style)
			}
		}
	}
	c.layoutUpdates = append(c.layoutUpdates, update)
	c.record(logEntry{apply: func(c *Context) {
		c.layoutUpdates = append(c.layoutUpdates, update)
	}})
}

func (l *scopeLog) replay(c *Context) {
	for _, entry := range l.entries {
		switch {
		case entry.child != nil:
			c.walkScope(entry.child)
		case entry.lazy != nil:
			c.hasScopeRegistrations = true
			z := entry.lazy
			if z.wasDeferred {
				c.deferred = append(c.deferred, z.replay)
			}
		default:
			c.hasScopeRegistrations = true
			entry.apply(c)
		}
	}
}

func (c *Context) walkScope(s *rscope) {
	if s.obs.Dirty() {
		s.obs.Run()
	} else {
		s.log.replay(c)
	}
}

func (c *Context) deferScope(fn func()) {
	if c.rs.parent == nil {
		c.deferred = append(c.deferred, fn)
		return
	}
	z := &lazy{c: c, rs: c.rs, fn: fn}
	c.deferred = append(c.deferred, func() { z.observeDeferred(fn) })
	c.record(logEntry{lazy: z})
}
