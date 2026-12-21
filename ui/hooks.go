package ui

import (
	"github.com/tangoui/tango/ui/internal/reactive"
)

const effectDepth = 1 << 30

type hookSlot interface {
	release(*Context)
}

type signalHook[T any] struct{ signal *Signal[T] }

func (h *signalHook[T]) release(c *Context) { h.signal.release(c.graph) }

type computedHook[T any] struct {
	computed *Computed[T]
	fn       func(*Context) T
}

func (h *computedHook[T]) release(c *Context) { h.computed.value.Release(c.graph) }

type effectHook struct {
	obs      *reactive.Observer
	fn       func(*Context) func()
	afterRun func()
	cleanup  func()
	queued   bool
	disposed bool
}

func (h *effectHook) clean() {
	if fn := h.cleanup; fn != nil {
		h.cleanup = nil
		fn()
	}
}

func (h *effectHook) release(c *Context) {
	h.disposed = true
	defer func() {
		h.obs.Dispose()
		delete(c.effects, h.obs)
	}()
	h.clean()
}

func nextHook[H hookSlot](c *Context, create func() H) H {
	c.checkThread()
	s := c.rs
	index := s.hookIndex
	s.hookIndex++
	if index < len(s.hooks) {
		slot := s.hooks[index]
		if typed, ok := slot.(H); ok {
			return typed
		}
		reportHookMismatch(3)
		slot.release(c)
		s.hooks[index] = create()
		return s.hooks[index].(H)
	}
	if s.runs > 1 {
		reportHookMismatch(3)
	}
	slot := create()
	s.hooks = append(s.hooks, slot)
	return slot
}

func (s *rscope) finishHooks(c *Context) {
	if s.hookIndex >= len(s.hooks) {
		return
	}
	reportHookMismatch(1)
	for _, h := range s.hooks[s.hookIndex:] {
		h.release(c)
	}
	clear(s.hooks[s.hookIndex:])
	s.hooks = s.hooks[:s.hookIndex]
}

func (s *rscope) releaseHooks(c *Context) {
	for _, h := range s.hooks {
		h.release(c)
	}
	s.hooks = nil
}

// UseSignal returns a signal local to the current scope. The initial value is
// used on mount. Call hooks in the same order on each build of the scope.
func UseSignal[T any](c *Context, init T) *Signal[T] {
	return nextHook(c, func() *signalHook[T] {
		return &signalHook[T]{signal: NewSignal(init)}
	}).signal
}

// UseComputed returns a lazy computed value local to the current scope.
func UseComputed[T any](c *Context, fn func(*Context) T) *Computed[T] {
	slot := nextHook(c, func() *computedHook[T] {
		h := &computedHook[T]{fn: fn}
		h.computed = NewComputed(func(c *Context) T { return h.fn(c) })
		return h
	})
	slot.fn = fn
	return slot.computed
}

// UseEffect runs fn after the current frame and after its reactive
// dependencies change. Cleanup runs before a subsequent execution or on
// unmount. Closing an idle runner runs cleanup on the caller of Close.
func UseEffect(c *Context, fn func(*Context) func()) {
	slot := nextHook(c, func() *effectHook {
		h := &effectHook{fn: fn}
		c.registerEffect(h, func() {
			h.clean()
			h.cleanup = h.fn(c)
		})
		c.queueEffect(h)
		return h
	})
	slot.fn = fn
}

func (c *Context) registerEffect(h *effectHook, observe func()) {
	h.obs = c.graph.NewObserver(effectDepth, observe)
	if c.effects == nil {
		c.effects = make(map[*reactive.Observer]*effectHook)
	}
	c.effects[h.obs] = h
}

func (c *Context) queueEffect(h *effectHook) {
	if !h.queued {
		h.queued = true
		c.effectQueue = append(c.effectQueue, h)
	}
}

func (c *Context) runEffects() {
	for _, hook := range c.effectQueue {
		hook.queued = false
		if !hook.disposed {
			hook.obs.Run()
			if hook.afterRun != nil && !hook.disposed {
				hook.afterRun()
			}
		}
	}
	clear(c.effectQueue)
	c.effectQueue = c.effectQueue[:0]
}
