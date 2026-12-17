package pcoll

import (
	"hash/maphash"
	"math/bits"
	"slices"
)

var hashSeed = maphash.MakeSeed()

// Map is an immutable bitmap-indexed hash trie. Its zero value is empty.
type Map[K comparable, V any] struct {
	root *hashNode[K, V]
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
}

const bucketSize = 8

func (m Map[K, V]) Len() int { return m.size }

func (m Map[K, V]) Get(key K) (V, bool) {
	h := maphash.Comparable(hashSeed, key)
	for node := m.root; node != nil; {
		if node.bitmap == 0 {
			for _, entry := range node.entries {
				if entry.key == key {
					return entry.value, true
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
	var zero V
	return zero, false
}

func (m Map[K, V]) Set(key K, value V) Map[K, V] {
	var added bool
	m.root, added = m.root.set(binding[K, V]{key, value}, maphash.Comparable(hashSeed, key), 0)
	if added {
		m.size++
	}
	return m
}

func (n *hashNode[K, V]) set(entry binding[K, V], hash uint64, shift uint) (*hashNode[K, V], bool) {
	if n == nil {
		return &hashNode[K, V]{entries: []binding[K, V]{entry}}, true
	}
	if n.bitmap == 0 {
		for i, existing := range n.entries {
			if existing.key == entry.key {
				entries := slices.Clone(n.entries)
				entries[i] = entry
				return &hashNode[K, V]{entries: entries}, false
			}
		}
		if len(n.entries) < bucketSize || shift == 64 {
			entries := make([]binding[K, V], len(n.entries)+1)
			copy(entries, n.entries)
			entries[len(n.entries)] = entry
			return &hashNode[K, V]{entries: entries}, true
		}
		entries := make([]binding[K, V], len(n.entries)+1)
		copy(entries, n.entries)
		entries[len(n.entries)] = entry
		return buildHashNode(entries, shift), true
	}
	mask := uint16(1) << ((hash >> shift) & 15)
	index := bits.OnesCount16(n.bitmap & (mask - 1))
	if n.bitmap&mask == 0 {
		children := make([]*hashNode[K, V], len(n.children)+1)
		copy(children, n.children[:index])
		copy(children[index+1:], n.children[index:])
		children[index] = &hashNode[K, V]{entries: []binding[K, V]{entry}}
		return &hashNode[K, V]{bitmap: n.bitmap | mask, children: children}, true
	}
	child, added := n.children[index].set(entry, hash, shift+4)
	children := slices.Clone(n.children)
	children[index] = child
	return &hashNode[K, V]{bitmap: n.bitmap, children: children}, added
}

// buildHashNode partitions its scratch entries into independently owned buckets.
func buildHashNode[K comparable, V any](entries []binding[K, V], shift uint) *hashNode[K, V] {
	if len(entries) <= bucketSize || shift == 64 {
		return &hashNode[K, V]{entries: slices.Clone(entries)}
	}
	var bins [16][]binding[K, V]
	var node hashNode[K, V]
	for _, entry := range entries {
		i := (maphash.Comparable(hashSeed, entry.key) >> shift) & 15
		bins[i] = append(bins[i], entry)
		node.bitmap |= 1 << i
	}
	node.children = make([]*hashNode[K, V], 0, bits.OnesCount16(node.bitmap))
	for _, bin := range bins {
		if len(bin) > 0 {
			node.children = append(node.children, buildHashNode(bin, shift+4))
		}
	}
	return &node
}

func (m Map[K, V]) Delete(key K) Map[K, V] {
	var removed bool
	m.root, removed = m.root.delete(key, maphash.Comparable(hashSeed, key))
	if removed {
		m.size--
	}
	return m
}

func (n *hashNode[K, V]) delete(key K, hash uint64) (*hashNode[K, V], bool) {
	if n == nil {
		return nil, false
	}
	if n.bitmap == 0 {
		for i, entry := range n.entries {
			if entry.key == key {
				if len(n.entries) == 1 {
					return nil, true
				}
				entries := make([]binding[K, V], len(n.entries)-1)
				copy(entries, n.entries[:i])
				copy(entries[i:], n.entries[i+1:])
				return &hashNode[K, V]{entries: entries}, true
			}
		}
		return n, false
	}
	mask := uint16(1) << (hash & 15)
	if n.bitmap&mask == 0 {
		return n, false
	}
	index := bits.OnesCount16(n.bitmap & (mask - 1))
	child, removed := n.children[index].delete(key, hash>>4)
	if !removed {
		return n, false
	}
	children := slices.Clone(n.children)
	bitmap := n.bitmap
	if child == nil {
		children = slices.Delete(children, index, index+1)
		bitmap &^= mask
	} else {
		children[index] = child
	}
	if len(children) == 0 {
		return nil, true
	}
	if len(children) == 1 && children[0].bitmap == 0 {
		return children[0], true
	}
	return &hashNode[K, V]{bitmap: bitmap, children: children}, true
}
