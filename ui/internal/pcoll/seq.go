// Package pcoll implements immutable collections shared by reactive snapshots.
package pcoll

import "slices"

const leafSize = 48
const fanout = 16

// Seq is a path-copied B+ tree. Its zero value is empty.
type Seq[T any] struct{ root *page[T] }
type page[T any] struct {
	size     int
	stride   int
	children []*page[T]

	items []T
}

func leaf[T any](a []T) *page[T] { return &page[T]{size: len(a), items: a} }
func branch[T any](kids []*page[T]) *page[T] {
	p := &page[T]{children: kids, stride: kids[0].size}
	for i, c := range kids {
		p.size += c.size
		if i < len(kids)-1 && c.size != p.stride || c.size > p.stride {
			p.stride = 0
		}
	}
	return p
}

func FromSlice[T any](v []T) Seq[T] {
	if len(v) == 0 {
		return Seq[T]{}
	}
	// Leave room for the first edits; distribute the remainder evenly.
	var level []*page[T]
	for n := (len(v) + 39) / 40; n > 0; n-- {
		k := len(v) / n
		level = append(level, leaf(slices.Clone(v[:k])))
		v = v[k:]
	}
	for len(level) > 1 {
		var parents []*page[T]
		for n := (len(level) + fanout - 1) / fanout; n > 0; n-- {
			k := (len(level) + n - 1) / n
			parents = append(parents, branch(slices.Clone(level[:k])))
			level = level[k:]
		}
		level = parents
	}
	return Seq[T]{level[0]}
}
func (s Seq[T]) Len() int {
	if s.root == nil {
		return 0
	}
	return s.root.size
}
func (p *page[T]) locate(i int) (int, int) {
	if p.stride > 0 {
		j := min(i/p.stride, len(p.children)-1)
		return j, i - j*p.stride
	}
	j := 0
	for j < len(p.children)-1 && i >= p.children[j].size {
		i -= p.children[j].size
		j++
	}
	return j, i
}
func (s Seq[T]) At(i int) T {
	p := s.root
	for len(p.children) > 0 {
		var j int
		j, i = p.locate(i)
		p = p.children[j]
	}
	return p.items[i]
}
func (s Seq[T]) Range(from, to int, fn func(int, T) bool) {
	if from < 0 || to < from || to > s.Len() {
		panic("pcoll: bad range")
	}
	if from < to {
		s.root.visit(0, from, to, fn)
	}
}
func (p *page[T]) visit(base, from, to int, fn func(int, T) bool) bool {
	if p.items != nil {
		for i := max(base, from); i < min(to, base+p.size); i++ {
			if !fn(i, p.items[i-base]) {
				return false
			}
		}
		return true
	}
	for _, c := range p.children {
		if base >= to {
			break
		}
		if base+c.size > from && !c.visit(base, from, to, fn) {
			return false
		}
		base += c.size
	}
	return true
}
func (s Seq[T]) Insert(i int, v T) Seq[T] {
	if i < 0 || i > s.Len() {
		panic("pcoll: invalid insertion")
	}
	if s.root == nil {
		return Seq[T]{leaf([]T{v})}
	}
	return s.edit(i, v, 1)
}
func (s Seq[T]) Delete(i int) Seq[T]   { var zero T; return s.edit(i, zero, -1) }
func (s Seq[T]) Set(i int, v T) Seq[T] { return s.edit(i, v, 0) }
func (s Seq[T]) edit(i int, v T, delta int) Seq[T] {
	if i < 0 || i >= s.Len()+max(delta, 0) {
		panic("pcoll: invalid index")
	}
	p, q := s.root.edit(i, v, delta)
	if q != nil {
		p = branch([]*page[T]{p, q})
	}
	if p.size == 0 {
		p = nil
	} else if len(p.children) == 1 {
		p = p.children[0]
	}
	return Seq[T]{p}
}

// edit replaces one item with 0, 1 or 2 items. Return a sibling on overflow.
func (p *page[T]) edit(i int, v T, delta int) (*page[T], *page[T]) {
	if p.items != nil {
		a := make([]T, p.size+delta)
		copy(a, p.items[:i])
		if delta >= 0 {
			a[i] = v
		}
		if delta == 1 {
			copy(a[i+1:], p.items[i:])
		} else {
			copy(a[i+1+delta:], p.items[i+1:])
		}
		return splitLeaves(a)
	}
	j, off := p.locate(i)
	a, b := p.children[j].edit(off, v, delta)
	kids := make([]*page[T], len(p.children), len(p.children)+1)
	copy(kids, p.children)
	kids[j] = a
	if b != nil {
		kids = slices.Insert(kids, j+1, b)
	} else if delta < 0 && a.underfull() {
		// Merge with a sibling, splitting evenly again if the pair won't fit.
		j = min(j, len(kids)-2)
		l, r := kids[j], kids[j+1]
		if l.items != nil {
			a, b = splitLeaves(slices.Concat(l.items, r.items))
		} else {
			a, b = splitBranches(slices.Concat(l.children, r.children))
		}
		kids[j] = a
		if b == nil {
			kids = slices.Delete(kids, j+1, j+2)
		} else {
			kids[j+1] = b
		}
	}
	return splitBranches(kids)
}
func (p *page[T]) underfull() bool {
	if p.items != nil {
		return p.size < leafSize/3
	}
	return len(p.children) < fanout/3
}
func splitLeaves[T any](a []T) (*page[T], *page[T]) {
	if len(a) <= leafSize {
		return leaf(a), nil
	}
	k := len(a) / 2
	return leaf(a[:k]), leaf(a[k:])
}
func splitBranches[T any](a []*page[T]) (*page[T], *page[T]) {
	if len(a) <= fanout {
		return branch(a), nil
	}
	k := len(a) / 2
	return branch(a[:k]), branch(a[k:])
}
