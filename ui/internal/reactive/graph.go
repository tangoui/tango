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
	stopped  atomic.Bool
	closed   atomic.Bool
	wake     func()
	waking   sync.WaitGroup

	batch             []func() // owner goroutine only
	stack             []*node
	dirtyStack        []*node
	mirrors           map[sourceHandle]any
	computeds         map[computedHandle]any
	observers         []*Observer
	operators         map[operatorHandle]any
	operatorWork      []func()
	operatorCleanup   []func()
	callbackCapture   callbackCapture
	operatorCallbacks int
	dirty             []*Observer
	nextSeq           uint64
}

const (
	stateClean uint8 = iota
	stateCheck
	stateDirty
)

type node struct {
	state         uint8
	version       uint64
	sources       []edge
	uniqueSources map[*node]struct{}
	observers     []observerEdge
	onDirty       dirtyAction
	onUnobserved  func()
	confirm       func()
	disposed      bool
	cursor        int
}

type dirtyAction interface{ dirty() }

type dirtyFunc func()

func (f dirtyFunc) dirty() { f() }

type edge struct {
	source        *node
	version       uint64
	observerIndex int
}

type observerEdge struct {
	target      *node
	sourceIndex int
}

type runToken struct {
	cursor int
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
	if g.Stopped() {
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
	if !g.Stopped() {
		g.wake()
	}
}

// Drain executes inbox work in FIFO order, including work posted during Drain.
func (g *Graph) Drain() (count int) {
	g.inboxMu.Lock()
	if g.draining || g.Stopped() || len(g.stack) != 0 {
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

	g.cleanOperators()
	for {
		if len(g.batch) == 0 {
			g.inboxMu.Lock()
			if len(g.inbox) == 0 {
				if len(g.operatorWork) == 0 {
					g.draining = false
					g.inboxMu.Unlock()
					return count
				}
				g.inboxMu.Unlock()
				g.runOperators()
				continue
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

// Stop discards queued work and prevents new posts and wakes. It can be
// called from any goroutine. Work already running may finish.
func (g *Graph) Stop() {
	g.inboxMu.Lock()
	g.stopped.Store(true)
	g.inbox = nil
	g.inboxMu.Unlock()
}

// Stopped reports whether the graph has stopped accepting posts.
func (g *Graph) Stopped() bool { return g.stopped.Load() }

// Close stops the graph and releases its nodes. It must be serialized with
// all operations on the graph other than Stop, Post and source writes.
func (g *Graph) Close() {
	if g.Closed() {
		return
	}
	g.Stop()
	g.waking.Wait()
	g.wake = nil
	g.batch = nil
	for len(g.observers) != 0 {
		g.observers[len(g.observers)-1].Dispose()
	}
	for c := range g.computeds {
		c.release(g, false)
	}
	for op := range g.operators {
		op.release(g)
	}
	for s := range g.mirrors {
		s.unsubscribe(g)
	}
	g.operators = nil
	g.operatorWork = nil
	g.operatorCleanup = nil
	g.observers = nil
	g.computeds = nil
	g.mirrors = nil
	g.dirty = nil
	g.dirtyStack = nil
	g.closed.Store(true)
}

// Closed reports whether the graph has been closed.
func (g *Graph) Closed() bool {
	return g.closed.Load()
}

func (g *Graph) track(source *node) {
	if len(g.stack) == 0 || source.disposed {
		return
	}
	target := g.stack[len(g.stack)-1]
	if target.disposed {
		return
	}
	if capture := &g.callbackCapture; capture.owner == target {
		capture.track(g, source)
		return
	}
	g.linkSource(target, source)
}

func (g *Graph) linkSource(target, source *node) {
	if target.uniqueSources != nil {
		if _, seen := target.uniqueSources[source]; seen {
			return
		}
		target.uniqueSources[source] = struct{}{}
	}
	i := target.cursor
	if i < len(target.sources) && target.sources[i].source == source {
		target.sources[i].version = source.version
	} else {
		target.truncateSourcesKeeping(i, source)
		target.sources = append(target.sources, edge{source, source.version, len(source.observers)})
		source.observers = append(source.observers, observerEdge{target, i})
	}
	target.cursor++
}

func (g *Graph) beginRun(n *node) runToken {
	token := runToken{cursor: n.cursor}
	g.stack = append(g.stack, n)
	n.cursor = 0
	n.state = stateClean
	return token
}

func (g *Graph) endRun(n *node, token runToken) {
	n.truncateSources(n.cursor)
	last := len(g.stack) - 1
	g.stack[last] = nil
	g.stack = g.stack[:last]
	n.cursor = token.cursor
	if last == 0 {
		g.cleanOperators()
	}
}

func (g *Graph) withObserver(n *node, fn func()) {
	token := g.beginRun(n)
	defer g.endRun(n, token)
	fn()
}

func (g *Graph) withMoreSources(n *node, fn func()) {
	cursor := n.cursor
	n.cursor = len(n.sources)
	g.stack = append(g.stack, n)
	defer g.endRun(n, runToken{cursor: cursor})
	fn()
}

func (g *Graph) cleanOperators() {
	for len(g.operatorCleanup) != 0 {
		batch := g.operatorCleanup
		g.operatorCleanup = nil
		for _, clean := range batch {
			clean()
		}
	}
}

func (g *Graph) runOperators() {
	for len(g.operatorWork) != 0 {
		batch := g.operatorWork
		g.operatorWork = nil
		for i, work := range batch {
			// Preserve the remaining work if this operator panics.
			g.runOperator(work, batch[i:])
		}
	}
}

func (g *Graph) runOperator(work func(), remaining []func()) {
	finished := false
	defer func() {
		if !finished {
			g.operatorWork = append(g.operatorWork, remaining...)
		}
	}()
	work()
	finished = true
}

// InOperatorCallback reports whether a derived view is invoking its callbacks.
func (g *Graph) InOperatorCallback() bool { return g.operatorCallbacks != 0 }

func (g *Graph) trackingDepth() int {
	return len(g.stack)
}

func (g *Graph) nodeCount() int {
	count := len(g.observers) + len(g.computeds)
	for s := range g.mirrors {
		if s.observerCount(g) != 0 {
			count++
		}
	}
	return count
}

// confirmSources resolves Check by pulling dependencies in read order.
func (n *node) confirmSources() {
	if n.state != stateCheck {
		return
	}
	for _, link := range n.sources {
		source := link.source
		if source.confirm != nil {
			source.confirm()
		}
		if n.state == stateDirty || source.version != link.version {
			n.state = stateDirty
			return
		}
	}
	n.state = stateClean
}

func (g *Graph) markChanged(n *node) {
	for _, edge := range n.observers {
		target := edge.target
		if target.onDirty != nil {
			target.state = stateDirty
			target.onDirty.dirty()
		} else {
			g.invalidate(target, stateDirty)
		}
	}
}

func (g *Graph) invalidate(n *node, state uint8) {
	stack := g.dirtyStack
	for {
		previous := n.state
		n.state = max(previous, state)
		if n.onDirty != nil {
			n.onDirty.dirty()
		} else if previous == stateClean && len(n.observers) != 0 {
			// Descend into the first child immediately. Only siblings need
			// scratch space, and reverse insertion preserves visit order.
			for i := len(n.observers) - 1; i > 0; i-- {
				stack = append(stack, n.observers[i].target)
			}
			n, state = n.observers[0].target, stateCheck
			continue
		}
		if len(stack) == 0 {
			g.dirtyStack = stack
			return
		}
		last := len(stack) - 1
		n = stack[last]
		stack[last] = nil
		stack = stack[:last]
	}
}

func (n *node) removeObserver(i int) {
	last := len(n.observers) - 1
	moved := n.observers[last]
	n.observers[i] = moved
	moved.target.sources[moved.sourceIndex].observerIndex = i
	n.observers[last] = observerEdge{}
	n.observers = n.observers[:last]
}

func (n *node) truncateSources(length int) { n.truncateSourcesKeeping(length, nil) }

func (n *node) truncateSourcesKeeping(length int, keep *node) {
	for i := len(n.sources) - 1; i >= length; i-- {
		link := n.sources[i]
		link.source.removeObserver(link.observerIndex)
		if link.source != keep && len(link.source.observers) == 0 && link.source.onUnobserved != nil {
			link.source.onUnobserved()
		}
		n.sources[i] = edge{}
		n.sources = n.sources[:i]
	}
}

func (g *Graph) dispose(n *node) {
	n.disposed = true
	n.truncateSources(0)
	n.sources = nil
	for len(n.observers) != 0 {
		i := len(n.observers) - 1
		link := n.observers[i]
		n.observers[i] = observerEdge{}
		n.observers = n.observers[:i]
		sources := link.target.sources
		index := link.sourceIndex
		copy(sources[index:], sources[index+1:])
		last := len(sources) - 1
		sources[last] = edge{}
		link.target.sources = sources[:last]
		if index < link.target.cursor {
			link.target.cursor--
		}
		for j := index; j < last; j++ {
			source := sources[j]
			source.source.observers[source.observerIndex].sourceIndex = j
		}
	}
	n.observers = nil
}
