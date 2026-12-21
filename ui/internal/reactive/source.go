package reactive

import "sync"

// Source holds a value shared by any number of goroutines and graphs.
type Source[T any] struct {
	mu      sync.Mutex
	value   T
	version uint64
	equal   func(a, b T) bool
	subs    []*sourceMirror[T]
}

type sourceHandle interface {
	unsubscribe(*Graph)
	observerCount(*Graph) int
}

type sourceMirror[T any] struct {
	node
	graph   *Graph
	value   T
	queued  bool // guarded by the source mutex
	refresh func()
}

// NewSource creates a source with its initial value. A nil equal function
// treats every write as a change.
func NewSource[T any](v T, equal func(a, b T) bool) *Source[T] {
	return &Source[T]{value: v, equal: equal}
}

// Peek returns the current shared value without recording a dependency.
func (s *Source[T]) Peek() T {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value
}

// Set replaces the shared value and notifies subscribed graphs of a change.
func (s *Source[T]) Set(v T) {
	s.write(v, nil, false)
}

// Update derives the next value from the latest shared value. The callback
// runs under the source lock and must not read or write sources.
func (s *Source[T]) Update(f func(old T) T) {
	var v T
	s.write(v, f, false)
}

// Notify publishes a new version of the current value regardless of equality.
func (s *Source[T]) Notify() {
	var unused T
	s.write(unused, nil, true)
}

func (s *Source[T]) write(v T, update func(T) T, force bool) {
	var pending [4]*Graph
	signalWakes(s.writeLocked(v, update, force, pending[:0]))
}

func (s *Source[T]) writeLocked(v T, update func(T) T, force bool, pending []*Graph) []*Graph {
	s.mu.Lock()
	defer s.mu.Unlock()
	if force {
		v = s.value
	} else if update != nil {
		v = update(s.value)
	}
	if !force && s.equal != nil && s.equal(s.value, v) {
		return pending
	}
	s.value = v
	s.version++
	recordSourceWrite()
	live := s.subs[:0]
	for _, m := range s.subs {
		if m.graph.Stopped() {
			continue
		}
		live = append(live, m)
		if !m.queued {
			m.queued = true
			if m.graph.enqueue(m.refresh) {
				pending = append(pending, m.graph)
			}
		}
	}
	clear(s.subs[len(live):])
	s.subs = live
	return pending
}

func signalWakes(pending []*Graph) {
	defer func() {
		if len(pending) != 0 {
			signalWakes(pending)
		}
	}()
	for len(pending) != 0 {
		g := pending[0]
		pending = pending[1:]
		g.signalWake()
	}
}

// Read returns the graph's snapshot and records a dependency if tracking.
func (s *Source[T]) Read(g *Graph) T {
	m, ok := g.mirrors[s].(*sourceMirror[T])
	if !ok {
		m = s.subscribe(g)
	}
	g.track(&m.node)
	return m.value
}

// Version returns the version of the graph's pinned value.
func (s *Source[T]) Version(g *Graph) uint64 {
	if m, ok := g.mirrors[s].(*sourceMirror[T]); ok {
		return m.version
	}
	return s.subscribe(g).version
}

func (s *Source[T]) subscribe(g *Graph) *sourceMirror[T] {
	if g.Closed() {
		panic("reactive: source read on closed graph")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m := &sourceMirror[T]{graph: g, value: s.value}
	m.version = s.version
	m.refresh = func() {
		s.mu.Lock()
		m.value = s.value
		m.version = s.version
		m.queued = false
		s.mu.Unlock()
		g.markChanged(&m.node)
	}
	if !g.Stopped() {
		s.subs = append(s.subs, m)
	}
	if g.mirrors == nil {
		g.mirrors = make(map[sourceHandle]any)
	}
	g.mirrors[s] = m
	return m
}

func (s *Source[T]) observerCount(g *Graph) int {
	m, ok := g.mirrors[s].(*sourceMirror[T])
	if !ok {
		return 0
	}
	return len(m.observers)
}

func (s *Source[T]) subscriberCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.subs)
}

func (s *Source[T]) unsubscribe(g *Graph) {
	m := g.mirrors[s].(*sourceMirror[T])
	s.mu.Lock()
	for i, sub := range s.subs {
		if sub == m {
			last := len(s.subs) - 1
			s.subs[i] = s.subs[last]
			s.subs[last] = nil
			s.subs = s.subs[:last]
			break
		}
	}
	s.mu.Unlock()
	g.dispose(&m.node)
	delete(g.mirrors, s)
}

// Release drops this source's snapshot and subscription on g.
// Call it on the graph's owning goroutine.
func (s *Source[T]) Release(g *Graph) {
	if _, exists := g.mirrors[s]; exists {
		s.unsubscribe(g)
	}
}

// MirrorCount returns the number of source snapshots on the owning goroutine.
func (g *Graph) MirrorCount() int { return len(g.mirrors) }
