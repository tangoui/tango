package reactive

type childTree[K comparable, V any] struct {
	events *operator[K, V, K, struct{}]
}

type treeParent[K comparable] struct {
	key     K
	present bool
}

func newChildren[K comparable, V any](src ViewInput[K, V], parent func(K, V) (K, bool), report func(*Graph)) *childTree[K, V] {
	return &childTree[K, V]{
		events: &operator[K, V, K, struct{}]{src: src, make: func() transformer[K, V, K, struct{}] {
			s := &treeState[K, V]{parent: parent, report: report}
			return transformer[K, V, K, struct{}]{state: s, build: s.rebuild, apply: s.apply}
		}},
	}
}

func (t *childTree[K, V]) Roots() ViewInput[K, V] {
	return treeBranch[K, V]{tree: t}
}

func (t *childTree[K, V]) ChildrenOf(k K) ViewInput[K, V] {
	return treeBranch[K, V]{tree: t, parent: treeParent[K]{k, true}}
}

// Parent reads the effective parent in the current graph, including repairs
// for missing parents and cycles.
func (t *childTree[K, V]) Parent(g *Graph, k K) (K, bool) {
	_, ok := ReadKey(g, t.events, k)
	if ok {
		state := t.state(g)
		if row := state.row(k); row != nil && row.parent != 0 {
			return state.treeRow(row.parent).key, true
		}
	}
	var key K
	return key, false
}

type treeBranch[K comparable, V any] struct {
	tree   *childTree[K, V]
	parent treeParent[K]
}

func (b treeBranch[K, V]) resolve(g *Graph) viewSource[K, V] {
	return &b.tree.state(g).branch(b.parent).opStore
}

func (t *childTree[K, V]) state(g *Graph) *treeState[K, V] {
	return t.events.instance(g).transformer.state.(*treeState[K, V])
}

type treeRow[K comparable, V any] struct {
	key                             K
	wanted                          treeParent[K]
	parent                          int32
	prev, next                      int32 // In the wanted parent's list, even when orphaned.
	pathLeft, pathRight, pathParent int32
	closingEdge                     int32
	cyclic, present                 bool
	bucket                          *treeBucket[K, V]
}

// A branch's parent is shared by all its rows.
type treeBucket[K comparable, V any] struct {
	opStore[K, V]
	parent treeParent[K]
}

type treeState[K comparable, V any] struct {
	parent func(K, V) (K, bool)
	report func(*Graph)
	events *opStore[K, struct{}]
	source viewReader[K, V]
	// The source order label arena owns the tree rows. Its stable, recycled
	// int32 IDs also identify nodes in the link-cut tree.
	order        orderLabels[K, treeRow[K, V]]
	wants        map[K]int32
	branches     map[treeParent[K]]*treeBucket[K, V]
	touched      []*opStore[K, V]
	cycleCreated bool
	cycles       int
	building     bool
}

func (s *treeState[K, V]) treeRow(id int32) *treeRow[K, V] {
	return &s.order.nodes[id].meta
}

func (s *treeState[K, V]) rowID(k K) int32 {
	id := s.order.index[k]
	if id != 0 && s.treeRow(id).present {
		return id
	}
	return 0
}

func (s *treeState[K, V]) row(k K) *treeRow[K, V] {
	if id := s.rowID(k); id != 0 {
		return s.treeRow(id)
	}
	return nil
}

func (s *treeState[K, V]) branch(p treeParent[K]) *treeBucket[K, V] {
	b := s.branches[p]
	if b == nil {
		b = &treeBucket[K, V]{opStore: opStore[K, V]{small: p.present}, parent: p}
		s.branches[p] = b
		retainStore(&b.opStore, s.events, func() {
			if b.Len() == 0 && s.branches[p] == b {
				delete(s.branches, p)
			}
		})
	}
	return b
}

func (s *treeState[K, V]) children(k K) *treeBucket[K, V] {
	return s.branches[treeParent[K]{k, true}]
}

func (s *treeState[K, V]) wanted(k K, v V) treeParent[K] {
	p, ok := s.parent(k, v)
	if !ok || p != p {
		return treeParent[K]{}
	}
	return treeParent[K]{p, true}
}

func (s *treeState[K, V]) rebuild(g *Graph, in viewReader[K, V], out *opStore[K, struct{}]) {
	s.events, s.source = out, in
	s.cycles = 0
	s.building = true
	defer func() { s.building = false }()
	clear(s.touched)
	s.touched = s.touched[:0]
	if s.branches == nil {
		s.branches = make(map[treeParent[K]]*treeBucket[K, V])
	}
	s.wants = make(map[K]int32)
	keys := make([]K, in.Len())
	in.Range(0, in.Len(), func(i int, k K, _ V) bool { keys[i] = k; return true })
	s.order.load(keys)
	in.Range(0, in.Len(), func(_ int, k K, v V) bool {
		id := s.order.index[k]
		*s.treeRow(id) = treeRow[K, V]{key: k, wanted: s.wanted(k, v), present: true}
		s.register(id)
		return true
	})
	for _, k := range keys {
		s.attach(s.rowID(k))
	}
	rows := make(map[treeParent[K]][]opEntry[K, V])
	in.Range(0, in.Len(), func(_ int, k K, v V) bool {
		r := s.row(k)
		destination := s.effectiveParent(r)
		r.bucket = s.branch(destination)
		rows[destination] = append(rows[destination], opEntry[K, V]{k, v})
		return true
	})
	for p, b := range s.branches {
		b.reset()
		if items := rows[p]; len(items) != 0 {
			b.load(items)
		}
		b.publish()
		if b.Len() == 0 && b.unused() {
			delete(s.branches, p)
		}
	}
	if s.cycles != 0 && s.report != nil {
		s.report(g)
	}
}

func (s *treeState[K, V]) apply(g *Graph, in viewReader[K, V], _ *opStore[K, struct{}], edits []Change[K]) {
	s.source = in
	s.cycleCreated = false
	for _, edit := range edits {
		k := edit.Key
		switch edit.Kind {
		case Inserted:
			s.order.insert(edit.To, k)
			if v, ok := in.Get(k); ok {
				id := s.order.index[k]
				r := s.treeRow(id)
				*r = treeRow[K, V]{key: k, wanted: s.wanted(k, v), present: true}
				s.register(id)
				s.attach(id)
				s.relocate(r)
				for child := s.wants[k]; child != 0; child = s.treeRow(child).next {
					if s.treeRow(child).parent == 0 {
						s.link(child, id)
					}
				}
			}
		case Removed:
			if id := s.rowID(k); id != 0 {
				r := s.treeRow(id)
				s.unlink(id)
				s.unregister(id)
				for child := s.wants[k]; child != 0; child = s.treeRow(child).next {
					s.unlink(child)
				}
				s.unplace(r)
				s.emit(Removed, k)
			}
			s.order.remove(k, edit.From)
		case Updated:
			v, ok := in.Get(k)
			if !ok {
				continue
			}
			id := s.rowID(k)
			r := s.treeRow(id)
			if wanted := s.wanted(k, v); wanted != r.wanted {
				s.unlink(id)
				s.unregister(id)
				r.wanted = wanted
				s.register(id)
				s.attach(id)
				s.relocate(r)
			}
			s.changeValue(r, v)
		case Moved:
			s.order.move(k, edit.From, edit.To)
			if r := s.row(k); r != nil {
				b := r.bucket
				from, to := b.tree.reposition(b.rowID(k), s.before(k))
				if from != to {
					s.touch(&b.opStore)
					b.record(Change[K]{Kind: Moved, Key: k, From: from, To: to})
					s.events.record(Change[K]{Kind: Moved, Key: k, From: from, To: to})
				}
			}
		}
	}
	for _, b := range s.touched {
		b.publish()
		if b.Len() == 0 {
			b.idle()
		}
	}
	clear(s.touched)
	s.touched = s.touched[:0]
	if s.cycleCreated && s.report != nil {
		s.report(g)
	}
}

func (s *treeState[K, V]) attach(id int32) {
	r := s.treeRow(id)
	if r.wanted.present {
		if parent := s.rowID(r.wanted.key); parent != 0 {
			s.link(id, parent)
		}
	}
}

func (s *treeState[K, V]) register(id int32) {
	r := s.treeRow(id)
	if !r.wanted.present {
		return
	}
	r.next = s.wants[r.wanted.key]
	if r.next != 0 {
		s.treeRow(r.next).prev = id
	}
	s.wants[r.wanted.key] = id
}

func (s *treeState[K, V]) unregister(id int32) {
	r := s.treeRow(id)
	if !r.wanted.present {
		return
	}
	if r.prev != 0 {
		s.treeRow(r.prev).next = r.next
	} else if r.next != 0 {
		s.wants[r.wanted.key] = r.next
	} else {
		delete(s.wants, r.wanted.key)
	}
	if r.next != 0 {
		s.treeRow(r.next).prev = r.prev
	}
	r.prev, r.next = 0, 0
}

func (s *treeState[K, V]) effectiveParent(r *treeRow[K, V]) treeParent[K] {
	if r.parent == 0 || r.cyclic {
		return treeParent[K]{}
	}
	return treeParent[K]{s.treeRow(r.parent).key, true}
}

func (s *treeState[K, V]) before(k K) func(opEntry[K, V]) bool {
	label := s.order.label(k)
	return func(other opEntry[K, V]) bool { return s.order.label(other.key) < label }
}

func (s *treeState[K, V]) relocate(r *treeRow[K, V]) {
	if s.building {
		return
	}
	p := s.effectiveParent(r)
	previous := r.bucket
	if previous != nil && p == previous.parent {
		return
	}
	v, ok := s.source.Get(r.key)
	if previous != nil {
		if !ok {
			v, _ = previous.Get(r.key)
		}
		s.unplace(r)
	}
	b := s.branch(p)
	s.touch(&b.opStore)
	b.insert(b.tree.lowerBound(s.before(r.key)), r.key, v)
	r.bucket = b
	if p.present && b.Len() == 1 {
		s.emit(Updated, p.key)
	}
	if previous == nil {
		s.emit(Inserted, r.key)
	} else {
		s.emit(Moved, r.key)
	}
}

func (s *treeState[K, V]) unplace(r *treeRow[K, V]) {
	b := r.bucket
	s.touch(&b.opStore)
	b.remove(r.key)
	if b.parent.present && b.Len() == 0 {
		s.emit(Updated, b.parent.key)
	}
	r.bucket = nil
}

func (s *treeState[K, V]) changeValue(r *treeRow[K, V], v V) {
	s.touch(&r.bucket.opStore)
	r.bucket.update(r.key, v)
	s.emit(Updated, r.key)
}

func (s *treeState[K, V]) emit(kind ChangeKind, k K) {
	s.events.record(Change[K]{Kind: kind, Key: k, From: -1, To: -1})
}

func (s *treeState[K, V]) touch(b *opStore[K, V]) {
	if len(b.pending) == 0 {
		s.touched = append(s.touched, b)
	}
}
