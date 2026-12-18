package reactive

// orderTree is an implicit AVL tree. Stable, recycled indexes let reverse
// lookups survive rotations without allocating a separate object per row.
type orderTree[T any] struct {
	nodes   []orderRow[T] // index 0 is the empty subtree
	heights []uint8       // an int32-indexed AVL tree has height < 47
	root    int32
	free    int32
	measure func(T) weightPair
	combine func(weightPair, weightPair, weightPair) weightPair
	weights []weightPair
}

type orderRow[T any] struct {
	item                T
	left, right, parent int32
	size                int32
}

type weightPair struct {
	total, selected int32
}

func (a weightPair) add(b weightPair) weightPair {
	return weightPair{a.total + b.total, a.selected + b.selected}
}

func (t *orderTree[T]) load(items []T) {
	t.nodes = make([]orderRow[T], len(items)+1)
	t.heights = make([]uint8, len(t.nodes))
	t.free = 0
	if t.measure != nil {
		t.weights = make([]weightPair, len(t.nodes))
	}
	t.root = t.loadUnder(items, 0, len(items), 0)
}

func (t *orderTree[T]) loadUnder(items []T, from, to int, parent int32) int32 {
	if from == to {
		return 0
	}
	mid := from + (to-from)/2
	i := int32(mid + 1)
	t.nodes[i] = orderRow[T]{
		item:   items[mid],
		left:   t.loadUnder(items, from, mid, i),
		right:  t.loadUnder(items, mid+1, to, i),
		parent: parent,
	}
	t.recount(i)
	return i
}

func (t *orderTree[T]) size(i int32) int {
	if i == 0 {
		return 0
	}
	return int(t.nodes[i].size)
}

func (t *orderTree[T]) height(i int32) int32 {
	if i == 0 {
		return 0
	}
	return int32(t.heights[i])
}

func (t *orderTree[T]) locate(at int) int32 {
	if at < 0 || at >= t.size(t.root) {
		panic("reactive: view index out of range")
	}
	for i := t.root; ; {
		n := &t.nodes[i]
		left := t.size(n.left)
		switch {
		case at < left:
			i = n.left
		case at > left:
			i, at = n.right, at-left-1
		default:
			return i
		}
	}
}

func (t *orderTree[T]) rank(i int32) int {
	at := t.size(t.nodes[i].left)
	for p := t.nodes[i].parent; p != 0; p = t.nodes[i].parent {
		if t.nodes[p].right == i {
			at += t.size(t.nodes[p].left) + 1
		}
		i = p
	}
	return at
}

func (t *orderTree[T]) insert(at int, item T) int32 {
	if at < 0 || at > t.size(t.root) {
		panic("reactive: invalid view insert")
	}
	if t.nodes == nil {
		t.nodes = make([]orderRow[T], 1)
		t.heights = make([]uint8, 1)
		if t.measure != nil {
			t.weights = make([]weightPair, 1)
		}
	}
	i := t.free
	if i != 0 {
		t.free = t.nodes[i].left
		t.nodes[i] = orderRow[T]{item: item, size: 1}
	} else {
		i = int32(len(t.nodes))
		t.nodes = append(t.nodes, orderRow[T]{item: item, size: 1})
		t.heights = append(t.heights, 0)
	}
	t.heights[i] = 1
	if t.measure != nil {
		if int(i) == len(t.weights) {
			t.weights = append(t.weights, weightPair{})
		}
		t.weights[i] = t.measure(item)
	}
	t.attach(at, i)
	return i
}

func (t *orderTree[T]) attach(at int, i int32) {
	t.root = t.insertUnder(t.root, at, i)
	t.nodes[t.root].parent = 0
}

func (t *orderTree[T]) insertUnder(root int32, at int, i int32) int32 {
	if root == 0 {
		return i
	}
	n := &t.nodes[root]
	if left := t.size(n.left); at <= left {
		n.left = t.insertUnder(n.left, at, i)
		t.nodes[n.left].parent = root
	} else {
		n.right = t.insertUnder(n.right, at-left-1, i)
		t.nodes[n.right].parent = root
	}
	return t.balance(root)
}

func (t *orderTree[T]) detach(at int) int32 {
	var removed int32
	t.root, removed = t.deleteUnder(t.root, at)
	if t.root != 0 {
		t.nodes[t.root].parent = 0
	}
	t.nodes[removed] = orderRow[T]{item: t.nodes[removed].item, size: 1}
	t.heights[removed] = 1
	if t.measure != nil {
		t.weights[removed] = t.measure(t.nodes[removed].item)
	}
	return removed
}

func (t *orderTree[T]) deleteUnder(root int32, at int) (int32, int32) {
	n := &t.nodes[root]
	left := t.size(n.left)
	var removed int32
	switch {
	case at < left:
		n.left, removed = t.deleteUnder(n.left, at)
		if n.left != 0 {
			t.nodes[n.left].parent = root
		}
	case at > left:
		n.right, removed = t.deleteUnder(n.right, at-left-1)
		if n.right != 0 {
			t.nodes[n.right].parent = root
		}
	case n.left == 0:
		return n.right, root
	case n.right == 0:
		return n.left, root
	default:
		right, next := t.deleteUnder(n.right, 0)
		t.nodes[next].left, t.nodes[next].right = n.left, right
		t.nodes[n.left].parent = next
		if right != 0 {
			t.nodes[right].parent = next
		}
		root, removed = next, root
	}
	return t.balance(root), removed
}

func (t *orderTree[T]) recount(i int32) {
	n := &t.nodes[i]
	n.size = int32(t.size(n.left)+t.size(n.right)) + 1
	t.heights[i] = uint8(max(t.height(n.left), t.height(n.right)) + 1)
	if t.measure != nil {
		left, own, right := t.weights[n.left], t.measure(n.item), t.weights[n.right]
		if t.combine == nil {
			t.weights[i] = left.add(own).add(right)
		} else {
			t.weights[i] = t.combine(left, own, right)
		}
	}
}

func (t *orderTree[T]) balance(i int32) int32 {
	n := &t.nodes[i]
	switch t.height(n.left) - t.height(n.right) {
	case 2:
		child := &t.nodes[n.left]
		if t.height(child.right) > t.height(child.left) {
			n.left = t.rotateLeft(n.left)
			t.nodes[n.left].parent = i
		}
		return t.rotateRight(i)
	case -2:
		child := &t.nodes[n.right]
		if t.height(child.left) > t.height(child.right) {
			n.right = t.rotateRight(n.right)
			t.nodes[n.right].parent = i
		}
		return t.rotateLeft(i)
	}
	t.recount(i)
	return i
}

func (t *orderTree[T]) rotateLeft(i int32) int32 {
	n := &t.nodes[i]
	j := n.right
	r := &t.nodes[j]
	n.right, r.left = r.left, i
	if n.right != 0 {
		t.nodes[n.right].parent = i
	}
	r.parent, n.parent = n.parent, j
	t.recount(i)
	t.recount(j)
	return j
}

func (t *orderTree[T]) rotateRight(i int32) int32 {
	n := &t.nodes[i]
	j := n.left
	l := &t.nodes[j]
	n.left, l.right = l.right, i
	if n.left != 0 {
		t.nodes[n.left].parent = i
	}
	l.parent, n.parent = n.parent, j
	t.recount(i)
	t.recount(j)
	return j
}

func (t *orderTree[T]) visit(i int32, base, from, to int, fn func(int, T) bool) bool {
	if i == 0 || from == to {
		return true
	}
	n := &t.nodes[i]
	at := base + t.size(n.left)
	return (from >= at || t.visit(n.left, base, from, to, fn)) &&
		(at < from || at >= to || fn(at, n.item)) &&
		(to <= at+1 || t.visit(n.right, at+1, from, to, fn))
}

type sharedRowIndex[K comparable] struct {
	lookup func(K) int32
	bind   func(K, int32)
}

type opEntry[K comparable, V any] struct {
	key K
	val V
}

// opStore holds a window's current result and the edits since its last publish.
type opStore[K comparable, V any] struct {
	tree  orderTree[opEntry[K, V]]
	index map[K]int32
	small bool
	// GroupBy already has a key index spanning all its buckets.
	sharedIndex *sharedRowIndex[K]
	// A filter can keep its output as a stable projection of an upstream view.
	projection viewReader[K, V]
	// Most sibling stores are never observed. Allocate dependency metadata
	// only when a tracked read reaches this store.
	graph    *Graph
	deps     *viewDeps[K]
	readers  map[*logReader]struct{}
	log      changeLog[K]
	pending  []Change[K]
	end      uint64
	oldLen   int
	idle     func()
	onRead   func()
	children int
}

func (s *opStore[K, V]) Len() int { return s.tree.size(s.tree.root) }
func (s *opStore[K, V]) At(at int) (K, V) {
	row := s.tree.nodes[s.tree.locate(at)].item
	return row.key, row.val
}
func (s *opStore[K, V]) KeyAt(at int) K { return s.tree.nodes[s.tree.locate(at)].item.key }

// Small sibling lists use their existing arena as the index. Promote once
// the bound is exceeded so key lookups never scan an unbounded list.
const smallStoreLimit = 16

func (s *opStore[K, V]) rowID(k K) int32 {
	if s.sharedIndex != nil {
		return s.sharedIndex.lookup(k)
	}
	if s.index != nil || !s.small {
		return s.index[k]
	}
	for i := 1; i < len(s.tree.nodes); i++ {
		n := &s.tree.nodes[i]
		if n.size != 0 && n.item.key == k {
			return int32(i)
		}
	}
	return 0
}

func (s *opStore[K, V]) buildIndex(size int) {
	if s.sharedIndex == nil {
		s.index = make(map[K]int32, size)
	}
	for i := 1; i < len(s.tree.nodes); i++ {
		n := &s.tree.nodes[i]
		if n.size != 0 {
			if s.sharedIndex != nil {
				s.sharedIndex.bind(n.item.key, int32(i))
			} else {
				s.index[n.item.key] = int32(i)
			}
		}
	}
}

func (s *opStore[K, V]) Get(k K) (V, bool) {
	if i := s.rowID(k); i != 0 {
		return s.tree.nodes[i].item.val, true
	}
	var zero V
	return zero, false
}
func (s *opStore[K, V]) IndexOf(k K) int {
	if i := s.rowID(k); i != 0 {
		return s.tree.rank(i)
	}
	return -1
}
func (s *opStore[K, V]) Range(from, to int, fn func(int, K, V) bool) {
	if from < 0 || to < from || to > s.Len() {
		panic("reactive: bad view range")
	}
	s.tree.visit(s.tree.root, 0, from, to, func(i int, entry opEntry[K, V]) bool {
		return fn(i, entry.key, entry.val)
	})
}

func (s *opStore[K, V]) view() viewReader[K, V] {
	if s.projection != nil {
		return s.projection
	}
	return s
}

// load initializes a store during a rebuild in linear time.
func (s *opStore[K, V]) load(rows []opEntry[K, V]) {
	s.tree.load(rows)
	if s.small && len(rows) <= smallStoreLimit {
		s.index = nil
	} else {
		s.buildIndex(len(rows))
	}
}

func (s *opStore[K, V]) insert(at int, k K, v V) {
	if k != k || s.rowID(k) != 0 {
		panic("reactive: invalid view key")
	}
	if s.sharedIndex == nil && s.index == nil && (!s.small || s.Len() == smallStoreLimit) {
		s.buildIndex(s.Len() + 1)
	}
	id := s.tree.insert(at, opEntry[K, V]{k, v})
	if s.sharedIndex != nil {
		s.sharedIndex.bind(k, id)
	} else if s.index != nil {
		s.index[k] = id
	}
	s.record(Change[K]{Kind: Inserted, Key: k, From: -1, To: at})
}

func (s *opStore[K, V]) update(k K, v V) {
	i := s.rowID(k)
	if i == 0 {
		panic("reactive: missing view key")
	}
	s.tree.nodes[i].item.val = v
	// Positions on value-only edits are optional in operator logs.
	s.record(Change[K]{Kind: Updated, Key: k, From: -1, To: -1})
}

func (s *opStore[K, V]) remove(k K) {
	i := s.rowID(k)
	at := s.tree.rank(i)
	s.tree.detach(at)
	s.tree.nodes[i] = orderRow[opEntry[K, V]]{left: s.tree.free}
	s.tree.free = i
	if s.sharedIndex != nil {
		s.sharedIndex.bind(k, 0)
	} else {
		delete(s.index, k)
	}
	s.record(Change[K]{Kind: Removed, Key: k, From: at, To: -1})
}

func (s *opStore[K, V]) move(k K, to int) {
	i := s.rowID(k)
	from := s.tree.rank(i)
	if from == to {
		return
	}
	s.tree.detach(from)
	s.tree.attach(to, i)
	s.record(Change[K]{Kind: Moved, Key: k, From: from, To: to})
}

func (s *opStore[K, V]) reset() {
	s.tree = orderTree[opEntry[K, V]]{}
	s.index = nil
	clear(s.pending)
	s.pending = append(s.pending[:0], Change[K]{Kind: Reset, From: -1, To: -1})
}

func (s *opStore[K, V]) record(edit Change[K]) {
	if len(s.pending) == 0 || s.pending[0].Kind != Reset {
		s.pending = append(s.pending, edit)
	}
}

func (s *opStore[K, V]) publish() {
	if len(s.pending) == 0 {
		return
	}
	view := s.view()
	defer func() {
		clear(s.pending)
		s.pending = s.pending[:0]
		if cap(s.pending) > 4096 {
			s.pending = nil
		}
		s.oldLen = view.Len()
	}()
	oldEnd := s.end
	s.end += uint64(len(s.pending))
	orderChanged := false
	for _, edit := range s.pending {
		if edit.Kind != Updated {
			orderChanged = true
			break
		}
	}
	if !orderChanged {
		advanceOrderReaders(s.readers, oldEnd, s.end)
	}
	s.trim()
	if s.log.start < s.end {
		for _, edit := range s.pending {
			s.log.append(edit)
		}
	}
	if s.deps == nil {
		return
	}
	s.deps.dirty(s.deps.changes)
	if s.pending[0].Kind == Reset {
		s.deps.invalidateAll(view)
		return
	}
	if s.oldLen != view.Len() {
		s.deps.dirty(s.deps.length)
	}
	s.deps.invalidateChanges(view, s.pending, nil)
}

func (s *opStore[K, V]) trim() {
	cutoff := s.end
	threshold := uint64(max(4096, s.view().Len()/4))
	for reader := range s.readers {
		if reader.next >= s.log.start && s.end-reader.next <= threshold {
			cutoff = min(cutoff, reader.next)
		}
	}
	s.log.discardTo(cutoff)
}

func (s *opStore[K, V]) unused() bool {
	return (s.deps == nil || s.deps.empty()) && len(s.readers) == 0 && s.children == 0
}

// retainStore keeps a multi-output operator alive while a child store is in use.
func retainStore[K comparable, V any, L comparable, W any](child *opStore[K, V], owner *opStore[L, W], unused func()) {
	held := false
	child.graph = owner.graph
	child.onRead = func() {
		if !held {
			owner.children++
			held = true
		}
	}
	child.idle = func() {
		if !child.unused() {
			return
		}
		unused()
		if held {
			held = false
			owner.children--
			owner.idle()
		}
	}
}

func (s *opStore[K, V]) cursor() *Cursor[K] {
	if s.onRead != nil {
		s.onRead()
	}
	r := &logReader{next: s.end}
	if s.readers == nil {
		s.readers = make(map[*logReader]struct{})
	}
	s.readers[r] = struct{}{}
	var scratch []Change[K]
	return &Cursor[K]{next: func(kind readKind) ([]Change[K], bool) {
		if _, ok := s.readers[r]; !ok {
			return nil, false
		}
		s.track(kind, *new(K), 0)
		r.orderOnly = kind == readOrder
		clear(scratch)
		from := r.next
		r.next = s.end
		if from < s.log.start {
			s.trim()
			return nil, true
		}
		scratch = append(scratch[:0], make([]Change[K], s.end-from)...)
		s.log.copyTo(scratch, from)
		if r.orderOnly {
			scratch = orderChanges(scratch)
		}
		s.trim()
		return scratch, false
	}, close: func() {
		delete(s.readers, r)
		scratch = nil
		s.trim()
		if s.idle != nil {
			s.idle()
		}
	}}
}

func (s *opStore[K, V]) track(kind readKind, k K, at int) {
	if s.onRead != nil {
		if s.graph.trackingDepth() == 0 {
			if s.Len() == 0 {
				s.idle()
			}
			return
		}
		s.onRead()
	}
	if s.graph.trackingDepth() == 0 {
		return
	}
	if s.deps == nil {
		s.deps = &viewDeps[K]{graph: s.graph, onIdle: s.idle}
	}
	s.deps.track(s.view(), kind, k, at)
}
