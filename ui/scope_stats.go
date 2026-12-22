package ui

// scopeStats counts work over the frames enclosed by a test probe. Scope
// executions include scopes that fold into a parent or unmount during a frame.
type scopeStats struct {
	scopes int
	nodes  int
}

// Mounts include retained placements that do not execute a scope body.
type scopeMountStats struct {
	ensureChildScope, newObserver, mountScope int
	newSlots                                  int
}

// The layout touch list contains reused nodes reset for this build and new
// nodes waiting to be linked. It counts each rebuilt node once per frame,
// even when input delivery leads to more than one build round.
func (c *Context) scopeBuildNodes() int {
	count := 0
	for _, touch := range c.layoutTouchInputs {
		if touch.rebuilt || !touch.node.layoutLinked {
			count++
		}
	}
	return count
}
