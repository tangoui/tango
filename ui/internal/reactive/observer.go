package reactive

import (
	"cmp"
	"errors"
	"slices"
)

// ErrCascadeLimit reports that dirty observers remain after the last round.
var ErrCascadeLimit = errors.New("reactive: cascade did not settle")

// Observer is a tracked callback scheduled on its graph's goroutine.
type Observer struct {
	node
	graph      *Graph
	run        ObserverTask
	depth      int
	seq        uint64
	queueIndex int // -1 when absent from the dirty queue
	liveIndex  int // index in the graph's compact registry
	running    bool
}

// ObserverTask runs work owned by an observer. Stateful callers can pass
// their existing object without allocating a closure per registration.
type ObserverTask interface{ RunObserver() }

type observerFunc func()

func (fn observerFunc) RunObserver() { fn() }

// ObserverCount returns the number of live observers on the owning goroutine.
func (g *Graph) ObserverCount() int { return len(g.observers) }

// HasDirty reports whether any observers are queued on the owning goroutine.
func (g *Graph) HasDirty() bool { return len(g.dirty) != 0 }

// NewObserver creates an observer. Call Run to establish its dependencies.
func (g *Graph) NewObserver(depth int, run func()) *Observer {
	return g.NewTaskObserver(depth, observerFunc(run))
}

func (g *Graph) NewTaskObserver(depth int, run ObserverTask) *Observer {
	o := new(Observer)
	g.initObserver(o, depth, run)
	return o
}

// InitObserver initializes caller-owned, zero-value observer storage.
func (g *Graph) InitObserver(o *Observer, depth int, run func()) {
	g.initObserver(o, depth, observerFunc(run))
}

// Reuse initializes a disposed observer for a new lifetime. The caller must
// have released all references to its previous registration and dirty batch.
func (o *Observer) Reuse(depth int, run func()) {
	o.ReuseTask(depth, observerFunc(run))
}

func (o *Observer) ReuseTask(depth int, run ObserverTask) {
	o.graph.initObserver(o, depth, run)
}

// DisposedObserver provides a retired handle for an owner whose observer
// storage was recycled. Its scheduling methods are no-ops.
func DisposedObserver() *Observer { return &disposedObserver }

var disposedObserver = Observer{node: node{disposed: true}}

func (g *Graph) initObserver(o *Observer, depth int, run ObserverTask) {
	*o = Observer{graph: g, run: run, depth: depth, seq: g.nextSeq, queueIndex: -1}
	if g.Closed() {
		o.disposed = true
		o.run = nil
		return
	}
	g.nextSeq++
	o.onDirty = o
	o.liveIndex = len(g.observers)
	g.observers = append(g.observers, o)
}

func (o *Observer) dirty() { o.graph.enqueueObserver(o) }

// Run executes the callback and refreshes its dependencies.
func (o *Observer) Run() {
	if o.disposed || o.graph.Closed() || o.running {
		return
	}
	o.graph.removeQueued(o)
	o.running = true
	defer func() { o.running = false }()
	token := o.graph.beginRun(&o.node)
	defer o.graph.endRun(&o.node, token)
	o.run.RunObserver()
}

// TrackMore attributes deferred reads to an observer's current run.
// The next Run refreshes both the immediate and deferred dependencies.
func (o *Observer) TrackMore(fn func()) {
	g := o.graph
	if o.disposed || g.Closed() {
		return
	}
	if len(g.stack) != 0 && g.stack[len(g.stack)-1] == &o.node {
		fn()
		return
	}
	cursor := o.cursor
	o.cursor = len(o.sources)
	g.stack = append(g.stack, &o.node)
	defer g.endRun(&o.node, runToken{cursor: cursor})
	fn()
}

// Dirty reports whether the observer needs to rerun or confirm its sources.
func (o *Observer) Dirty() bool {
	return !o.disposed && !o.graph.Closed() && o.state != stateClean
}

// HasSources reports whether the observer recorded dependencies.
func (o *Observer) HasSources() bool { return len(o.sources) != 0 }

// MarkDirty schedules the observer for another run.
func (o *Observer) MarkDirty() {
	if o.disposed || o.graph.Closed() {
		return
	}
	o.state = stateDirty
	o.graph.enqueueObserver(o)
}

// Dispose removes the observer and its subscriptions.
func (o *Observer) Dispose() {
	if o.disposed {
		return
	}
	g := o.graph
	g.removeQueued(o)
	g.dispose(&o.node)
	last := len(g.observers) - 1
	moved := g.observers[last]
	g.observers[o.liveIndex] = moved
	moved.liveIndex = o.liveIndex
	g.observers[last] = nil
	g.observers = g.observers[:last]
	o.onDirty = nil
	o.run = nil
}

func (g *Graph) enqueueObserver(o *Observer) {
	if o.queueIndex < 0 {
		o.queueIndex = len(g.dirty)
		g.dirty = append(g.dirty, o)
	}
}

func (g *Graph) removeQueued(o *Observer) {
	if o.queueIndex < 0 {
		return
	}
	last := len(g.dirty) - 1
	moved := g.dirty[last]
	g.dirty[o.queueIndex] = moved
	moved.queueIndex = o.queueIndex
	g.dirty[last] = nil
	g.dirty = g.dirty[:last]
	o.queueIndex = -1
}

// TakeDirty clears the dirty queue and returns observers with confirmed changes,
// ordered by depth and then creation order.
func (g *Graph) TakeDirty() []*Observer {
	batch := g.dirty
	g.dirty = nil
	return g.takeDirty(batch)
}

// TakeDirtyInto writes the dirty batch into scratch, reusing the graph's queue.
// Scratch belongs to the caller and can be reused after running the batch.
func (g *Graph) TakeDirtyInto(scratch []*Observer) []*Observer {
	batch := append(scratch[:0], g.dirty...)
	clear(g.dirty)
	g.dirty = g.dirty[:0]
	return g.takeDirty(batch)
}

func (g *Graph) takeDirty(batch []*Observer) []*Observer {
	for _, o := range batch {
		o.queueIndex = -1
	}
	slices.SortFunc(batch, func(a, b *Observer) int {
		if byDepth := cmp.Compare(a.depth, b.depth); byDepth != 0 {
			return byDepth
		}
		return cmp.Compare(a.seq, b.seq)
	})

	read, ready := 0, 0
	defer func() {
		// A panic while confirming a computed leaves this work available.
		if read < len(batch) {
			g.requeue(batch[:ready])
			g.requeue(batch[read:])
		}
	}()
	for read < len(batch) {
		o := batch[read]
		if o.Dirty() {
			o.confirmSources()
			if o.Dirty() {
				batch[ready] = o
				ready++
			}
		}
		read++
	}
	clear(batch[ready:])
	return batch[:ready]
}

func (g *Graph) requeue(batch []*Observer) {
	for _, o := range batch {
		if o.Dirty() {
			g.enqueueObserver(o)
		}
	}
}

// Settle drains work in successive rounds. A round counts only when there
// are observers to run. Pending observers survive an exhausted limit.
func (g *Graph) Settle(limit int, run func(o *Observer)) (rounds int, err error) {
	for {
		g.Drain()
		batch := g.TakeDirty()
		if len(batch) == 0 {
			g.inboxMu.Lock()
			empty := len(g.inbox) == 0
			g.inboxMu.Unlock()
			if empty && len(g.dirty) == 0 {
				return rounds, nil
			}
			continue
		}
		if rounds >= limit {
			g.requeue(batch)
			return rounds, ErrCascadeLimit
		}
		rounds++
		g.runBatch(batch, run)
	}
}

func (g *Graph) runBatch(batch []*Observer, run func(*Observer)) {
	defer func() { g.requeue(batch) }()
	for len(batch) != 0 {
		o := batch[0]
		if o.Dirty() {
			run(o)
		}
		batch = batch[1:]
	}
}

// HasPendingWork reports queued observer or inbox work on the owning goroutine.
func (g *Graph) HasPendingWork() bool {
	if g.HasDirty() {
		return true
	}
	g.inboxMu.Lock()
	defer g.inboxMu.Unlock()
	return len(g.inbox) != 0
}
