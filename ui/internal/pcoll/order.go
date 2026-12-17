package pcoll

import "slices"

const orderLeafSize = 52
const orderFanout = 48

// LeafID identifies a leaf within one lineage of order snapshots. IDs carry
// no ordering information. Page splits change the IDs of at most orderLeafSize
// existing entries, independently of the size or editing history of the tree.
type LeafID uint64

// Order is an immutable order-statistic B-tree with a reverse index to its
// pages. A rank query visits one leaf and one parent per level. Reverse lookups
// use fixed-width IDs, so their trie depth is bounded independently of Len.
type Order[T any] struct {
	root   *orderPage[T]
	routes routeTable[T]
	lastID LeafID
}

type orderRoute[T any] struct {
	page   *orderPage[T]
	parent LeafID
}

type orderPage[T any] struct {
	id       LeafID
	count    int
	stride   int
	items    []T
	children []*orderPage[T]
	owner    *editOwner
}

type editOwner struct{ marker byte }

func (s Order[T]) Len() int {
	if s.root == nil {
		return 0
	}
	return s.root.count
}

func (p *orderPage[T]) locate(at int) (int, int) {
	if p.stride != 0 {
		j := min(at/p.stride, len(p.children)-1)
		return j, at - j*p.stride
	}
	for i, c := range p.children[:len(p.children)-1] {
		if at < c.count {
			return i, at
		}
		at -= c.count
	}
	return len(p.children) - 1, at
}

func (s Order[T]) Locate(at int) (T, LeafID) {
	p := s.root
	for len(p.children) != 0 {
		var j int
		j, at = p.locate(at)
		p = p.children[j]
	}
	return p.items[at], p.id
}

func (s Order[T]) At(at int) T { v, _ := s.Locate(at); return v }

// Find returns the matching item in the identified leaf.
func (s Order[T]) Find(id LeafID, match func(T) bool) (T, bool) {
	route := s.routes.get(id)
	if route.page != nil {
		for _, item := range route.page.items {
			if match(item) {
				return item, true
			}
		}
	}
	var zero T
	return zero, false
}

func (s Order[T]) Rank(id LeafID, match func(T) bool) (int, bool) {
	route := s.routes.get(id)
	if route.page == nil {
		return 0, false
	}
	at := slices.IndexFunc(route.page.items, match)
	if at < 0 {
		return 0, false
	}
	for route.parent != 0 {
		child := route.page.id
		route = s.routes.get(route.parent)
		for _, p := range route.page.children {
			if p.id == child {
				break
			}
			at += p.count
		}
	}
	return at, true
}

func (s Order[T]) Range(from, to int, fn func(int, T) bool) {
	if from < 0 || to < from || to > s.Len() {
		panic("pcoll: bad range")
	}
	if from < to {
		s.root.visit(0, from, to, fn)
	}
}

func (p *orderPage[T]) visit(base, from, to int, fn func(int, T) bool) bool {
	if len(p.children) == 0 {
		for i := max(base, from); i < min(to, base+p.count); i++ {
			if !fn(i, p.items[i-base]) {
				return false
			}
		}
		return true
	}
	for _, child := range p.children {
		if base >= to {
			break
		}
		if base+child.count > from && !child.visit(base, from, to, fn) {
			return false
		}
		base += child.count
	}
	return true
}

func NewOrder[T any](items []T) Order[T] {
	if len(items) == 0 {
		return Order[T]{}
	}
	w := Order[T]{}.Edit(nil)
	var pages []*orderPage[T]
	for len(items) != 0 {
		n := min(orderLeafSize-4, len(items))
		page := w.newPage()
		page.items = slices.Clone(items[:n])
		page.count = n
		pages = append(pages, page)
		items = items[n:]
	}
	for len(pages) > 1 {
		var parents []*orderPage[T]
		for groups := (len(pages) + orderFanout - 1) / orderFanout; groups > 0; groups-- {
			n := (len(pages) + groups - 1) / groups
			p := w.newPage()
			p.children = slices.Clone(pages[:n])
			p.recount()
			for _, child := range p.children {
				w.publish(child, p.id)
			}
			parents = append(parents, p)
			pages = pages[n:]
		}
		pages = parents
	}
	w.order.root = pages[0]
	w.publish(pages[0], 0)
	return w.Freeze()
}

// OrderEditor owns copies of touched pages until Freeze. The callback updates
// the caller's key index whenever a leaf membership changes.
type OrderEditor[T any] struct {
	order Order[T]
	owner *editOwner
	moved func(T, LeafID)
}

func (s Order[T]) Edit(moved func(T, LeafID)) OrderEditor[T] {
	return OrderEditor[T]{order: s, owner: &editOwner{}, moved: moved}
}

// View exposes the editor's current state until the next edit or Freeze.
func (w *OrderEditor[T]) View() Order[T] { return w.order }

func (w *OrderEditor[T]) Freeze() Order[T] {
	if w.owner == nil {
		panic("pcoll: inactive order editor")
	}
	result := w.order
	*w = OrderEditor[T]{}
	return result
}
func (w *OrderEditor[T]) newPage() *orderPage[T] {
	w.order.lastID++
	return &orderPage[T]{id: w.order.lastID, owner: w.owner}
}
func (w *OrderEditor[T]) writable(p *orderPage[T]) *orderPage[T] {
	if p.owner == w.owner {
		return p
	}
	copyPage := *p
	copyPage.owner = w.owner
	copyPage.items = slices.Clone(p.items)
	copyPage.children = slices.Clone(p.children)
	return &copyPage
}
func (w *OrderEditor[T]) publish(p *orderPage[T], parent LeafID) {
	w.order.routes.set(p.id, orderRoute[T]{p, parent}, w.owner)
}
func (w *OrderEditor[T]) forget(p *orderPage[T]) { w.order.routes.set(p.id, orderRoute[T]{}, w.owner) }
func (p *orderPage[T]) recount() {
	p.count = len(p.items)
	p.stride = 0
	if len(p.children) == 0 {
		return
	}
	p.stride = p.children[0].count
	for i, c := range p.children {
		p.count += c.count
		if (i < len(p.children)-1 && c.count != p.stride) || c.count > p.stride {
			p.stride = 0
		}
	}
}
func (w *OrderEditor[T]) report(p *orderPage[T]) {
	if w.moved != nil {
		for _, v := range p.items {
			w.moved(v, p.id)
		}
	}
}
func (w *OrderEditor[T]) Insert(at int, v T) { w.change(at, v, 1) }
func (w *OrderEditor[T]) Delete(at int)      { var zero T; w.change(at, zero, -1) }
func (w *OrderEditor[T]) Set(at int, v T)    { w.change(at, v, 0) }

func (w *OrderEditor[T]) change(at int, v T, delta int) {
	if w.owner == nil || at < 0 || at >= w.order.Len()+max(0, delta) {
		panic("pcoll: invalid order edit")
	}
	if w.order.root == nil {
		p := w.newPage()
		p.items = []T{v}
		p.count = 1
		w.order.root = p
		w.report(p)
		w.publish(p, 0)
		return
	}
	p, sibling := w.edit(w.order.root, at, v, delta)
	switch {
	case sibling != nil:
		root := w.newPage()
		root.children = []*orderPage[T]{p, sibling}
		root.recount()
		w.publish(p, root.id)
		w.publish(sibling, root.id)
		p = root
	case p.count == 0:
		w.forget(p)
		p = nil
	case len(p.children) == 1:
		w.forget(p)
		p = p.children[0]
	}
	if p != nil {
		w.publish(p, 0)
	}
	w.order.root = p
}

func (w *OrderEditor[T]) edit(p *orderPage[T], at int, v T, delta int) (*orderPage[T], *orderPage[T]) {
	p = w.writable(p)
	if len(p.children) == 0 {
		switch delta {
		case 1:
			p.items = slices.Insert(p.items, at, v)
		case 0:
			p.items[at] = v
		case -1:
			p.items = slices.Delete(p.items, at, at+1)
		}
		p.recount()
		var sibling *orderPage[T]
		if p.count > orderLeafSize {
			sibling = w.split(p)
		}
		if delta == 1 && w.moved != nil {
			id := p.id
			if at >= p.count {
				id = sibling.id
			}
			w.moved(v, id)
		}
		return p, sibling
	}
	j, local := p.locate(at)
	child, sibling := w.edit(p.children[j], local, v, delta)
	p.children[j] = child
	w.publish(child, p.id)
	if sibling != nil {
		p.children = slices.Insert(p.children, j+1, sibling)
		w.publish(sibling, p.id)
	} else if delta < 0 && child.underfull() {
		w.repair(p, j)
	}
	p.recount()
	if len(p.children) > orderFanout {
		return p, w.split(p)
	}
	return p, nil
}

func (p *orderPage[T]) underfull() bool {
	if len(p.children) == 0 {
		return p.count < orderLeafSize/3
	}
	return len(p.children) < orderFanout/3
}

func (w *OrderEditor[T]) split(left *orderPage[T]) *orderPage[T] {
	right := w.newPage()
	if len(left.children) == 0 {
		mid := len(left.items) / 2
		right.items = slices.Clone(left.items[mid:])
		clear(left.items[mid:])
		left.items = left.items[:mid]
		w.report(right)
	} else {
		mid := len(left.children) / 2
		right.children = slices.Clone(left.children[mid:])
		clear(left.children[mid:])
		left.children = left.children[:mid]
		for _, child := range right.children {
			w.publish(child, right.id)
		}
	}
	left.recount()
	right.recount()
	return right
}

func (w *OrderEditor[T]) repair(parent *orderPage[T], j int) {
	j = min(j, len(parent.children)-2)
	left, right := w.writable(parent.children[j]), parent.children[j+1]
	w.forget(right)
	parent.children = slices.Delete(parent.children, j+1, j+2)
	if len(left.children) == 0 {
		offset := len(left.items)
		left.items = append(left.items, right.items...)
		if w.moved != nil {
			for _, v := range left.items[offset:] {
				w.moved(v, left.id)
			}
		}
	} else {
		left.children = append(left.children, right.children...)
		for _, c := range right.children {
			w.publish(c, left.id)
		}
	}
	left.recount()
	parent.children[j] = left
	w.publish(left, parent.id)
	if len(left.items) > orderLeafSize || len(left.children) > orderFanout {
		split := w.split(left)
		parent.children = slices.Insert(parent.children, j+1, split)
		w.publish(split, parent.id)
	}
}

// RangeLeaves visits each item with its current leaf ID.
func (s Order[T]) RangeLeaves(fn func(T, LeafID)) {
	if s.root != nil {
		s.root.visitLeaves(fn)
	}
}

func (p *orderPage[T]) visitLeaves(fn func(T, LeafID)) {
	for _, child := range p.children {
		child.visitLeaves(fn)
	}
	for _, item := range p.items {
		fn(item, p.id)
	}
}
