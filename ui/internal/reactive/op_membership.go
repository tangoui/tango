package reactive

import "math/bits"

// filterProjection indexes selected positions without copying keys or values.
// The upstream reader and the mask advance together before publishing edits.
type filterProjection[K comparable, V any] struct {
	mask filterMask
	in   Snapshot[K, V]
}

func newFilterProjection[K comparable, V any](src *CollectionSource[K, V], pred func(*Graph, K, V) bool, keys *CollectionSource[K, struct{}], member bool) ViewInput[K, V] {
	return newOperator(src, func() transformer[K, V, K, V] {
		view := &filterProjection[K, V]{}
		var cursor *Cursor[K]
		var members Snapshot[K, struct{}]
		var membershipEdits []Change[K]
		var deps keyDependencies[K]
		selected := func(g *Graph, key K, value V) bool {
			if keys != nil {
				_, present := members.Get(key)
				if present != member {
					return false
				}
			}
			return pred == nil || evaluateForKey(g, &deps, key, func() bool { return pred(g, key, value) })
		}
		return transformer[K, V, K, V]{
			clearKeys: deps.clear,
			poll: func(g *Graph) (bool, bool) {
				if keys == nil {
					return false, false
				}
				if cursor == nil {
					cursor = keys.NewCursor(g)
				}
				var reset bool
				membershipEdits, reset = cursor.NextOrder()
				members = keys.View(g)
				for _, edit := range membershipEdits {
					if edit.Kind == Reset {
						return true, true
					}
				}
				return len(membershipEdits) != 0, reset
			},
			close: func() {
				if cursor != nil {
					cursor.Close()
				}
			},
			build: func(g *Graph, _ viewReader[K, V], out *opStore[K, V]) {
				in := src.View(g)
				blocks := make([]maskBlock, (in.Len()+63)/64)
				in.Range(0, in.Len(), func(i int, key K, value V) bool {
					block := &blocks[i/64]
					block.size++
					if selected(g, key, value) {
						block.bits |= uint64(1) << (i % 64)
					}
					return true
				})
				view.mask.tree.measure = maskBlock.weight
				view.mask.tree.load(blocks)
				view.in = in
				out.projection = view
			},
			apply: func(g *Graph, _ viewReader[K, V], out *opStore[K, V], edits []Change[K]) {
				in := src.View(g)
				view.in = in
				mask := &view.mask
				keep := cacheEditValues(len(edits), func(k K, v V) bool {
					return selected(g, k, v)
				})
				for _, edit := range edits {
					switch edit.Kind {
					case Inserted:
						value, present := in.Get(edit.Key)
						chosen := present && keep(edit.Key, value)
						at := mask.insert(edit.To, chosen)
						if chosen {
							out.record(Change[K]{Kind: Inserted, Key: edit.Key, From: -1, To: at})
						}
					case Removed:
						if _, ok := in.Get(edit.Key); !ok {
							deps.forget(g, edit.Key)
						}
						at, keep := mask.rank(edit.From)
						mask.remove(edit.From)
						if keep {
							out.record(Change[K]{Kind: Removed, Key: edit.Key, From: at, To: -1})
						}
					case Moved:
						from, keep := mask.rank(edit.From)
						mask.remove(edit.From)
						to := mask.insert(edit.To, keep)
						if keep && from != to {
							out.record(Change[K]{Kind: Moved, Key: edit.Key, From: from, To: to})
						}
					}
				}
				reselect := func(key K, updated bool) {
					i := in.IndexOf(key)
					if i < 0 {
						return
					}
					value, _ := in.Get(key)
					at, before := mask.rank(i)
					after := keep(key, value)
					switch {
					case before && after:
						if updated {
							out.record(Change[K]{Kind: Updated, Key: key, From: -1, To: -1})
						}
					case before:
						mask.set(i, false)
						out.record(Change[K]{Kind: Removed, Key: key, From: at, To: -1})
					case after:
						mask.set(i, true)
						out.record(Change[K]{Kind: Inserted, Key: key, From: -1, To: at})
					}
				}
				for _, edit := range edits {
					if edit.Kind == Updated {
						reselect(edit.Key, true)
					}
				}
				for _, edit := range membershipEdits {
					if edit.Kind != Inserted && edit.Kind != Removed {
						continue
					}
					_, present := members.Get(edit.Key)
					if present != member {
						deps.forget(g, edit.Key)
					}
					reselect(edit.Key, false)
				}
			},
		}
	})
}

func (v *filterProjection[K, V]) Len() int {
	t := &v.mask.tree
	return int(t.weights[t.root].selected)
}

// sourcePosition returns the upstream position and its location in the mask.
func (v *filterProjection[K, V]) sourcePosition(at int) (position int, block int32, offset int) {
	t := &v.mask.tree
	if at < 0 || at >= v.Len() {
		panic("reactive: view index out of range")
	}
	for i := t.root; ; {
		n := &t.nodes[i]
		left := t.weights[n.left]
		if at < int(left.selected) {
			i = n.left
			continue
		}
		at -= int(left.selected)
		position += int(left.total)
		value := n.item.bits
		count := bits.OnesCount64(value)
		if at < count {
			for range at {
				value &= value - 1
			}
			offset = bits.TrailingZeros64(value)
			return position + offset, i, offset
		}
		at -= count
		position += int(n.item.size)
		i = n.right
	}
}

func (v *filterProjection[K, V]) At(at int) (K, V) {
	pos, _, _ := v.sourcePosition(at)
	return v.in.At(pos)
}

func (v *filterProjection[K, V]) KeyAt(at int) K {
	pos, _, _ := v.sourcePosition(at)
	return v.in.KeyAt(pos)
}

func (v *filterProjection[K, V]) Get(key K) (V, bool) {
	if v.IndexOf(key) >= 0 {
		return v.in.Get(key)
	}
	var zero V
	return zero, false
}

func (v *filterProjection[K, V]) IndexOf(key K) int {
	if pos := v.in.IndexOf(key); pos >= 0 {
		if at, selected := v.mask.rank(pos); selected {
			return at
		}
	}
	return -1
}

func (v *filterProjection[K, V]) Range(from, to int, fn func(int, K, V) bool) {
	if from < 0 || to < from || to > v.Len() {
		panic("reactive: bad view range")
	}
	if from == to {
		return
	}
	first, block, offset := v.sourcePosition(from)
	last, _, _ := v.sourcePosition(to - 1)
	// A sparse selection can span most of the source. Look up selected
	// positions directly when iteration would visit many more rows.
	if (last-first)/(to-from) >= 8 {
		for at := from; at < to; at++ {
			key, value := v.At(at)
			if !fn(at, key, value) {
				break
			}
		}
		return
	}
	t := &v.mask.tree
	at := from
	v.in.Range(first, last+1, func(i int, key K, value V) bool {
		n := &t.nodes[block]
		if n.item.bits&(uint64(1)<<offset) != 0 {
			if !fn(at, key, value) {
				return false
			}
			at++
		}
		offset++
		if offset == int(n.item.size) && i < last {
			block = nextMaskBlock(t, block)
			offset = 0
		}
		return true
	})
}

func nextMaskBlock(t *orderTree[maskBlock], i int32) int32 {
	if right := t.nodes[i].right; right != 0 {
		i = right
		for t.nodes[i].left != 0 {
			i = t.nodes[i].left
		}
		return i
	}
	for parent := t.nodes[i].parent; parent != 0; parent = t.nodes[i].parent {
		if t.nodes[parent].left == i {
			return parent
		}
		i = parent
	}
	return 0
}
