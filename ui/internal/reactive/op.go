package reactive

// ViewInput is a source that can be used by a window's incremental operators.
type ViewInput[K comparable, V any] interface {
	resolve(*Graph) viewSource[K, V]
}

type viewReader[K comparable, V any] interface {
	viewOrder[K]
	At(int) (K, V)
	Get(K) (V, bool)
	Range(int, int, func(int, K, V) bool)
}

type viewSource[K comparable, V any] interface {
	view() viewReader[K, V]
	track(readKind, K, int)
	cursor() *Cursor[K]
}

type readKind uint8

const (
	readLength readKind = iota
	readValue
	readPosition
	readIndex
	readChanges
	readOrder
)

// OpenCursor pins an independent reader to the view's current graph snapshot.
func OpenCursor[K comparable, V any](g *Graph, input ViewInput[K, V]) *Cursor[K] {
	return input.resolve(g).cursor()
}

// RetainView keeps a mounted widget's view alive between its builds.
// The returned function releases the window-local hold.
func RetainView[K comparable, V any](g *Graph, input ViewInput[K, V]) func() {
	store, ok := input.resolve(g).(*opStore[K, V])
	if !ok {
		return func() {}
	}
	if store.onRead != nil {
		store.onRead()
	}
	store.children++
	return func() {
		store.children--
		if store.idle != nil {
			store.idle()
		}
	}
}

func ReadLen[K comparable, V any](g *Graph, input ViewInput[K, V]) int {
	s := input.resolve(g)
	s.track(readLength, *new(K), 0)
	return s.view().Len()
}

func ReadAt[K comparable, V any](g *Graph, input ViewInput[K, V], at int) (K, V) {
	s := input.resolve(g)
	k, v := s.view().At(at)
	s.track(readPosition, k, at)
	s.track(readValue, k, at)
	return k, v
}

func ReadKeyAt[K comparable, V any](g *Graph, input ViewInput[K, V], at int) K {
	s := input.resolve(g)
	k := s.view().KeyAt(at)
	s.track(readPosition, k, at)
	return k
}

// ScanKeyAt reads a key without tracking its position. Consumers that hold a
// Cursor already track the whole order, so a full scan needs no subscription
// per row.
func ScanKeyAt[K comparable, V any](g *Graph, input ViewInput[K, V], at int) K {
	return input.resolve(g).view().KeyAt(at)
}

func ReadKey[K comparable, V any](g *Graph, input ViewInput[K, V], k K) (V, bool) {
	s := input.resolve(g)
	v, ok := s.view().Get(k)
	at := -1
	if ok {
		at = 0
	}
	s.track(readValue, k, at)
	return v, ok
}

func ReadIndexOf[K comparable, V any](g *Graph, input ViewInput[K, V], k K) int {
	s := input.resolve(g)
	at := s.view().IndexOf(k)
	s.track(readIndex, k, at)
	return at
}

func ReadRange[K comparable, V any](g *Graph, input ViewInput[K, V], from, to int, fn func(int, K, V) bool) {
	s := input.resolve(g)
	view := s.view()
	if g.trackingDepth() == 0 {
		view.Range(from, to, fn)
		s.track(readLength, *new(K), 0)
		return
	}
	view.Range(from, to, func(at int, k K, v V) bool {
		s.track(readPosition, k, at)
		s.track(readValue, k, at)
		return fn(at, k, v)
	})
}

type transformer[K comparable, V any, L comparable, W any] struct {
	clearKeys func(*Graph)
	state     any
	poll      func(*Graph) (changed, reset bool)
	close     func()
	build     func(*Graph, viewReader[K, V], *opStore[L, W])
	apply     func(*Graph, viewReader[K, V], *opStore[L, W], []Change[K])
}

type operator[K comparable, V any, L comparable, W any] struct {
	src  ViewInput[K, V]
	make func() transformer[K, V, L, W]
}

type operatorHandle interface {
	release(*Graph)
}

type operatorInstance[K comparable, V any, L comparable, W any] struct {
	op            *operator[K, V, L, W]
	out           opStore[L, W]
	transformer   transformer[K, V, L, W]
	input         *Cursor[K]
	upstream      node
	callbacks     node
	refresh       func()
	cleanup       func()
	active        bool
	queued        bool
	cleanupQueued bool
	evaluating    bool
	building      bool
	rebuild       bool
}

func newOperator[K comparable, V any, L comparable, W any](src ViewInput[K, V], makeTransformer func() transformer[K, V, L, W]) ViewInput[L, W] {
	return &operator[K, V, L, W]{src: src, make: makeTransformer}
}

func (op *operator[K, V, L, W]) resolve(g *Graph) viewSource[L, W] {
	return &op.instance(g).out
}

func (op *operator[K, V, L, W]) instance(g *Graph) *operatorInstance[K, V, L, W] {
	n, ok := g.operators[op].(*operatorInstance[K, V, L, W])
	if !ok {
		n = op.create(g)
	}
	n.evaluate()
	if g.trackingDepth() == 0 && n.out.unused() {
		n.scheduleCleanup()
	}
	return n
}

func (op *operator[K, V, L, W]) create(g *Graph) *operatorInstance[K, V, L, W] {
	if g.Closed() {
		panic("reactive: operator read on closed graph")
	}
	n := &operatorInstance[K, V, L, W]{op: op, active: true, rebuild: true, transformer: op.make()}
	n.out.graph = g
	n.callbacks.uniqueSources = make(map[*node]struct{})
	n.refresh = n.evaluate
	n.cleanup = func() {
		n.cleanupQueued = false
		if n.active && !n.evaluating && n.out.unused() {
			op.release(g)
		}
	}
	idle := func() {
		if !n.active || n.cleanupQueued || n.evaluating {
			return
		}
		if len(g.stack) == 0 {
			n.cleanup()
		} else {
			n.scheduleCleanup()
		}
	}
	n.out.idle = idle
	queue := func() {
		if !n.queued {
			n.queued = true
			g.operatorWork = append(g.operatorWork, n.refresh)
		}
	}
	n.upstream.onDirty = dirtyFunc(queue)
	n.callbacks.onDirty = dirtyFunc(func() {
		if !n.building {
			n.callbacks.state = stateDirty
			queue()
		}
	})
	if g.operators == nil {
		g.operators = make(map[operatorHandle]any)
	}
	g.operators[op] = n
	return n
}

func (n *operatorInstance[K, V, L, W]) scheduleCleanup() {
	if !n.cleanupQueued {
		n.cleanupQueued = true
		g := n.out.graph
		g.operatorCleanup = append(g.operatorCleanup, n.cleanup)
	}
}

func (n *operatorInstance[K, V, L, W]) evaluate() {
	if n.evaluating {
		panic("reactive: cycle in operator dependencies")
	}
	if !n.active || (!n.rebuild && !n.queued) {
		return
	}
	n.evaluating = true
	n.queued = false
	g := n.out.graph
	finished := false
	defer func() {
		n.evaluating = false
		n.building = false
		if !finished {
			// The cursor may have advanced and the output may contain partial
			// edits. Recover from the pinned snapshot on the next read.
			n.rebuild = true
		}
	}()
	src := n.op.src.resolve(g)
	if n.input == nil {
		n.input = src.cursor()
	}
	var edits []Change[K]
	var reset, extra bool
	g.withObserver(&n.upstream, func() {
		edits, reset = n.input.Next()
		if n.transformer.poll != nil {
			var extraReset bool
			extra, extraReset = n.transformer.poll(g)
			reset = reset || extraReset
		}
	})
	for _, edit := range edits {
		if edit.Kind == Reset {
			reset = true
			break
		}
	}
	n.callbacks.confirmSources()
	g.operatorCallbacks++
	defer func() { g.operatorCallbacks-- }()
	switch {
	case n.rebuild || reset || n.callbacks.state == stateDirty:
		n.building = true
		n.out.reset()
		clear(n.callbacks.uniqueSources)
		g.withObserver(&n.callbacks, func() {
			// Clear previous row-specific edges before pulling dependencies
			// from the new pinned input.
			if n.transformer.clearKeys != nil {
				n.transformer.clearKeys(g)
			}
			n.transformer.build(g, src.view(), &n.out)
		})
		n.callbacks.state = stateClean
		n.building = false
	case len(edits) != 0 || extra:
		// Incremental updates can encounter new dependencies without
		// re-reading the dependencies of unchanged rows.
		g.withMoreSources(&n.callbacks, func() { n.transformer.apply(g, src.view(), &n.out, edits) })
	}
	n.out.publish()
	n.rebuild = false
	finished = true
}

func (op *operator[K, V, L, W]) release(g *Graph) {
	n, ok := g.operators[op].(*operatorInstance[K, V, L, W])
	if !ok {
		return
	}
	delete(g.operators, op)
	n.active = false
	g.dispose(&n.callbacks)
	g.dispose(&n.upstream)
	if n.input != nil {
		n.input.Close()
	}
	if n.transformer.clearKeys != nil {
		n.transformer.clearKeys(g)
	}
	if n.transformer.close != nil {
		n.transformer.close()
	}
}
