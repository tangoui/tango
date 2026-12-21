package ui

// Slots retain the historical init order, regardless of first use. Keeping
// renderer references on the owning Context lets the linker discard features
// an application never calls and avoids process-global registration races.
type globalLayer uint8

const (
	globalConfirm globalLayer = iota
	globalContextMenu
	globalMessage
	globalNotification
	globalLayerCount
)

func (c *Context) useGlobalLayer(kind globalLayer, render func(*Context)) {
	c.globalLayers[kind] = render
	if root := c.rootScope; root != nil {
		// The first registration can arrive between frames. The observer
		// needs to run in the ordered global pass after it is mounted.
		c.hasScopeRegistrations = true
		s := c.ensureChildScope(root, globalLayerID(root, kind))
		// Keep panel construction synchronous within a global layer.
		s.body = func() { c.assembleInline(func() { render(c) }) }
		c.dirtyGlobalLayer(kind)
	}
}

func globalLayerID(root *rscope, kind globalLayer) ID {
	return hashID(root.ns, "global-layer", kind)
}

func (c *Context) globalScope(kind globalLayer) *rscope {
	if root := c.rootScope; root != nil {
		return root.kidByID[globalLayerID(root, kind)]
	}
	return nil
}

func (c *Context) dirtyGlobalLayer(kind globalLayer) {
	if s := c.globalScope(kind); s != nil {
		if c.recording == nil {
			c.wakeForScope(s)()
		} else {
			s.obs.MarkDirty()
		}
	}
}

// Global component state outlives the scope that first opened the layer.
func globalState[T any](c *Context, kind globalLayer, id ID, init func() T) *T {
	value := state(c, id, init)
	if s := c.globalScope(kind); s != nil {
		entry := c.states[id]
		entry.owner, entry.seenRun = s, s.runs
		c.states[id] = entry
	}
	return value
}

// renderGlobals draws app-wide layers after the page function. An opening
// API installs its own renderer before this pass, so it appears this frame
// and stays installed for later close/animation frames.
func renderGlobals(c *Context) {
	for i := range c.globalLayers {
		// Read each slot when reached: an earlier layer may open a later
		// one (e.g. a dialog callback opens a notification) in this pass.
		if render := c.globalLayers[i]; render != nil {
			if s := c.globalScope(globalLayer(i)); s != nil {
				c.renderGlobalScope(s)
			} else {
				render(c)
			}
		}
	}
}

func (c *Context) renderGlobalScope(s *rscope) {
	root := c.rootScope
	// Global overlays replay after page and deferred work. Force the root's
	// log to replay even when the layer is the only pending scope.
	c.hasScopeRegistrations = true
	if s.mountedAt == root.runs {
		c.walkScope(s)
		return
	}
	if c.owner == nil {
		c.owner = make(map[ID]*rscope)
	}
	s.mountedAt = root.runs
	root.kids = append(root.kids, s)
	// Inline helpers can reset the current ID to the host's ID. Give
	// the layer its own host so its IDs cannot collide with the page.
	if s.host == nil {
		s.host = &node{id: s.ns}
	}
	clear(s.host.kids)
	clear(s.host.slots)
	s.host.kids = s.host.kids[:0]
	s.host.slots = s.host.slots[:0]
	prev := c.cur
	c.cur = s.host
	c.mountScope(s, c.scopeEntry())
	c.cur = prev
	s.inline = true
	s.obs.Run()
}
