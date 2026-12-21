package ui

import (
	"reflect"
	"runtime"
	"sync"
	"weak"

	"github.com/tangoui/tango/ui/internal/reactive"
)

type signalVersionRead struct {
	read    func(*Context) uint64
	version uint64
}

// Signal holds shared reactive state. Set, Update, Notify, and Peek are safe to call
// from any goroutine. Use NewSignal to construct a Signal.
type Signal[T any] struct {
	src        *reactive.Source[T]
	field      *fieldSignal[T]
	fields     *signalFields
	draft      bool
	watchSlice bool
}

// NewSignal creates a signal with initial value v.
func NewSignal[T any](v T) *Signal[T] {
	return &Signal[T]{src: reactive.NewSource(v, reactiveEquality[T]()), watchSlice: isWidgetSlice(v)}
}

// draftSignal carries a widget's working value within one build. The scope
// already reads the inputs to the draft and the widget reports edits to the
// caller, so the draft itself needs no graph subscription.
func draftSignal[T any](v T) *Signal[T] {
	return &Signal[T]{src: reactive.NewSource(v, nil), draft: true}
}

// Get returns the window's current snapshot and registers the dependency.
// Call Get on the UI thread.
func (s *Signal[T]) Get(c *Context) T {
	c.checkThread()
	if f := s.field; f != nil {
		value := readPaintSignal(c, f.value, f.read)
		if s.watchSlice {
			c.recordWidgetSlice(value, f.value, f.value.Version(c.graph))
		}
		if capture := c.signalCapture; capture != nil {
			s.capture(c, capture, f.value)
		}
		return value
	}
	if s.draft {
		return s.src.Peek()
	}
	value := readPaintSignal(c, s.src, s.src.Read)
	if s.watchSlice {
		c.recordWidgetSlice(value, s.src, s.src.Version(c.graph))
	}
	if capture := c.signalCapture; capture != nil {
		s.capture(c, capture, s.src)
	}
	return value
}

func (s *Signal[T]) capture(c *Context, capture *map[any]signalVersionRead, key any) {
	if *capture == nil {
		*capture = make(map[any]signalVersionRead)
	}
	if _, seen := (*capture)[key]; !seen {
		(*capture)[key] = signalVersionRead{func(c *Context) uint64 {
			s.read(c.graph)
			return s.version(c.graph)
		}, s.version(c.graph)}
	}
}

func (s *Signal[T]) read(g *reactive.Graph) T {
	if f := s.field; f != nil {
		return f.read(g)
	}
	return s.src.Read(g)
}

func (s *Signal[T]) version(g *reactive.Graph) uint64 {
	if f := s.field; f != nil {
		return f.value.Version(g)
	}
	return s.src.Version(g)
}

func (s *Signal[T]) watchVersion(c *Context) uint64 { return s.version(c.graph) }

func (s *Signal[T]) release(g *reactive.Graph) {
	if f := s.field; f != nil {
		f.value.Release(g)
		return
	}
	s.src.Release(g)
}

// Peek returns the latest shared value without registering a dependency.
func (s *Signal[T]) Peek() T {
	if f := s.field; f != nil {
		return f.peek()
	}
	return s.src.Peek()
}

// Set replaces the shared value and wakes subscribed windows on change.
func (s *Signal[T]) Set(v T) {
	if f := s.field; f != nil {
		f.update(func(T) T { return v })
		return
	}
	s.src.Set(v)
}

// Update replaces the value using the latest shared value. The callback
// runs under the signal's lock and must not access signals.
func (s *Signal[T]) Update(f func(old T) T) {
	if field := s.field; field != nil {
		field.update(f)
		return
	}
	s.src.Update(f)
}

// Notify wakes readers after a mutation that leaves the signal value in place.
// The caller must synchronize access to any mutable data reachable from the
// value. Notify itself can be called from any goroutine.
func (s *Signal[T]) Notify() {
	if f := s.field; f != nil {
		f.notify()
		return
	}
	s.src.Notify()
}

// Computed lazily caches a derived value for each window that reads it.
// Use NewComputed to construct a Computed.
type Computed[T any] struct {
	value *reactive.Computed[T]
}

// NewComputed creates a derived value whose dependencies are the signals and
// computed values read by fn. The function runs on the reading UI thread.
func NewComputed[T any](fn func(c *Context) T) *Computed[T] {
	return &Computed[T]{value: reactive.NewComputed(func(g *reactive.Graph) T {
		ctx, _ := graphContexts.Load(weak.Make(g))
		return fn(ctx.(weak.Pointer[Context]).Value())
	}, reactiveEquality[T]())}
}

// Get returns the derived value and registers the dependency. Call Get on
// the UI thread.
func (m *Computed[T]) Get(c *Context) T {
	c.checkThread()
	return readPaintSignal(c, m.value, m.value.Read)
}

func (m *Computed[T]) watchVersion(c *Context) uint64 { return m.value.Version(c.graph) }

// The lookup must not root abandoned headless runners or their graphs.
var graphContexts sync.Map // weak.Pointer[reactive.Graph] -> weak.Pointer[Context]

func registerGraphContext(c *Context) {
	key := weak.Make(c.graph)
	graphContexts.Store(key, weak.Make(c))
	runtime.AddCleanup(c.graph, removeGraphContext, key)
}

func removeGraphContext(key weak.Pointer[reactive.Graph]) { graphContexts.Delete(key) }

func reactiveEquality[T any]() func(a, b T) bool {
	if !reflect.TypeFor[T]().Comparable() {
		return nil
	}
	return func(a, b T) bool { return reactiveEqual(a, b) }
}

func reactiveEqual(a, b any) (equal bool) {
	defer func() {
		if recover() != nil {
			equal = false
		}
	}()
	return a == b
}
