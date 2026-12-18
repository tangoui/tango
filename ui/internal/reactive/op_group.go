package reactive

import "slices"

type grouping[K comparable, V any, G comparable, W any] struct {
	operator *operator[K, V, G, W]
	key      func(K, V) G
	compare  func(G, G) int
	value    func(G, ViewInput[K, V]) W
}

func newGroupBy[K comparable, V any, G comparable, W any](src ViewInput[K, V], key func(K, V) G, compare func(G, G) int, value func(G, ViewInput[K, V]) W) ViewInput[G, W] {
	group := &grouping[K, V, G, W]{key: key, compare: compare, value: value}
	group.operator = &operator[K, V, G, W]{src: src, make: func() transformer[K, V, G, W] {
		s := &groupState[K, V, G, W]{group: group, buckets: make(map[G]*groupBucket[G, K, V])}
		return transformer[K, V, G, W]{state: s, build: s.rebuild, apply: s.apply}
	}}
	return group.operator
}

type groupItems[K comparable, V any, G comparable, W any] struct {
	group *grouping[K, V, G, W]
	key   G
}

func (items groupItems[K, V, G, W]) resolve(g *Graph) viewSource[K, V] {
	instance := items.group.operator.instance(g)
	state := instance.transformer.state.(*groupState[K, V, G, W])
	return &state.bucket(items.key).store
}

type groupBucket[G comparable, K comparable, V any] struct {
	key     G
	first   K
	store   opStore[K, V]
	touched bool
}

type groupState[K comparable, V any, G comparable, W any] struct {
	group   *grouping[K, V, G, W]
	outer   *opStore[G, W]
	order   orderLabels[K, *groupBucket[G, K, V]]
	buckets map[G]*groupBucket[G, K, V]
	touched []*groupBucket[G, K, V]
}

func (s *groupState[K, V, G, W]) bucket(key G) *groupBucket[G, K, V] {
	bucket := s.buckets[key]
	if bucket != nil {
		return bucket
	}
	if key != key {
		panic("reactive: non-reflexive group key")
	}
	bucket = &groupBucket[G, K, V]{key: key}
	bucket.store.sharedIndex = &sharedRowIndex[K]{
		lookup: func(k K) int32 {
			row := s.order.row(k)
			if row.meta == bucket {
				return row.memberID
			}
			return 0
		},
		bind: func(k K, id int32) {
			s.order.row(k).memberID = id
		},
	}
	s.buckets[key] = bucket
	retainStore(&bucket.store, s.outer, func() {
		if bucket.store.Len() == 0 && s.buckets[key] == bucket {
			delete(s.buckets, key)
		}
	})
	return bucket
}

func (s *groupState[K, V, G, W]) result(key G) W {
	return s.group.value(key, groupItems[K, V, G, W]{group: s.group, key: key})
}

func (s *groupState[K, V, G, W]) rebuild(_ *Graph, in viewReader[K, V], out *opStore[G, W]) {
	s.outer = out
	for _, bucket := range s.touched {
		bucket.touched = false
	}
	clear(s.touched)
	s.touched = s.touched[:0]
	keys := make([]K, in.Len())
	in.Range(0, in.Len(), func(i int, k K, _ V) bool { keys[i] = k; return true })
	s.order.load(keys)
	rows := make(map[G][]opEntry[K, V])
	var ordered []G
	in.Range(0, in.Len(), func(_ int, k K, v V) bool {
		key := s.group.key(k, v)
		bucket := s.bucket(key)
		s.order.row(k).meta = bucket
		if len(rows[key]) == 0 {
			ordered = append(ordered, key)
		}
		rows[key] = append(rows[key], opEntry[K, V]{k, v})
		return true
	})
	slices.SortStableFunc(ordered, s.group.compare)
	for key, bucket := range s.buckets {
		bucket.store.reset()
		if members := rows[key]; len(members) > 0 {
			bucket.store.load(members)
			bucket.first = members[0].key
		} else {
			var zero K
			bucket.first = zero
		}
		bucket.store.publish()
		if bucket.store.Len() == 0 && bucket.store.unused() {
			delete(s.buckets, key)
		}
	}
	output := make([]opEntry[G, W], len(ordered))
	for i, key := range ordered {
		output[i] = opEntry[G, W]{key, s.result(key)}
	}
	out.load(output)
}

func (s *groupState[K, V, G, W]) apply(_ *Graph, in viewReader[K, V], _ *opStore[G, W], edits []Change[K]) {
	groupKey := cacheEditValues(len(edits), s.group.key)
	for _, edit := range edits {
		k := edit.Key
		switch edit.Kind {
		case Inserted:
			s.order.insert(edit.To, k)
			if v, ok := in.Get(k); ok {
				s.add(k, v, s.bucket(groupKey(k, v)))
			}
		case Removed:
			if bucket := s.order.row(k).meta; bucket != nil {
				s.remove(k, bucket)
			}
			s.order.remove(k, edit.From)
		case Updated:
			v, ok := in.Get(k)
			if !ok {
				continue
			}
			current := s.order.row(k).meta
			next := s.bucket(groupKey(k, v))
			if current == next {
				current.store.update(k, v)
				s.touch(current)
			} else {
				s.remove(k, current)
				s.add(k, v, next)
			}
		case Moved:
			bucket := s.order.row(k).meta
			wasFirst := bucket != nil && bucket.first == k
			s.order.move(k, edit.From, edit.To)
			if bucket == nil {
				continue
			}
			from, to := bucket.store.tree.reposition(bucket.store.rowID(k), s.before(k))
			if from != to {
				bucket.store.record(Change[K]{Kind: Moved, Key: k, From: from, To: to})
				s.touch(bucket)
			}
			if wasFirst || to == 0 {
				bucket.first = bucket.store.KeyAt(0)
				s.reorder(bucket)
			}
		}
	}
	for _, bucket := range s.touched {
		bucket.touched = false
		bucket.store.publish()
		if bucket.store.Len() == 0 && bucket.store.unused() {
			delete(s.buckets, bucket.key)
		}
	}
	clear(s.touched)
	s.touched = s.touched[:0]
}

func (s *groupState[K, V, G, W]) before(key K) func(opEntry[K, V]) bool {
	label := s.order.label(key)
	return func(row opEntry[K, V]) bool { return s.order.label(row.key) < label }
}

func (s *groupState[K, V, G, W]) beforeGroup(bucket *groupBucket[G, K, V]) func(opEntry[G, W]) bool {
	return func(row opEntry[G, W]) bool {
		if d := s.group.compare(row.key, bucket.key); d != 0 {
			return d < 0
		}
		return s.order.label(s.buckets[row.key].first) < s.order.label(bucket.first)
	}
}

func (s *groupState[K, V, G, W]) add(k K, v V, bucket *groupBucket[G, K, V]) {
	members := &bucket.store
	pos := members.tree.lowerBound(s.before(k))
	members.insert(pos, k, v)
	s.order.row(k).meta = bucket
	if pos == 0 {
		bucket.first = k
	}
	if members.Len() == 1 {
		at := s.outer.tree.lowerBound(s.beforeGroup(bucket))
		s.outer.insert(at, bucket.key, s.result(bucket.key))
	} else if pos == 0 {
		s.reorder(bucket)
	}
	s.touch(bucket)
}

func (s *groupState[K, V, G, W]) remove(k K, bucket *groupBucket[G, K, V]) {
	members := &bucket.store
	wasFirst := bucket.first == k
	members.remove(k)
	if members.Len() == 0 {
		var zero K
		bucket.first = zero
		s.outer.remove(bucket.key)
	} else if wasFirst {
		bucket.first = members.KeyAt(0)
		s.reorder(bucket)
	}
	s.touch(bucket)
}

func (s *groupState[K, V, G, W]) reorder(bucket *groupBucket[G, K, V]) {
	from, to := s.outer.tree.reposition(s.outer.index[bucket.key], s.beforeGroup(bucket))
	if from != to {
		s.outer.record(Change[G]{Kind: Moved, Key: bucket.key, From: from, To: to})
	}
}

func (s *groupState[K, V, G, W]) touch(bucket *groupBucket[G, K, V]) {
	if !bucket.touched {
		bucket.touched = true
		s.touched = append(s.touched, bucket)
	}
}
