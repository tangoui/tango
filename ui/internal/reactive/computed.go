package reactive

import "sync"

// Computed lazily caches a derived value in each graph that reads it.
type Computed[T any] struct {
	fn    func(*Graph) T
	equal func(a, b T) bool
	setup func(*Graph) (func(*Graph) T, func())

	mu        sync.Mutex
	instances map[*Graph]*computedNode[T]
}

type computedHandle interface {
	release(g *Graph, invalidate bool)
}

type computedNode[T any] struct {
	node
	value       T
	read        func(*Graph) T
	close       func()
	initialized bool
	evaluating  bool
}

// NewComputed creates a derived value. A nil equal function treats every
// recomputation as a change.
func NewComputed[T any](fn func(g *Graph) T, equal func(a, b T) bool) *Computed[T] {
	return &Computed[T]{fn: fn, equal: equal}
}

// Read returns the value for the current snapshot in g.
func (c *Computed[T]) Read(g *Graph) T {
	n := c.current(g)
	g.track(&n.node)
	return n.value
}

// Version returns the version of the derived value in g.
func (c *Computed[T]) Version(g *Graph) uint64 {
	return c.current(g).version
}

func (c *Computed[T]) current(g *Graph) *computedNode[T] {
	n, ok := g.computeds[c].(*computedNode[T])
	if !ok {
		n = c.create(g)
	}
	n.confirm()
	return n
}

func (c *Computed[T]) create(g *Graph) *computedNode[T] {
	if g.Closed() {
		panic("reactive: computed read on closed graph")
	}
	n := &computedNode[T]{node: node{state: stateDirty}}
	n.confirm = func() { c.evaluate(g, n) }
	n.read = c.fn
	if c.setup != nil {
		n.read, n.close = c.setup(g)
		n.onUnobserved = func() { c.release(g, false) }
	}
	c.mu.Lock()
	if c.instances == nil {
		c.instances = make(map[*Graph]*computedNode[T])
	}
	c.instances[g] = n
	c.mu.Unlock()

	// The graph can look up instances on its owning goroutine without a lock.
	if g.computeds == nil {
		g.computeds = make(map[computedHandle]any)
	}
	g.computeds[c] = n
	return n
}

func (c *Computed[T]) evaluate(g *Graph, n *computedNode[T]) {
	if n.evaluating {
		panic("reactive: cycle in computed dependencies")
	}
	if n.state == stateClean {
		return
	}

	n.evaluating = true
	finished := false
	defer func() {
		n.evaluating = false
		if !finished {
			n.state = stateDirty
		}
	}()

	n.confirmSources()
	if n.state == stateDirty {
		var next T
		g.withObserver(&n.node, func() { next = n.read(g) })
		if !n.initialized || c.equal == nil || !c.equal(n.value, next) {
			n.value = next
			n.version++
			n.initialized = true
		}
	}
	finished = true
}

// Release discards the instance for g and invalidates its dependents.
func (c *Computed[T]) Release(g *Graph) {
	c.release(g, true)
}

func (c *Computed[T]) release(g *Graph, invalidate bool) {
	n, ok := g.computeds[c].(*computedNode[T])
	if !ok {
		return
	}
	if invalidate {
		g.markChanged(&n.node)
	}
	g.dispose(&n.node)
	delete(g.computeds, c)
	if n.close != nil {
		n.close()
	}

	c.mu.Lock()
	delete(c.instances, g)
	c.mu.Unlock()
}
