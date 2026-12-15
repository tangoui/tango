package reactive

import (
	"sync"
	"sync/atomic"
)

// Graph owns the dependency graph and accepts work from other goroutines.
type Graph struct {
	inboxMu  sync.Mutex
	inbox    []func()
	draining bool // guarded by inboxMu
	closed   atomic.Bool
	wake     func()
	waking   sync.WaitGroup

	batch   []func() // owner goroutine only
	stack   []*node
	mirrors map[any]any
}

type node struct {
	state     uint8
	version   uint64
	sources   []edge
	observers []*node
}

type edge struct {
	source *node
}

// NewGraph creates a graph. Wake can run on any goroutine and must return
// without waiting for the graph's owning goroutine.
func NewGraph(wake func()) *Graph {
	return &Graph{wake: wake}
}

// Post enqueues fn in the graph's inbox. It can be called from any goroutine.
func (g *Graph) Post(fn func()) {
	if g.enqueue(fn) {
		g.signalWake()
	}
}

// enqueue reserves a wake for the caller to deliver after releasing its locks.
func (g *Graph) enqueue(fn func()) bool {
	g.inboxMu.Lock()
	if g.closed.Load() {
		g.inboxMu.Unlock()
		return false
	}
	wake := len(g.inbox) == 0 && !g.draining && g.wake != nil
	g.inbox = append(g.inbox, fn)
	if wake {
		g.waking.Add(1)
	}
	g.inboxMu.Unlock()
	return wake
}

func (g *Graph) signalWake() {
	defer g.waking.Done()
	g.wake()
}

// Drain executes inbox work in FIFO order, including work posted during Drain.
func (g *Graph) Drain() (count int) {
	g.inboxMu.Lock()
	if g.draining || g.closed.Load() {
		g.inboxMu.Unlock()
		return 0
	}
	g.draining = true
	g.inboxMu.Unlock()
	defer func() {
		g.inboxMu.Lock()
		g.draining = false
		g.inboxMu.Unlock()
	}()

	for {
		if len(g.batch) == 0 {
			g.inboxMu.Lock()
			if len(g.inbox) == 0 {
				g.draining = false
				g.inboxMu.Unlock()
				return count
			}
			g.batch, g.inbox = g.inbox, nil
			g.inboxMu.Unlock()
		}
		fn := g.batch[0]
		g.batch[0] = nil
		g.batch = g.batch[1:]
		fn()
		count++
	}
}

// Close discards pending work and stops further posts and wake calls.
func (g *Graph) Close() {
	g.inboxMu.Lock()
	g.closed.Store(true)
	g.inbox = nil
	g.inboxMu.Unlock()
	g.waking.Wait()
	g.batch = nil
}

// Closed reports whether the graph has been closed.
func (g *Graph) Closed() bool {
	return g.closed.Load()
}

func (g *Graph) track(n *node) {}

func (g *Graph) withObserver(n *node, fn func()) {
	g.stack = append(g.stack, n)
	defer func() {
		last := len(g.stack) - 1
		g.stack[last] = nil
		g.stack = g.stack[:last]
	}()
	fn()
}
