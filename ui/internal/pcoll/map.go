package pcoll

import (
	"hash/maphash"
	"math/bits"
	"slices"
)

var hashSeed = maphash.MakeSeed()

// Map is an immutable bitmap-indexed hash trie. Its zero value is empty.
type Map[K comparable, V any] struct {
	data hashMap[K, K, V, directKey[K]]
}

func (m Map[K, V]) Len() int               { return m.data.size }
func (m Map[K, V]) Get(k K) (V, bool)      { return m.data.get(k) }
func (m Map[K, V]) Set(k K, v V) Map[K, V] { m.data = m.data.set(k, v, nil); return m }
func (m Map[K, V]) Delete(k K) Map[K, V]   { m.data = m.data.delete(k, nil); return m }

// MapEditor owns its changed trie nodes until Freeze.
type MapEditor[K comparable, V any] struct {
	data  hashMap[K, K, V, directKey[K]]
	owner *editOwner
}

func (m Map[K, V]) Edit() MapEditor[K, V] {
	return MapEditor[K, V]{data: m.data, owner: &editOwner{}}
}

func (e *MapEditor[K, V]) Get(k K) (V, bool) { return e.data.get(k) }

func (e *MapEditor[K, V]) Set(k K, v V) {
	if e.owner == nil {
		panic("pcoll: inactive map editor")
	}
	e.data = e.data.set(k, v, e.owner)
}

func (e *MapEditor[K, V]) Freeze() Map[K, V] {
	m := Map[K, V]{data: e.data}
	*e = MapEditor[K, V]{}
	return m
}

// RefMap indexes keys stored by its caller. Keys are compared by value and
// must be immutable for as long as any version can refer to them.
type RefMap[K comparable, V any] struct {
	data hashMap[K, *K, V, referenceKey[K]]
}

func (m RefMap[K, V]) Len() int                   { return m.data.size }
func (m RefMap[K, V]) Get(k K) (V, bool)          { return m.data.get(k) }
func (m RefMap[K, V]) Set(k *K, v V) RefMap[K, V] { m.data = m.data.set(k, v, nil); return m }
func (m RefMap[K, V]) Delete(k *K) RefMap[K, V]   { m.data = m.data.delete(k, nil); return m }

// BuildRefMap partitions immutable keys into exact-size buckets. It reports
// whether every key was unique.
func BuildRefMap[K comparable, V any](size int, fill func(func(*K, V))) (RefMap[K, V], bool) {
	rows := make([]hashedBinding[K, V], 0, size)
	fill(func(k *K, v V) {
		rows = append(rows, hashedBinding[K, V]{binding[*K, V]{k, v}, maphash.Comparable(hashSeed, *k)})
	})
	root, unique := buildRefNode(rows, make([]hashedBinding[K, V], len(rows)), 0)
	if !unique {
		return RefMap[K, V]{}, false
	}
	return RefMap[K, V]{data: hashMap[K, *K, V, referenceKey[K]]{root: root, size: len(rows)}}, true
}

type hashedBinding[K comparable, V any] struct {
	entry binding[*K, V]
	hash  uint64
}

func buildRefNode[K comparable, V any](rows, scratch []hashedBinding[K, V], shift uint) (*hashNode[*K, V], bool) {
	if len(rows) == 0 {
		return nil, true
	}
	node := &hashNode[*K, V]{}
	if shift == 64 {
		seen := make(map[K]struct{}, len(rows))
		node.entries = make([]binding[*K, V], len(rows))
		for i, row := range rows {
			key := *row.entry.key
			if _, ok := seen[key]; ok {
				return nil, false
			}
			seen[key] = struct{}{}
			node.entries[i] = row.entry
		}
		return node, true
	}
	var counts, offsets [16]int
	for _, row := range rows {
		counts[(row.hash>>shift)&15]++
	}
	total, small, children := 0, 0, 0
	for i, count := range counts {
		offsets[i] = total
		total += count
		if count <= bucketSize {
			small += count
		} else {
			children++
			node.bitmap |= 1 << i
		}
		node.ends[i] = uint16(small)
	}
	node.entries = make([]binding[*K, V], 0, small)
	node.children = make([]*hashNode[*K, V], 0, children)
	for _, row := range rows {
		slot := (row.hash >> shift) & 15
		scratch[offsets[slot]] = row
		offsets[slot]++
	}
	for i, count := range counts {
		end := offsets[i]
		start := end - count
		if count > bucketSize {
			child, unique := buildRefNode(scratch[start:end], rows[start:end], shift+4)
			if !unique {
				return nil, false
			}
			node.children = append(node.children, child)
			continue
		}
		startOfBucket := len(node.entries)
		for _, row := range scratch[start:end] {
			for _, previous := range node.entries[startOfBucket:] {
				if *previous.key == *row.entry.key {
					return nil, false
				}
			}
			node.entries = append(node.entries, row.entry)
		}
	}
	return node, true
}

type directKey[K comparable] struct{}

func (directKey[K]) key(k K) K { return k }

type referenceKey[K comparable] struct{}

func (referenceKey[K]) key(k *K) K { return *k }

type hashMap[K comparable, R comparable, V any, P interface{ key(R) K }] struct {
	root *hashNode[R, V]
	size int
}

type binding[K comparable, V any] struct {
	key   K
	value V
}

// Each node packs the small buckets for its sixteen hash slots into one
// array. Only buckets that exceed bucketSize need an independent child node.
// Bucket ends are cumulative, so lookup still examines only one small bucket.
type hashNode[K comparable, V any] struct {
	bitmap   uint16
	ends     [16]uint16
	children []*hashNode[K, V]
	entries  []binding[K, V]
	owner    *editOwner
}

const bucketSize = 16

func (n *hashNode[K, V]) bucket(slot int, shift uint) (int, int) {
	if shift == 64 {
		// All hash bits have been consumed. True collisions use one bucket.
		return 0, len(n.entries)
	}
	start := 0
	if slot != 0 {
		start = int(n.ends[slot-1])
	}
	return start, int(n.ends[slot])
}

func (n *hashNode[K, V]) replaceBucket(slot int, shift uint, start, end int, entries []binding[K, V]) {
	n.entries = slices.Replace(n.entries, start, end, entries...)
	if shift != 64 {
		delta := len(entries) - (end - start)
		for i := slot; i < len(n.ends); i++ {
			n.ends[i] = uint16(int(n.ends[i]) + delta)
		}
	}
}

func (m RefMap[K, V]) Lookup(k K) (*K, V, bool) {
	entry, ok := m.data.lookup(k)
	return entry.key, entry.value, ok
}
func (m *RefMapEditor[K, V]) Lookup(k K) (*K, V, bool) {
	entry, ok := m.data.lookup(k)
	return entry.key, entry.value, ok
}
func (m hashMap[K, R, V, P]) get(k K) (V, bool) { entry, ok := m.lookup(k); return entry.value, ok }
func (m hashMap[K, R, V, P]) lookup(key K) (binding[R, V], bool) {
	var policy P
	hash := maphash.Comparable(hashSeed, key)
	for node, shift := m.root, uint(0); node != nil; shift += 4 {
		slot := int((hash >> shift) & 15)
		mask := uint16(1) << slot
		if node.bitmap&mask != 0 {
			node = node.children[bits.OnesCount16(node.bitmap&(mask-1))]
			continue
		}
		start, end := node.bucket(slot, shift)
		for _, entry := range node.entries[start:end] {
			if policy.key(entry.key) == key {
				return entry, true
			}
		}
		break
	}
	return binding[R, V]{}, false
}

func (m hashMap[K, R, V, P]) set(key R, value V, owner *editOwner) hashMap[K, R, V, P] {
	var added bool
	var policy P
	m.root, added = setHashNode(m.root, binding[R, V]{key, value}, maphash.Comparable(hashSeed, policy.key(key)), 0, policy, owner)
	if added {
		m.size++
	}
	return m
}

func setHashNode[K, R comparable, V any, P interface{ key(R) K }](n *hashNode[R, V], entry binding[R, V], hash uint64, shift uint, policy P, owner *editOwner) (*hashNode[R, V], bool) {
	if n == nil {
		n = &hashNode[R, V]{owner: owner}
	} else {
		n = n.writable(owner)
	}
	slot := int((hash >> shift) & 15)
	mask := uint16(1) << slot
	index := bits.OnesCount16(n.bitmap & (mask - 1))
	if n.bitmap&mask != 0 {
		var added bool
		n.children[index], added = setHashNode(n.children[index], entry, hash, shift+4, policy, owner)
		return n, added
	}
	start, end := n.bucket(slot, shift)
	key := policy.key(entry.key)
	for i := start; i < end; i++ {
		if policy.key(n.entries[i].key) == key {
			n.entries[i] = entry
			return n, false
		}
	}
	if end-start < bucketSize || shift == 64 {
		n.replaceBucket(slot, shift, end, end, []binding[R, V]{entry})
		return n, true
	}
	// Split only the overflowing bucket. All other buckets stay packed.
	// The new child is private even for a non-editor Set.
	builder := owner
	if builder == nil {
		builder = &editOwner{}
	}
	var child *hashNode[R, V]
	for _, existing := range n.entries[start:end] {
		child, _ = setHashNode(child, existing, maphash.Comparable(hashSeed, policy.key(existing.key)), shift+4, policy, builder)
	}
	child, _ = setHashNode(child, entry, hash, shift+4, policy, builder)
	n.replaceBucket(slot, shift, start, end, nil)
	n.children = slices.Insert(n.children, index, child)
	n.bitmap |= mask
	return n, true
}

func (n *hashNode[K, V]) writable(owner *editOwner) *hashNode[K, V] {
	if owner != nil && n.owner == owner {
		return n
	}
	return &hashNode[K, V]{owner: owner, bitmap: n.bitmap, ends: n.ends, children: slices.Clone(n.children), entries: slices.Clone(n.entries)}
}

func (m hashMap[K, R, V, P]) delete(key R, owner *editOwner) hashMap[K, R, V, P] {
	var removed bool
	var policy P
	value := policy.key(key)
	m.root, removed = deleteHashNode(m.root, value, maphash.Comparable(hashSeed, value), 0, policy, owner)
	if removed {
		m.size--
	}
	return m
}

func deleteHashNode[K, R comparable, V any, P interface{ key(R) K }](n *hashNode[R, V], key K, hash uint64, shift uint, policy P, owner *editOwner) (*hashNode[R, V], bool) {
	if n == nil {
		return nil, false
	}
	slot := int((hash >> shift) & 15)
	mask := uint16(1) << slot
	if n.bitmap&mask != 0 {
		index := bits.OnesCount16(n.bitmap & (mask - 1))
		child, removed := deleteHashNode(n.children[index], key, hash, shift+4, policy, owner)
		if !removed {
			return n, false
		}
		n = n.writable(owner)
		if child == nil || (child.bitmap == 0 && len(child.entries) <= bucketSize) {
			if child != nil {
				start, end := n.bucket(slot, shift)
				n.replaceBucket(slot, shift, start, end, child.entries)
			}
			n.children = slices.Delete(n.children, index, index+1)
			n.bitmap &^= mask
		} else {
			n.children[index] = child
		}
	} else {
		start, end := n.bucket(slot, shift)
		found := false
		for i := start; i < end; i++ {
			if policy.key(n.entries[i].key) == key {
				n = n.writable(owner)
				n.replaceBucket(slot, shift, i, i+1, nil)
				found = true
				break
			}
		}
		if !found {
			return n, false
		}
	}
	if n.bitmap == 0 && len(n.entries) == 0 {
		return nil, true
	}
	return n, true
}

// RefMapEditor owns its changed trie nodes until Freeze.
type RefMapEditor[K comparable, V any] struct {
	data  hashMap[K, *K, V, referenceKey[K]]
	owner *editOwner
}

func (m RefMap[K, V]) Edit() *RefMapEditor[K, V] {
	return &RefMapEditor[K, V]{data: m.data, owner: &editOwner{}}
}
func (e *RefMapEditor[K, V]) Get(k K) (V, bool) { return e.data.get(k) }
func (e *RefMapEditor[K, V]) Set(k *K, v V)     { e.data = e.data.set(k, v, e.requireOwner()) }
func (e *RefMapEditor[K, V]) Delete(k *K)       { e.data = e.data.delete(k, e.requireOwner()) }
func (e *RefMapEditor[K, V]) Freeze() RefMap[K, V] {
	e.requireOwner()
	m := RefMap[K, V]{data: e.data}
	*e = RefMapEditor[K, V]{}
	return m
}
func (e *RefMapEditor[K, V]) requireOwner() *editOwner {
	if e.owner == nil {
		panic("pcoll: inactive map editor")
	}
	return e.owner
}

// FreezeCompact discards builders' spare bucket capacity. For a builder made
// from an empty map, work is linear in its live entries and trie nodes.
func (e *RefMapEditor[K, V]) FreezeCompact() RefMap[K, V] {
	owner := e.requireOwner()
	compactOwnedHashNode(e.data.root, owner)
	return e.Freeze()
}

func compactOwnedHashNode[K comparable, V any](node *hashNode[K, V], owner *editOwner) {
	if node == nil || node.owner != owner {
		return
	}
	if len(node.entries) < cap(node.entries) {
		entries := make([]binding[K, V], len(node.entries))
		copy(entries, node.entries)
		node.entries = entries
	}
	if len(node.children) < cap(node.children) {
		children := make([]*hashNode[K, V], len(node.children))
		copy(children, node.children)
		node.children = children
	}
	for _, child := range node.children {
		compactOwnedHashNode(child, owner)
	}
	node.owner = nil
}
