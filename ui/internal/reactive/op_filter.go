package reactive

import "math/bits"

func newFilter[K comparable, V any](src ViewInput[K, V], pred func(*Graph, K, V) bool) ViewInput[K, V] {
	return newFilterWithMembership(src, pred, nil, false)
}

// FilterMembership filters by key membership and an optional row predicate.
func FilterMembership[K comparable, V any](src ViewInput[K, V], keys *CollectionSource[K, struct{}], member bool, pred func(*Graph, K, V) bool) ViewInput[K, V] {
	return newFilterWithMembership(src, pred, keys, member)
}

func newFilterWithMembership[K comparable, V any](src ViewInput[K, V], pred func(*Graph, K, V) bool, keys *CollectionSource[K, struct{}], member bool) ViewInput[K, V] {
	switch source := src.(type) {
	case *CollectionSource[K, V]:
		return newFilterProjection(src, source, pred, keys, member)
	case collectionFilter[K, V]:
		return newFilterProjection(src, source.source, pred, keys, member)
	}
	return newOperator(src, func() transformer[K, V, K, V] {
		var mask filterMask
		var deps keyDependencies[K]
		var members *Cursor[K]
		var membership Snapshot[K, struct{}]
		var membershipEdits []Change[K]
		selectRow := func(g *Graph, k K, v V) bool {
			if keys != nil {
				_, present := membership.Get(k)
				if present != member {
					return false
				}
			}
			return pred == nil || evaluateForKey(g, &deps, k, func() bool { return pred(g, k, v) })
		}
		return transformer[K, V, K, V]{
			clearKeys: deps.clear,
			poll: func(g *Graph) (bool, bool) {
				if keys == nil {
					return false, false
				}
				if members == nil {
					members = keys.NewCursor(g)
				}
				var reset bool
				membershipEdits, reset = members.NextOrder()
				membership = keys.View(g)
				for _, edit := range membershipEdits {
					if edit.Kind == Reset {
						return true, true
					}
				}
				return len(membershipEdits) != 0, reset
			},
			close: func() {
				if members != nil {
					members.Close()
				}
			},
			build: func(g *Graph, in viewReader[K, V], out *opStore[K, V]) {
				blocks := make([]maskBlock, (in.Len()+63)/64)
				rows := make([]opEntry[K, V], 0, in.Len()/2)
				in.Range(0, in.Len(), func(i int, k K, v V) bool {
					block := &blocks[i/64]
					block.size++
					if selectRow(g, k, v) {
						block.bits |= uint64(1) << (i % 64)
						rows = append(rows, opEntry[K, V]{k, v})
					}
					return true
				})
				mask.tree.measure = maskBlock.weight
				mask.tree.load(blocks)
				out.load(rows)
			},
			apply: func(g *Graph, in viewReader[K, V], out *opStore[K, V], edits []Change[K]) {
				keep := cacheEditValues(len(edits), func(k K, v V) bool {
					return selectRow(g, k, v)
				})
				for _, edit := range edits {
					switch edit.Kind {
					case Inserted:
						v, ok := in.Get(edit.Key)
						selected := ok && keep(edit.Key, v)
						at := mask.insert(edit.To, selected)
						if selected {
							out.insert(at, edit.Key, v)
						}
					case Removed:
						if _, ok := in.Get(edit.Key); !ok {
							deps.forget(g, edit.Key)
						}
						if _, selected := mask.remove(edit.From); selected {
							out.remove(edit.Key)
						}
					case Moved:
						_, selected := mask.remove(edit.From)
						at := mask.insert(edit.To, selected)
						if selected {
							out.move(edit.Key, at)
						}
					}
				}
				for _, edit := range edits {
					if edit.Kind != Updated {
						continue
					}
					k := edit.Key
					v, ok := in.Get(k)
					if !ok {
						continue
					}
					_, before := out.Get(k)
					after := keep(k, v)
					switch {
					case before && after:
						out.update(k, v)
					case before:
						mask.set(in.IndexOf(k), false)
						out.remove(k)
					case after:
						at := mask.set(in.IndexOf(k), true)
						out.insert(at, k, v)
					}
				}
				for _, edit := range membershipEdits {
					if edit.Kind != Inserted && edit.Kind != Removed {
						continue
					}
					k := edit.Key
					v, present := in.Get(k)
					if !present {
						continue
					}
					_, before := out.Get(k)
					after := keep(k, v)
					if before && !after {
						deps.forget(g, k)
						mask.set(in.IndexOf(k), false)
						out.remove(k)
					} else if !before && after {
						at := mask.set(in.IndexOf(k), true)
						out.insert(at, k, v)
					}
				}
			},
		}
	})
}

// A block records up to 64 bits, or a longer run of unselected positions.
// Weighted ranks count upstream rows and selected rows in one traversal.
type maskBlock struct {
	bits uint64
	size int32
}

func (b maskBlock) weight() weightPair {
	return weightPair{total: b.size, selected: int32(bits.OnesCount64(b.bits))}
}

type filterMask struct {
	tree orderTree[maskBlock]
}

func (m *filterMask) rank(at int) (int, bool) {
	i, offset, rank := m.locate(at)
	value := m.tree.nodes[i].item.bits
	return rank + bits.OnesCount64(value&(uint64(1)<<offset-1)), value&(uint64(1)<<offset) != 0
}

func (m *filterMask) locate(at int) (block int32, offset int, selected int) {
	t := &m.tree
	for i := t.root; i != 0; {
		row := &t.nodes[i]
		left := t.weights[row.left]
		switch {
		case at < int(left.total):
			i = row.left
		case at >= int(left.total+row.item.size):
			at -= int(left.total + row.item.size)
			selected += int(left.selected) + bits.OnesCount64(row.item.bits)
			i = row.right
		default:
			return i, at - int(left.total), selected + int(left.selected)
		}
	}
	panic("reactive: filter position out of range")
}

func (m *filterMask) replace(i int32, block maskBlock) {
	m.tree.nodes[i].item = block
	for ; i != 0; i = m.tree.nodes[i].parent {
		m.tree.recount(i)
	}
}

func (m *filterMask) insert(at int, selected bool) int {
	var bit uint64
	if selected {
		bit = 1
	}
	t := &m.tree
	if t.root == 0 {
		t.insert(0, maskBlock{bits: bit, size: 1})
		return 0
	}
	last := at == int(t.weights[t.root].total)
	lookup := at
	if last {
		lookup--
	}
	i, off, rank := m.locate(lookup)
	if last {
		off++
	}
	b := t.nodes[i].item
	if b.size > 64 {
		if selected {
			m.selectInEmptyRun(i, off, int(b.size)+1)
		} else {
			b.size++
			m.replace(i, b)
		}
		return rank
	}
	if b.size == 64 {
		if last {
			t.insert(t.size(t.root), maskBlock{bits: bit, size: 1})
			return int(t.weights[t.root].selected) - int(bit)
		}
		right := maskBlock{bits: b.bits >> 32, size: 32}
		b = maskBlock{bits: b.bits & (1<<32 - 1), size: 32}
		m.replace(i, b)
		j := t.insert(t.rank(i)+1, right)
		if off >= 32 {
			rank += bits.OnesCount64(b.bits)
			i, b, off = j, right, off-32
		}
	}
	low := b.bits & (uint64(1)<<off - 1)
	b.bits = low | bit<<off | (b.bits&^low)<<1
	b.size++
	m.replace(i, b)
	return rank + bits.OnesCount64(low)
}

func (m *filterMask) remove(at int) (rank int, selected bool) {
	i, off, rank := m.locate(at)
	b := m.tree.nodes[i].item
	low := b.bits & (uint64(1)<<off - 1)
	rank += bits.OnesCount64(low)
	selected = b.bits&(uint64(1)<<off) != 0
	if b.size == 1 {
		t := &m.tree
		t.detach(t.rank(i))
		t.nodes[i] = orderRow[maskBlock]{left: t.free}
		t.free = i
		return rank, selected
	}
	b.bits = low | (b.bits>>(off+1))<<off
	b.size--
	m.replace(i, b)
	return rank, selected
}

func (m *filterMask) set(at int, selected bool) int {
	i, off, rank := m.locate(at)
	b := m.tree.nodes[i].item
	if b.size > 64 {
		if selected {
			m.selectInEmptyRun(i, off, int(b.size))
		}
		return rank
	}
	rank += bits.OnesCount64(b.bits & (uint64(1)<<off - 1))
	if selected {
		b.bits |= uint64(1) << off
	} else {
		b.bits &^= uint64(1) << off
	}
	m.replace(i, b)
	return rank
}

// selectInEmptyRun preserves the empty prefix and suffix around a new bit.
func (m *filterMask) selectInEmptyRun(i int32, offset, size int) {
	t := &m.tree
	at := t.rank(i)
	start := offset - offset%64
	width := min(64, size-start)
	selected := maskBlock{bits: uint64(1) << (offset - start), size: int32(width)}
	if start == 0 {
		m.replace(i, selected)
	} else {
		m.replace(i, maskBlock{size: int32(start)})
		at++
		t.insert(at, selected)
	}
	if tail := size - start - width; tail != 0 {
		t.insert(at+1, maskBlock{size: int32(tail)})
	}
}
