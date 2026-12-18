package reactive

import (
	"cmp"
	"slices"
)

type flatRow[K comparable, V any] struct {
	Key         K
	Val         V
	Depth       int
	HasChildren bool
}

// The tree already stores the key in opEntry. Keep only the data and
// depth/child metadata in the window-local row.
type flatData[V any] struct {
	value       V
	depth       int32
	hasChildren bool
}

type flatProjection[K comparable, V any] struct {
	opStore[K, flatData[V]]
}

func makeFlatRow[K comparable, V any](k K, row flatData[V]) flatRow[K, V] {
	return flatRow[K, V]{k, row.value, int(row.depth), row.hasChildren}
}
func (v *flatProjection[K, V]) At(i int) (K, flatRow[K, V]) {
	k, row := v.opStore.At(i)
	return k, makeFlatRow(k, row)
}
func (v *flatProjection[K, V]) Get(k K) (flatRow[K, V], bool) {
	row, ok := v.opStore.Get(k)
	if !ok {
		return flatRow[K, V]{}, false
	}
	return makeFlatRow(k, row), true
}
func (v *flatProjection[K, V]) Range(from, to int, fn func(int, K, flatRow[K, V]) bool) {
	v.opStore.Range(from, to, func(i int, k K, row flatData[V]) bool {
		return fn(i, k, makeFlatRow(k, row))
	})
}

func newFlatten[K comparable, V any](tree *childTree[K, V], expanded *CollectionSource[K, struct{}]) ViewInput[K, flatRow[K, V]] {
	return newOperator(tree.events, func() transformer[K, struct{}, K, flatRow[K, V]] {
		s := &flattenState[K, V]{tree: tree, expanded: expanded}
		return transformer[K, struct{}, K, flatRow[K, V]]{
			build: func(g *Graph, in viewReader[K, struct{}], out *opStore[K, flatRow[K, V]]) {
				s.rows.reset()
				s.rebuild(g, in, &s.rows.opStore)
				clear(s.rows.pending)
				s.rows.pending = s.rows.pending[:0]
				out.projection = &s.rows
			},
			apply: func(g *Graph, in viewReader[K, struct{}], out *opStore[K, flatRow[K, V]], edits []Change[K]) {
				s.apply(g, in, &s.rows.opStore, edits, len(out.readers) != 0)
				for _, edit := range s.rows.pending {
					out.record(edit)
				}
				clear(s.rows.pending)
				s.rows.pending = s.rows.pending[:0]
				if cap(s.rows.pending) > 4096 {
					s.rows.pending = nil
				}
			},
			poll: s.poll, close: s.close,
		}
	})
}

type flattenState[K comparable, V any] struct {
	rows              flatProjection[K, V]
	tree              *childTree[K, V]
	expanded          *CollectionSource[K, struct{}]
	expansionCursor   *Cursor[K]
	expansionEdits    []Change[K]
	current, previous Snapshot[K, struct{}]
}

func (s *flattenState[K, V]) poll(g *Graph) (bool, bool) {
	s.current = s.expanded.View(g)
	if s.expansionCursor == nil {
		s.expansionCursor = s.expanded.NewCursor(g)
	}
	edits, reset := s.expansionCursor.Next()
	s.expansionEdits = edits
	for _, edit := range edits {
		if edit.Kind == Reset {
			return true, true
		}
	}
	return len(edits) != 0, reset
}

func (s *flattenState[K, V]) close() {
	if s.expansionCursor != nil {
		s.expansionCursor.Close()
	}
}

func (s *flattenState[K, V]) rebuild(g *Graph, _ viewReader[K, struct{}], out *opStore[K, flatData[V]]) {
	defer func() { s.previous = s.current }()
	state := s.tree.state(g)
	var rows []opEntry[K, flatData[V]]
	s.appendBranch(state, state.branches[treeParent[K]{}], 0, &rows)
	out.tree.measure = func(row opEntry[K, flatData[V]]) weightPair {
		return weightPair{total: int32(row.val.depth + 1)}
	}
	out.tree.combine = func(left, own, right weightPair) weightPair {
		if left.total != 0 {
			own.total = min(own.total, left.total)
		}
		if right.total != 0 {
			own.total = min(own.total, right.total)
		}
		return own
	}
	out.load(rows)
}

func (s *flattenState[K, V]) apply(g *Graph, _ viewReader[K, struct{}], out *opStore[K, flatData[V]], edits []Change[K], hasReaders bool) {
	defer func() { s.previous = s.current }()
	state := s.tree.state(g)
	if len(s.expansionEdits) == 0 && len(edits) == 1 {
		edit := edits[0]
		if edit.Kind == Updated {
			s.updateRow(out, state, edit.Key)
			return
		}
		if edit.Kind == Moved && edit.From >= 0 {
			reorderSubtree(out, state, edit.Key, hasReaders)
			return
		}
	}
	var candidates []K
	structural := make(map[K]struct{})
	for _, edit := range edits {
		if edit.Kind == Updated {
			continue
		}
		k := edit.Key
		if _, seen := structural[k]; seen {
			continue
		}
		structural[k] = struct{}{}
		if at := out.IndexOf(k); at >= 0 {
			out.removeRange(at, subtreeEnd(out, at))
		}
		if state.row(k) != nil {
			candidates = append(candidates, k)
		}
	}

	expansion := make(map[K]bool)
	for _, edit := range s.expansionEdits {
		if edit.Kind != Inserted && edit.Kind != Removed {
			continue
		}
		k := edit.Key
		_, old := s.previous.Get(k)
		_, open := s.current.Get(k)
		if old != open {
			expansion[k] = open
		}
	}
	for k, open := range expansion {
		if !open {
			if at := out.IndexOf(k); at >= 0 {
				out.removeRange(at+1, subtreeEnd(out, at))
			}
		}
	}
	var opens []K
	for k, open := range expansion {
		if open && out.index[k] != 0 {
			opens = append(opens, k)
		}
	}
	var rows []opEntry[K, flatData[V]]
	for _, k := range opens {
		at := out.IndexOf(k)
		_, row := out.At(at)
		rows = rows[:0]
		s.appendBranch(state, state.children(k), row.depth+1, &rows)
		out.splice(at+1, rows)
	}

	slices.SortFunc(candidates, func(a, b K) int { return cmp.Compare(state.order.label(a), state.order.label(b)) })
	for _, k := range candidates {
		if out.index[k] != 0 {
			continue
		}
		r := state.row(k)
		depth, at := int32(0), 0
		if r.bucket.parent.present {
			p := r.bucket.parent.key
			parentAt := out.IndexOf(p)
			_, open := s.current.Get(p)
			if parentAt < 0 || !open {
				continue
			}
			_, parentRow := out.At(parentAt)
			depth, at = parentRow.depth+1, parentAt+1
		}
		if local := r.bucket.IndexOf(k); local > 0 {
			previous := out.IndexOf(r.bucket.KeyAt(local - 1))
			at = subtreeEnd(out, previous)
		}
		rows = rows[:0]
		v, _ := r.bucket.Get(k)
		s.appendRow(state, k, v, depth, &rows)
		out.splice(at, rows)
	}
	for _, edit := range edits {
		if edit.Kind == Updated {
			s.updateRow(out, state, edit.Key)
		}
	}
}

func reorderSubtree[K comparable, V any](out *opStore[K, flatData[V]], state *treeState[K, V], k K, hasReaders bool) {
	from := out.IndexOf(k)
	if from < 0 {
		return
	}
	row := state.row(k)
	at := 0
	if previous := row.bucket.IndexOf(k) - 1; previous >= 0 {
		at = subtreeEnd(out, out.IndexOf(row.bucket.KeyAt(previous)))
	} else if row.bucket.parent.present {
		at = out.IndexOf(row.bucket.parent.key) + 1
	}
	end := subtreeEnd(out, from)
	if at != from && at != end {
		out.moveRange(from, end, at, hasReaders)
	}
}

func (s *flattenState[K, V]) updateRow(out *opStore[K, flatData[V]], state *treeState[K, V], k K) {
	row, shown := out.Get(k)
	if !shown {
		return
	}
	r := state.row(k)
	row.value, _ = r.bucket.Get(k)
	row.hasChildren = state.hasChildren(k)
	out.update(k, row)
}

func (s *treeState[K, V]) hasChildren(k K) bool {
	children := s.children(k)
	return children != nil && children.Len() != 0
}

func (s *flattenState[K, V]) appendBranch(state *treeState[K, V], branch *treeBucket[K, V], depth int32, rows *[]opEntry[K, flatData[V]]) {
	if branch == nil {
		return
	}
	branch.Range(0, branch.Len(), func(_ int, k K, v V) bool {
		s.appendRow(state, k, v, depth, rows)
		return true
	})
}

func (s *flattenState[K, V]) appendRow(state *treeState[K, V], k K, v V, depth int32, rows *[]opEntry[K, flatData[V]]) {
	*rows = append(*rows, opEntry[K, flatData[V]]{k, flatData[V]{v, depth, state.hasChildren(k)}})
	if _, open := s.current.Get(k); open {
		s.appendBranch(state, state.children(k), depth+1, rows)
	}
}

func subtreeEnd[K comparable, V any](out *opStore[K, flatData[V]], at int) int {
	_, row := out.At(at)
	t := &out.tree
	end := firstAtDepth(t, t.root, 0, at+1, int32(row.depth+1))
	if end < 0 {
		return out.Len()
	}
	return end
}

func firstAtDepth[K comparable, V any](t *orderTree[opEntry[K, flatData[V]]], id int32, base, start int, depth int32) int {
	if id == 0 || base+t.size(id) <= start || t.weights[id].total > depth {
		return -1
	}
	n := &t.nodes[id]
	at := base + t.size(n.left)
	if first := firstAtDepth(t, n.left, base, start, depth); first >= 0 {
		return first
	}
	if at >= start && int32(n.item.val.depth+1) <= depth {
		return at
	}
	return firstAtDepth(t, n.right, at+1, start, depth)
}

// FlattenViews handles a tree supplied as independent views. Its dependencies
// are the visible branches, the child counts, and the expanded keys.
func FlattenViews[K comparable, V any](root ViewInput[K, V], children func(K) ViewInput[K, V], expanded ViewInput[K, struct{}]) ViewInput[K, FlatRow[K, V]] {
	return newOperator(root, func() transformer[K, V, K, flatRow[K, V]] {
		return transformer[K, V, K, flatRow[K, V]]{
			build: func(g *Graph, _ viewReader[K, V], out *opStore[K, flatRow[K, V]]) {
				var rows []opEntry[K, flatRow[K, V]]
				seen := make(map[K]struct{})
				var walk func(ViewInput[K, V], int, int)
				walk = func(branch ViewInput[K, V], depth, length int) {
					ReadRange(g, branch, 0, length, func(_ int, k K, v V) bool {
						if _, exists := seen[k]; exists {
							return true
						}
						seen[k] = struct{}{}
						child := children(k)
						count := 0
						if child != nil {
							count = ReadLen(g, child)
						}
						rows = append(rows, opEntry[K, flatRow[K, V]]{k, flatRow[K, V]{k, v, depth, count != 0}})
						if _, open := ReadKey(g, expanded, k); open && count != 0 {
							walk(child, depth+1, count)
						}
						return true
					})
				}
				walk(root, 0, ReadLen(g, root))
				out.load(rows)
			},
			// All effective root changes are already tracked by build.
			apply: func(*Graph, viewReader[K, V], *opStore[K, flatRow[K, V]], []Change[K]) {},
		}
	})
}
