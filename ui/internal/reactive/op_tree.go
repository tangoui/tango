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
		if row := t.state(g).row(k); row != nil && row.parent != nil {
			return row.parent.key, true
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
	return b.tree.state(g).branch(b.parent)
}

func (t *childTree[K, V]) state(g *Graph) *treeState[K, V] {
	return t.events.instance(g).transformer.state.(*treeState[K, V])
}

type treeRow[K comparable, V any] struct {
	key                             K
	wanted                          treeParent[K]
	parent                          *treeRow[K, V]
	prev, next                      *treeRow[K, V] // In the wanted parent's list, even when orphaned.
	pathLeft, pathRight, pathParent *treeRow[K, V]
	closingEdge                     *treeRow[K, V]
	cyclic                          bool
	bucket                          *opStore[K, V]
	destination                     treeParent[K]
}

type treeState[K comparable, V any] struct {
	parent       func(K, V) (K, bool)
	report       func(*Graph)
	events       *opStore[K, struct{}]
	source       viewReader[K, V]
	order        orderLabels[K, *treeRow[K, V]]
	wants        map[K]*treeRow[K, V]
	branches     map[treeParent[K]]*opStore[K, V]
	touched      []*opStore[K, V]
	cycleCreated bool
	cycles       int
	building     bool
}

func (s *treeState[K, V]) row(k K) *treeRow[K, V] {
	return s.order.row(k).meta
}

func (s *treeState[K, V]) branch(p treeParent[K]) *opStore[K, V] {
	b := s.branches[p]
	if b == nil {
		b = &opStore[K, V]{small: p.present}
		s.branches[p] = b
		retainStore(b, s.events, func() {
			if b.Len() == 0 && s.branches[p] == b {
				delete(s.branches, p)
			}
		})
	}
	return b
}

func (s *treeState[K, V]) children(k K) *opStore[K, V] {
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
		s.branches = make(map[treeParent[K]]*opStore[K, V])
	}
	s.wants = make(map[K]*treeRow[K, V])
	keys := make([]K, in.Len())
	in.Range(0, in.Len(), func(i int, k K, _ V) bool { keys[i] = k; return true })
	s.order.load(keys)
	in.Range(0, in.Len(), func(_ int, k K, v V) bool {
		r := &treeRow[K, V]{key: k, wanted: s.wanted(k, v)}
		s.order.row(k).meta = r
		s.register(r)
		return true
	})
	for _, k := range keys {
		r := s.row(k)
		if r.wanted.present {
			if p := s.row(r.wanted.key); p != nil {
				s.link(r, p)
			}
		}
	}
	rows := make(map[treeParent[K]][]opEntry[K, V])
	in.Range(0, in.Len(), func(_ int, k K, v V) bool {
		r := s.row(k)
		r.destination = r.effectiveParent()
		r.bucket = s.branch(r.destination)
		rows[r.destination] = append(rows[r.destination], opEntry[K, V]{k, v})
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
				r := &treeRow[K, V]{key: k, wanted: s.wanted(k, v)}
				s.order.row(k).meta = r
				s.register(r)
				s.attach(r)
				s.relocate(r)
				for child := s.wants[k]; child != nil; child = child.next {
					if child.parent == nil {
						s.link(child, r)
					}
				}
			}
		case Removed:
			if r := s.row(k); r != nil {
				s.unlink(r)
				s.unregister(r)
				for child := s.wants[k]; child != nil; child = child.next {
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
			r := s.row(k)
			if wanted := s.wanted(k, v); wanted != r.wanted {
				s.unlink(r)
				s.unregister(r)
				r.wanted = wanted
				s.register(r)
				s.attach(r)
				s.relocate(r)
			}
			s.changeValue(r, v)
		case Moved:
			s.order.move(k, edit.From, edit.To)
			if r := s.row(k); r != nil {
				b := r.bucket
				from, to := b.tree.reposition(b.rowID(k), s.before(k))
				if from != to {
					s.touch(b)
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

func (s *treeState[K, V]) attach(r *treeRow[K, V]) {
	if r.wanted.present {
		if p := s.row(r.wanted.key); p != nil {
			s.link(r, p)
		}
	}
}

func (s *treeState[K, V]) register(r *treeRow[K, V]) {
	if !r.wanted.present {
		return
	}
	r.next = s.wants[r.wanted.key]
	if r.next != nil {
		r.next.prev = r
	}
	s.wants[r.wanted.key] = r
}

func (s *treeState[K, V]) unregister(r *treeRow[K, V]) {
	if !r.wanted.present {
		return
	}
	if r.prev != nil {
		r.prev.next = r.next
	} else if r.next != nil {
		s.wants[r.wanted.key] = r.next
	} else {
		delete(s.wants, r.wanted.key)
	}
	if r.next != nil {
		r.next.prev = r.prev
	}
	r.prev, r.next = nil, nil
}

func (r *treeRow[K, V]) effectiveParent() treeParent[K] {
	if r.parent == nil || r.cyclic {
		return treeParent[K]{}
	}
	return treeParent[K]{r.parent.key, true}
}

func (s *treeState[K, V]) before(k K) func(opEntry[K, V]) bool {
	label := s.order.label(k)
	return func(other opEntry[K, V]) bool { return s.order.label(other.key) < label }
}

func (s *treeState[K, V]) relocate(r *treeRow[K, V]) {
	if s.building {
		return
	}
	p := r.effectiveParent()
	previous := r.bucket
	if previous != nil && p == r.destination {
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
	s.touch(b)
	b.insert(b.tree.lowerBound(s.before(r.key)), r.key, v)
	r.bucket, r.destination = b, p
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
	s.touch(b)
	b.remove(r.key)
	if r.destination.present && b.Len() == 0 {
		s.emit(Updated, r.destination.key)
	}
	r.bucket = nil
}

func (s *treeState[K, V]) changeValue(r *treeRow[K, V], v V) {
	s.touch(r.bucket)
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
