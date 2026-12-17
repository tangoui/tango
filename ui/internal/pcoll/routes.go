package pcoll

import "math/bits"

// A fixed-width radix trie for monotonically allocated page IDs. Consecutive
// IDs share pages of the trie and are addressed without hashing or allocation.
const routeBits = 3
const routeWidth = 1 << routeBits

type routeTable[T any] struct {
	root  *routeNode[T]
	shift uint
}

type routeNode[T any] struct {
	owner    *editOwner
	children *[routeWidth]*routeNode[T]
	entries  *[routeWidth]orderRoute[T]
	present  uint8
}

func (r routeTable[T]) get(id LeafID) orderRoute[T] {
	if id>>r.shift >= routeWidth {
		return orderRoute[T]{}
	}
	p := r.root
	for shift := r.shift; p != nil && shift > 0; shift -= routeBits {
		p = p.children[(id>>shift)&(routeWidth-1)]
	}
	if p == nil {
		return orderRoute[T]{}
	}
	return p.entries[id&(routeWidth-1)]
}

func (r *routeTable[T]) set(id LeafID, entry orderRoute[T], owner *editOwner) {
	for bits.Len64(uint64(id)) > int(r.shift)+routeBits {
		root := &routeNode[T]{owner: owner, children: new([routeWidth]*routeNode[T])}
		if r.root != nil {
			root.children[0] = r.root
			root.present = 1
		}
		r.root = root
		r.shift += routeBits
	}
	r.root = setRoute(r.root, id, r.shift, entry, owner)
	for r.shift > 0 && r.root != nil && r.root.present == 1 {
		r.root = r.root.children[0]
		r.shift -= routeBits
	}
}

func setRoute[T any](p *routeNode[T], id LeafID, shift uint, entry orderRoute[T], owner *editOwner) *routeNode[T] {
	slot := (id >> shift) & (routeWidth - 1)
	mask := uint8(1) << slot
	if p == nil {
		p = &routeNode[T]{owner: owner}
		if shift == 0 {
			p.entries = new([routeWidth]orderRoute[T])
		} else {
			p.children = new([routeWidth]*routeNode[T])
		}
	} else if p.owner != owner {
		copyNode := *p
		p = &copyNode
		p.owner = owner
		if shift == 0 {
			p.entries = new(*p.entries)
		} else {
			p.children = new(*p.children)
		}
	}
	if shift == 0 {
		p.entries[slot] = entry
		if entry.page == nil {
			p.present &^= mask
		} else {
			p.present |= mask
		}
	} else {
		child := setRoute(p.children[slot], id, shift-routeBits, entry, owner)
		p.children[slot] = child
		if child == nil {
			p.present &^= mask
		} else {
			p.present |= mask
		}
	}
	if p.present == 0 {
		return nil
	}
	return p
}
