package ui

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

func (c *Context) record(entry logEntry) {
	if c.recording != nil {
		c.recording.entries = append(c.recording.entries, entry)
	}
}

func (l *scopeLog) replay(c *Context) {
	for _, entry := range l.entries {
		switch {
		case entry.child != nil:
			c.walkScope(entry.child)
		case entry.lazy != nil:
			z := entry.lazy
			if z.wasDeferred {
				c.deferred = append(c.deferred, z.replay)
			}
		default:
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
