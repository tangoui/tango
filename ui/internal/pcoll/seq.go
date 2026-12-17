// Package pcoll implements immutable collections shared by reactive snapshots.
package pcoll

import (
	"math/bits"
	"slices"
)

const leafSize = 48
const fanout = 16

// Seq is a path-copied B+ tree. Its zero value is empty.
type Seq[T any] struct{ root *page[T] }
type page[T any] struct {
	size     int
	stride   int
	children []*page[T]
	items    []T
	labels   []uint64
	last     uint64
}

func leaf[T any](a []T, labels []uint64) *page[T] {
	p := &page[T]{size: len(a), items: a, labels: labels}
	if len(labels) > 0 {
		p.last = labels[len(labels)-1]
	}
	return p
}
func branch[T any](kids []*page[T]) *page[T] {
	p := &page[T]{children: kids, stride: kids[0].size, last: kids[len(kids)-1].last}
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
	step := ^uint64(0) / uint64(len(v)+1)
	next := step
	for n := (len(v) + 39) / 40; n > 0; n-- {
		k := len(v) / n
		labels := make([]uint64, k)
		for i := range labels {
			labels[i] = next
			next += step
		}
		level = append(level, leaf(slices.Clone(v[:k]), labels))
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
	p, i := s.leafAt(i)
	return p.items[i]
}

func (s Seq[T]) leafAt(i int) (*page[T], int) {
	p := s.root
	for len(p.children) > 0 {
		var j int
		j, i = p.locate(i)
		p = p.children[j]
	}
	return p, i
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

// LabelAt returns the order label at i in this version.
func (s Seq[T]) LabelAt(i int) uint64 { p, i := s.leafAt(i); return p.labels[i] }

// RankOfLabel returns the position of label in this version, if present.
func (s Seq[T]) RankOfLabel(label uint64) (int, bool) {
	p := s.root
	if p == nil || label > p.last {
		return 0, false
	}
	rank := 0
	for len(p.children) > 0 {
		j, _ := slices.BinarySearchFunc(p.children, label, func(child *page[T], label uint64) int {
			if child.last < label {
				return -1
			}
			return 1
		})
		for _, child := range p.children[:j] {
			rank += child.size
		}
		p = p.children[j]
	}
	i, ok := slices.BinarySearch(p.labels, label)
	return rank + i, ok
}

func (s Seq[T]) Insert(i int, v T) Seq[T] { return s.InsertRelabel(i, v, nil) }

// InsertRelabel reports any existing entries whose order labels change.
// The source can update its key index inside the callback.
func (s Seq[T]) InsertRelabel(i int, v T, changed func(v T, old, new uint64)) Seq[T] {
	if i < 0 || i > s.Len() {
		panic("pcoll: invalid insertion")
	}
	lo, hi := s.boundingLabels(i, i)
	if hi-lo == 1 {
		s = s.openGap(i, changed)
		lo, hi = s.boundingLabels(i, i)
	}
	label := lo + (hi-lo)/2
	if s.root == nil {
		return Seq[T]{leaf([]T{v}, []uint64{label})}
	}
	return s.edit(i, v, label, 1)
}

func (s Seq[T]) boundingLabels(from, to int) (lo, hi uint64) {
	hi = ^uint64(0)
	if from > 0 {
		lo = s.LabelAt(from - 1)
	}
	if to < s.Len() {
		hi = s.LabelAt(to)
	}
	return
}

func (s Seq[T]) openGap(i int, changed func(T, uint64, uint64)) Seq[T] {
	// Expand the local window until it has enough label space to leave slack.
	for width := 16; ; width *= 2 {
		from := max(0, i-width/2)
		to := min(s.Len(), from+width)
		lo, hi := s.boundingLabels(from, to)
		step := (hi - lo) / uint64(to-from+2)
		if step >= uint64(1)<<max(12, 48-2*bits.Len(uint(width))) || from == 0 && to == s.Len() {
			s.root = s.root.relabel(0, from, to, lo, step, changed)
			return s
		}
	}
}

func (p *page[T]) relabel(base, from, to int, lo, step uint64, changed func(T, uint64, uint64)) *page[T] {
	if base >= to || base+p.size <= from {
		return p
	}
	if p.items != nil {
		labels := slices.Clone(p.labels)
		for j := max(base, from); j < min(base+p.size, to); j++ {
			label := lo + uint64(j-from+1)*step
			if changed != nil && labels[j-base] != label {
				changed(p.items[j-base], labels[j-base], label)
			}
			labels[j-base] = label
		}
		return leaf(p.items, labels)
	}
	kids := slices.Clone(p.children)
	for i, child := range kids {
		kids[i] = child.relabel(base, from, to, lo, step, changed)
		base += child.size
	}
	return branch(kids)
}

func (s Seq[T]) Delete(i int) Seq[T]   { var zero T; return s.edit(i, zero, 0, -1) }
func (s Seq[T]) Set(i int, v T) Seq[T] { return s.edit(i, v, 0, 0) }
func (s Seq[T]) edit(i int, v T, label uint64, delta int) Seq[T] {
	if i < 0 || i >= s.Len()+max(delta, 0) {
		panic("pcoll: invalid index")
	}
	p, q := s.root.edit(i, v, label, delta)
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
func (p *page[T]) edit(i int, v T, label uint64, delta int) (*page[T], *page[T]) {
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
		labels := p.labels
		switch delta {
		case 1:
			labels = make([]uint64, len(a))
			copy(labels, p.labels[:i])
			labels[i] = label
			copy(labels[i+1:], p.labels[i:])
		case -1:
			labels = make([]uint64, len(a))
			copy(labels, p.labels[:i])
			copy(labels[i:], p.labels[i+1:])
		}
		return splitLeaves(a, labels)
	}
	j, off := p.locate(i)
	a, b := p.children[j].edit(off, v, label, delta)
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
			a, b = splitLeaves(slices.Concat(l.items, r.items), slices.Concat(l.labels, r.labels))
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
func splitLeaves[T any](a []T, labels []uint64) (*page[T], *page[T]) {
	if len(a) <= leafSize {
		return leaf(a, labels), nil
	}
	k := len(a) / 2
	return leaf(a[:k], labels[:k]), leaf(a[k:], labels[k:])
}
func splitBranches[T any](a []*page[T]) (*page[T], *page[T]) {
	if len(a) <= fanout {
		return branch(a), nil
	}
	k := len(a) / 2
	return branch(a[:k]), branch(a[k:])
}
