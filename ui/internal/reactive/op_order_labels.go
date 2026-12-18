package reactive

import "math/bits"

// orderLabels gives constant-time order comparisons between keys while a log
// is replayed. Each subtree owns a binary interval, and its root's label is
// the interval's midpoint. Rebuilding an unbalanced subtree changes labels
// without changing the relative order of its existing rows.
type orderLabels[K comparable, M any] struct {
	index      map[K]int32
	nodes      []labelRow[M]
	root, free int32
	scratch    []int32
}

type labelRow[M any] struct {
	label             uint64
	left, right, size int32
	memberID          int32
	meta              M
}

const middleLabel = uint64(1) << 63

func (s *orderLabels[K, M]) load(keys []K) {
	s.index = make(map[K]int32, len(keys))
	s.nodes = make([]labelRow[M], len(keys)+1)
	s.free = 0
	for i, k := range keys {
		s.index[k] = int32(i + 1)
	}
	s.root = s.build(0, len(keys), middleLabel, func(i int) int32 { return int32(i + 1) })
}

func (s *orderLabels[K, M]) build(from, to int, label uint64, row func(int) int32) int32 {
	if from == to {
		return 0
	}
	mid := (from + to) / 2
	id := row(mid)
	step := labelStep(label)
	n := &s.nodes[id]
	n.label = label
	n.left = s.build(from, mid, label-step, row)
	n.right = s.build(mid+1, to, label+step, row)
	n.size = int32(to - from)
	return id
}

func labelStep(label uint64) uint64 {
	return uint64(1) << bits.TrailingZeros64(label) >> 1
}

func (s *orderLabels[K, M]) label(key K) uint64     { return s.nodes[s.index[key]].label }
func (s *orderLabels[K, M]) row(key K) *labelRow[M] { return &s.nodes[s.index[key]] }

func (s *orderLabels[K, M]) insert(at int, k K) {
	id := s.free
	if id == 0 {
		id = int32(len(s.nodes))
		s.nodes = append(s.nodes, labelRow[M]{})
	} else {
		s.free = s.nodes[id].left
	}
	s.index[k] = id
	s.root = s.insertUnder(s.root, int32(at), id, middleLabel)
}

func (s *orderLabels[K, M]) insertUnder(root, at, id int32, label uint64) int32 {
	if root == 0 {
		s.nodes[id] = labelRow[M]{label: label, size: 1, meta: s.nodes[id].meta, memberID: s.nodes[id].memberID}
		return id
	}
	n := &s.nodes[root]
	left := s.nodes[n.left].size
	step := labelStep(n.label)
	if at <= left {
		n.left = s.insertUnder(n.left, at, id, n.label-step)
	} else {
		n.right = s.insertUnder(n.right, at-left-1, id, n.label+step)
	}
	return s.balance(root)
}

func (s *orderLabels[K, M]) move(k K, from, to int) {
	s.root, _ = s.deleteUnder(s.root, int32(from))
	s.root = s.insertUnder(s.root, int32(to), s.index[k], middleLabel)
}

func (s *orderLabels[K, M]) remove(k K, at int) {
	id := s.index[k]
	s.root, _ = s.deleteUnder(s.root, int32(at))
	s.nodes[id] = labelRow[M]{left: s.free}
	s.free = id
	delete(s.index, k)
}

func (s *orderLabels[K, M]) deleteUnder(root, at int32) (int32, int32) {
	n := &s.nodes[root]
	left := s.nodes[n.left].size
	var removed int32
	switch {
	case at < left:
		n.left, removed = s.deleteUnder(n.left, at)
	case at > left:
		n.right, removed = s.deleteUnder(n.right, at-left-1)
	case n.left == 0 || n.right == 0:
		// A balanced node with only one child has at most two descendants.
		return s.relabel(max(n.left, n.right), n.label), root
	default:
		right, successor := s.deleteUnder(n.right, 0)
		next := &s.nodes[successor]
		next.label, next.left, next.right = n.label, n.left, right
		root, removed = successor, root
	}
	return s.balance(root), removed
}

func (s *orderLabels[K, M]) balance(root int32) int32 {
	n := &s.nodes[root]
	left, right := s.nodes[n.left].size, s.nodes[n.right].size
	n.size = left + right + 1
	// Two-thirds balance leaves ample midpoint bits for an int32-sized arena.
	// A subtree takes a linear number of edits to grow from half to two thirds.
	if int64(max(left, right))*3 > int64(n.size)*2 {
		return s.relabel(root, n.label)
	}
	return root
}

func (s *orderLabels[K, M]) relabel(root int32, label uint64) int32 {
	s.scratch = s.scratch[:0]
	s.collect(root)
	return s.build(0, len(s.scratch), label, func(i int) int32 { return s.scratch[i] })
}

func (s *orderLabels[K, M]) collect(root int32) {
	if root == 0 {
		return
	}
	n := &s.nodes[root]
	s.collect(n.left)
	s.scratch = append(s.scratch, root)
	s.collect(n.right)
}

func (t *orderTree[T]) reposition(id int32, before func(T) bool) (from, to int) {
	from = t.rank(id)
	if (from == 0 || before(t.nodes[t.locate(from-1)].item)) &&
		(from+1 == t.size(t.root) || !before(t.nodes[t.locate(from+1)].item)) {
		return from, from
	}
	t.detach(from)
	to = t.lowerBound(before)
	t.attach(to, id)
	return from, to
}
