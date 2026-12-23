package ui

import (
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/internal/scopewake"
	"sync/atomic"
	"weak"
)

// touch schedules the scope whose internal state changed.
func (c *Context) touch() {
	c.checkThread()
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
	return c.wakeForScope(s)
}

func (c *Context) wakeForScope(s *rscope) func() {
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

// modelWake belongs to a view node within a scope. Builds renew the
// registration for views that are still present.
type modelWake struct {
	model  any
	cancel func()
	wake   func()
	seen   uint64
}

func init() {
	scopewake.Observe = func(context any, identity uint64, model any, subscribe func(func()) func()) func() {
		return context.(*Context).observeModel(ID(identity), model, subscribe)
	}
	scopewake.Wake = func(context any) func() { return context.(*Context).wakeScope() }
	scopewake.SetCursor = func(box any, cursor input.Cursor) { box.(*Box).n.cursor = cursor }
	scopewake.TranslateY = func(box any, offset func() float32) {
		box.(*Box).n.xf = func(geom.Rect) geom.Affine { return geom.Translate(0, offset()) }
	}
	scopewake.WatchPointer = scopeWatchPointer
	scopewake.PointerOver = func(context any, identity uint64) (geom.Point, bool) {
		c := context.(*Context)
		return c.pointerSnapshot(), c.hovered(ID(identity))
	}
	scopewake.Touch = func(context any) { context.(*Context).touch() }
	scopewake.RetainBox = func(context any, identity uint64) *any {
		return state[any](context.(*Context), ID(identity), nil)
	}
	scopewake.ExistingBox = func(context any, identity uint64) any {
		c := context.(*Context)
		if entry, ok := c.states[ID(identity)]; ok {
			if slot, ok := entry.v.(*any); ok {
				return *slot
			}
		}
		return nil
	}
	scopewake.Content = func(context any, kind string, fn func()) {
		c := context.(*Context)
		c.mountClosure(c.cur, c.newID(kind, ""), fn)
	}
	scopewake.Assemble = func(context any, fn func()) { context.(*Context).assembleInline(fn) }
	scopewake.Assembling = func(context any) bool { return context.(*Context).inlineAssembly != 0 }
	scopewake.Child = func(box any, fn func()) {
		b := box.(*Box)
		depth := b.c.inlineAssembly
		b.c.inlineAssembly = 0
		defer func() { b.c.inlineAssembly = depth }()
		b.Body(fn)
	}
}

// scopeWatchPointer is named so that read traces identify it independently
// of the compiler's numbering of init functions.
func scopeWatchPointer(context any, identity uint64, changed func() bool) {
	context.(*Context).watchPointer(ID(identity), changed)
}

func (c *Context) observeModel(id ID, model any, subscribe func(func()) func()) func() {
	s := c.rs
	view, ok := s.modelWakes[id]
	if ok && view.model != model {
		view.cancel()
		ok = false
	}
	if !ok {
		view = modelWake{model: model}
		wake := c.wakeScope()
		var canceled atomic.Bool
		view.wake = func() {
			if !canceled.Load() {
				wake()
			}
		}
		view.cancel = func() { canceled.Store(true) }
		if subscribe != nil {
			stop := subscribe(view.wake)
			view.cancel = func() {
				canceled.Store(true)
				stop()
			}
		}
		if s.modelWakes == nil {
			s.modelWakes = make(map[ID]modelWake)
		}
	}
	view.seen = s.runs
	s.modelWakes[id] = view
	return view.wake
}

func (s *rscope) pruneModelWakes() {
	for id, view := range s.modelWakes {
		if view.seen != s.runs {
			view.cancel()
			delete(s.modelWakes, id)
		}
	}
}
