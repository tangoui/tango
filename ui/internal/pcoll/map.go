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

// RefMap indexes keys stored by its caller. Keys are compared by value and
// must be immutable for as long as any version can refer to them.
type RefMap[K comparable, V any] struct {
	data hashMap[K, *K, V, referenceKey[K]]
}

func (m RefMap[K, V]) Len() int                   { return m.data.size }
func (m RefMap[K, V]) Get(k K) (V, bool)          { return m.data.get(k) }
func (m RefMap[K, V]) Set(k *K, v V) RefMap[K, V] { m.data = m.data.set(k, v, nil); return m }
func (m RefMap[K, V]) Delete(k *K) RefMap[K, V]   { m.data = m.data.delete(k, nil); return m }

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
type hashNode[K comparable, V any] struct {
	bitmap   uint16
	children []*hashNode[K, V]
	entries  []binding[K, V]
	owner    *editOwner
}

const bucketSize = 16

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
	h := maphash.Comparable(hashSeed, key)
	for node := m.root; node != nil; {
		if node.bitmap == 0 {
			for _, entry := range node.entries {
				if policy.key(entry.key) == key {
					return entry, true
				}
			}
			break
		}
		mask := uint16(1) << (h & 15)
		if node.bitmap&mask == 0 {
			break
		}
		node = node.children[bits.OnesCount16(node.bitmap&(mask-1))]
		h >>= 4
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
		return &hashNode[R, V]{owner: owner, entries: []binding[R, V]{entry}}, true
	}
	if n.bitmap == 0 {
		value := policy.key(entry.key)
		for i, existing := range n.entries {
			if policy.key(existing.key) == value {
				n = n.writable(owner)
				n.entries[i] = entry
				return n, false
			}
		}
		n = n.writable(owner)
		n.entries = append(n.entries, entry)
		if len(n.entries) > bucketSize && shift < 64 {
			return buildHashNode(n.entries, shift, policy, owner), true
		}
		return n, true
	}
	mask := uint16(1) << ((hash >> shift) & 15)
	index := bits.OnesCount16(n.bitmap & (mask - 1))
	n = n.writable(owner)
	if n.bitmap&mask == 0 {
		child := &hashNode[R, V]{owner: owner, entries: []binding[R, V]{entry}}
		n.children = slices.Insert(n.children, index, child)
		n.bitmap |= mask
		return n, true
	}
	child, added := setHashNode(n.children[index], entry, hash, shift+4, policy, owner)
	n.children[index] = child
	return n, added
}

func (n *hashNode[K, V]) writable(owner *editOwner) *hashNode[K, V] {
	if owner != nil && n.owner == owner {
		return n
	}
	return &hashNode[K, V]{owner: owner, bitmap: n.bitmap, children: slices.Clone(n.children), entries: slices.Clone(n.entries)}
}

// buildHashNode partitions its scratch entries into independently owned buckets.
func buildHashNode[K, R comparable, V any, P interface{ key(R) K }](entries []binding[R, V], shift uint, policy P, owner *editOwner) *hashNode[R, V] {
	if len(entries) <= bucketSize || shift == 64 {
		return &hashNode[R, V]{owner: owner, entries: slices.Clone(entries)}
	}
	var bins [16][]binding[R, V]
	node := hashNode[R, V]{owner: owner}
	for _, entry := range entries {
		i := (maphash.Comparable(hashSeed, policy.key(entry.key)) >> shift) & 15
		bins[i] = append(bins[i], entry)
		node.bitmap |= 1 << i
	}
	node.children = make([]*hashNode[R, V], 0, bits.OnesCount16(node.bitmap))
	for _, bin := range bins {
		if len(bin) > 0 {
			node.children = append(node.children, buildHashNode(bin, shift+4, policy, owner))
		}
	}
	return &node
}

func (m hashMap[K, R, V, P]) delete(key R, owner *editOwner) hashMap[K, R, V, P] {
	var removed bool
	var policy P
	value := policy.key(key)
	m.root, removed = deleteHashNode(m.root, value, maphash.Comparable(hashSeed, value), policy, owner)
	if removed {
		m.size--
	}
	return m
}

func deleteHashNode[K, R comparable, V any, P interface{ key(R) K }](n *hashNode[R, V], key K, hash uint64, policy P, owner *editOwner) (*hashNode[R, V], bool) {
	if n == nil {
		return nil, false
	}
	if n.bitmap == 0 {
		for i, entry := range n.entries {
			if policy.key(entry.key) == key {
				if len(n.entries) == 1 {
					return nil, true
				}
				n = n.writable(owner)
				n.entries = slices.Delete(n.entries, i, i+1)
				return n, true
			}
		}
		return n, false
	}
	mask := uint16(1) << (hash & 15)
	if n.bitmap&mask == 0 {
		return n, false
	}
	index := bits.OnesCount16(n.bitmap & (mask - 1))
	child, removed := deleteHashNode(n.children[index], key, hash>>4, policy, owner)
	if !removed {
		return n, false
	}
	n = n.writable(owner)
	if child == nil {
		n.children = slices.Delete(n.children, index, index+1)
		n.bitmap &^= mask
	} else {
		n.children[index] = child
	}
	if len(n.children) == 0 {
		return nil, true
	}
	if len(n.children) == 1 && n.children[0].bitmap == 0 {
		return n.children[0], true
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
