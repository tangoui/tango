package ui

// Watchable is a versioned value that Watch can observe. Signal and Computed
// implement it, including signals returned by Field.
type Watchable[T any] interface {
	Get(*Context) T
	watchVersion(*Context) uint64
}

type watchHook[T any] struct {
	effectHook
	src     Watchable[T]
	fn      func(T, T)
	value   T
	version uint64
	ready   bool
	deliver func()
}

// Watch calls fn with the new and previous values after a frame commits
// a changed version of src. The initial read establishes the previous value
// for the first callback. Call Watch in the same hook order on each build.
func Watch[T any](c *Context, src Watchable[T], fn func(newV, oldV T)) {
	h := nextHook(c, func() *watchHook[T] {
		h := &watchHook[T]{}
		h.afterRun = func() {
			if deliver := h.deliver; deliver != nil {
				h.deliver = nil
				deliver()
			}
		}
		c.registerEffect(&h.effectHook, func() { h.read(c) })
		return h
	})
	h.fn = fn
	if !h.ready || !reactiveEqual(h.src, src) {
		h.src = src
		h.ready = false
		h.obs.Run()
	}
}

func (h *watchHook[T]) read(c *Context) {
	// Initial reads run during construction, with dependencies owned by
	// the effect observer instead of the component's dependency capture.
	capture := c.signalCapture
	c.signalCapture = nil
	defer func() { c.signalCapture = capture }()
	value := h.src.Get(c)
	version := h.src.watchVersion(c)
	if h.ready && h.version == version {
		return
	}
	if h.ready {
		old := h.value
		h.deliver = func() { h.fn(value, old) }
	}
	h.value, h.version, h.ready = value, version, true
}
