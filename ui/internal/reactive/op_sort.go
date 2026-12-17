package reactive

import (
	"cmp"
	"slices"
)

func newSort[K comparable, V any](src ViewInput[K, V], compare func(*Graph, opEntry[K, V], opEntry[K, V]) int) ViewInput[K, V] {
	return newOperator(src, func() transformer[K, V, K, V] {
		return transformer[K, V, K, V]{
			build: func(g *Graph, in viewReader[K, V], out *opStore[K, V]) {
				rows := make([]opEntry[K, V], in.Len())
				in.Range(0, in.Len(), func(i int, k K, v V) bool {
					rows[i] = opEntry[K, V]{k, v}
					return true
				})
				slices.SortStableFunc(rows, func(a, b opEntry[K, V]) int { return compare(g, a, b) })
				out.load(rows)
			},
			apply: func(g *Graph, in viewReader[K, V], out *opStore[K, V], edits []Change[K]) {
				order := sortingOrder[K, V]{in: in, compare: func(a, b opEntry[K, V]) int { return compare(g, a, b) }}
				if len(edits) == 1 {
					sortOne(out, order, edits[0])
					return
				}
				sortBatch(out, order, edits)
			},
		}
	})
}

type sortingOrder[K comparable, V any] struct {
	in      viewReader[K, V]
	compare func(opEntry[K, V], opEntry[K, V]) int
}

func (order sortingOrder[K, V]) lessThan(row opEntry[K, V], at int) func(opEntry[K, V]) bool {
	return func(other opEntry[K, V]) bool {
		d := order.compare(other, row)
		if d != 0 {
			return d < 0
		}
		if at < 0 {
			at = order.in.IndexOf(row.key)
		}
		return order.in.IndexOf(other.key) < at
	}
}

func sortOne[K comparable, V any](out *opStore[K, V], order sortingOrder[K, V], edit Change[K]) {
	k := edit.Key
	if edit.Kind == Removed {
		out.remove(k)
		return
	}
	v, _ := order.in.Get(k)
	row := opEntry[K, V]{k, v}
	less := order.lessThan(row, edit.To)
	tree := &out.tree
	if edit.Kind == Inserted {
		out.insert(tree.lowerBound(less), k, v)
		return
	}
	id := out.index[k]
	from := tree.rank(id)
	if (from == 0 || less(tree.nodes[tree.locate(from-1)].item)) &&
		(from+1 == out.Len() || !less(tree.nodes[tree.locate(from+1)].item)) {
		if edit.Kind == Updated {
			out.update(k, v)
		}
		return
	}
	tree.detach(from)
	to := tree.lowerBound(less)
	tree.attach(to, id)
	if edit.Kind == Updated {
		out.update(k, v)
	}
	if from != to {
		out.record(Change[K]{Kind: Moved, Key: k, From: from, To: to})
	}
}

type sortPlacement[K comparable, V any] struct {
	row                opEntry[K, V]
	sourceAt, gap      int
	before             K
	hasBefore, updated bool
}

type detachedRow struct {
	id int32
	at int
}

func sortBatch[K comparable, V any](out *opStore[K, V], order sortingOrder[K, V], edits []Change[K]) {
	touched := make(map[K]bool, len(edits))
	for _, edit := range edits {
		// Remove/reinsert is also a value change if the key survives.
		touched[edit.Key] = touched[edit.Key] || edit.Kind != Moved
	}
	placements := make([]sortPlacement[K, V], 0, len(touched))
	for k, updated := range touched {
		v, ok := order.in.Get(k)
		if ok {
			placements = append(placements, sortPlacement[K, V]{row: opEntry[K, V]{k, v}, sourceAt: order.in.IndexOf(k), updated: updated})
		} else if out.index[k] != 0 {
			out.remove(k)
		}
	}

	// Work out where the changed rows belong among the untouched rows.
	// Restore the old order before emitting edits, so the log can express
	// a pure reorder as moves and dependency tracking sees it as such.
	detached := make([]detachedRow, 0, len(placements))
	for _, p := range placements {
		if id := out.index[p.row.key]; id != 0 {
			at := out.tree.rank(id)
			out.tree.detach(at)
			detached = append(detached, detachedRow{id, at})
		}
	}
	for i := range placements {
		p := &placements[i]
		p.gap = out.tree.lowerBound(order.lessThan(p.row, p.sourceAt))
		if p.gap < out.Len() {
			p.before, p.hasBefore = out.KeyAt(p.gap), true
		}
	}
	for i := len(detached) - 1; i >= 0; i-- {
		d := detached[i]
		out.tree.attach(d.at, d.id)
	}
	slices.SortFunc(placements, func(a, b sortPlacement[K, V]) int {
		if d := cmp.Compare(a.gap, b.gap); d != 0 {
			return d
		}
		if d := order.compare(a.row, b.row); d != 0 {
			return d
		}
		return cmp.Compare(a.sourceAt, b.sourceAt)
	})
	for i := len(placements) - 1; i >= 0; i-- {
		p := placements[i]
		at := out.Len()
		if i+1 < len(placements) && placements[i+1].gap == p.gap {
			at = out.IndexOf(placements[i+1].row.key)
		} else if p.hasBefore {
			at = out.IndexOf(p.before)
		}
		from := out.IndexOf(p.row.key)
		if from < 0 {
			out.insert(at, p.row.key, p.row.val)
			continue
		}
		if p.updated {
			out.update(p.row.key, p.row.val)
		}
		if from < at {
			at--
		}
		if from != at {
			out.move(p.row.key, at)
		}
	}
}

func (t *orderTree[T]) lowerBound(before func(T) bool) int {
	at := 0
	for i := t.root; i != 0; {
		n := &t.nodes[i]
		if before(n.item) {
			at += t.size(n.left) + 1
			i = n.right
		} else {
			i = n.left
		}
	}
	return at
}
