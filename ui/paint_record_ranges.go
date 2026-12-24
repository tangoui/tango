package ui

import (
	"slices"
	"sort"
)

// paintRecordOffsets rebase a range of fingerprints to their positions in
// the new frame. It applies to every record in the range except for the
// root's parent, which may change independently.
type paintRecordOffsets struct {
	record, op                      int32
	hit, focus, region, rect, owner int
	scroll, row, layer, transform   int
}

func (d paintRecordOffsets) plus(other paintRecordOffsets) paintRecordOffsets {
	return paintRecordOffsets{
		record: d.record + other.record, op: d.op + other.op,
		hit: d.hit + other.hit, focus: d.focus + other.focus,
		region: d.region + other.region, rect: d.rect + other.rect,
		owner:  d.owner + other.owner,
		scroll: d.scroll + other.scroll, row: d.row + other.row,
		layer: d.layer + other.layer, transform: d.transform + other.transform,
	}
}

func (d paintRecordOffsets) apply(rec *fpNode) {
	if rec.parent >= 0 {
		rec.parent += d.record
	}
	rec.a0 += d.op
	rec.a1 += d.op
	rec.b0 += d.op
	rec.b1 += d.op
	span := &rec.subtree
	span.end += d.record
	span.hits = span.hits.shifted(d.hit)
	span.focus = span.focus.shifted(d.focus)
	span.regions = span.regions.shifted(d.region)
	span.rects = span.rects.shifted(d.rect)
	span.owners = span.owners.shifted(d.owner)
	span.scrolls = span.scrolls.shifted(d.scroll)
	span.rows = span.rows.shifted(d.row)
	span.layers = span.layers.shifted(d.layer)
	span.transforms = span.transforms.shifted(d.transform)
}

// paintRecordStore keeps the published sequence in an implicit treap. Each
// fingerprint has a stable slot until it is removed. Splitting and moving
// a retained range changes its boundary links and offset, leaving its
// interior records and the nodes' slot references untouched.
type paintRecordStore struct {
	pages []*[paintRecordPageSize]paintRecordSlot
	free  []int32
	slots int32
	root  int32
	// byPosition is scratch for dense damage matching. The tree remains
	// unchanged in order until the match finishes.
	byPosition    []int32
	offsetLookups int
}

// Fixed-size pages keep slot addresses stable and bound unused growth
// capacity to one page, even when the document grows a record at a time.
const paintRecordPageSize = 32

type paintRecordSlot struct {
	record                     fpNode
	offset                     paintRecordOffsets
	left, right, parent, count int32
	priority                   uint32
	frame                      uint64
	position                   int32
}

func (s *paintRecordStore) slot(index int32) *paintRecordSlot {
	i := index - 1 // slot zero is the sentinel for a missing child
	return &s.pages[i/paintRecordPageSize][i%paintRecordPageSize]
}

func (s *paintRecordStore) count(slot int32) int32 {
	if slot == 0 {
		return 0
	}
	return s.slot(slot).count
}

func (s *paintRecordStore) alloc(frame uint64) int32 {
	var slot int32
	if n := len(s.free); n != 0 {
		slot = s.free[n-1]
		s.free = s.free[:n-1]
	} else {
		if s.slots%paintRecordPageSize == 0 {
			s.pages = append(s.pages, new([paintRecordPageSize]paintRecordSlot))
		}
		s.slots++
		slot = s.slots
	}
	priority := uint32(slot) * 0x9e3779b9
	priority ^= priority >> 16
	priority *= 0x85ebca6b
	priority ^= priority >> 13
	*s.slot(slot) = paintRecordSlot{count: 1, priority: priority, frame: frame}
	return slot
}

func (s *paintRecordStore) discard(root int32) {
	if root == 0 {
		return
	}
	slot := s.slot(root)
	s.discard(slot.left)
	s.discard(slot.right)
	*slot = paintRecordSlot{}
	s.free = append(s.free, root)
}

func (s *paintRecordStore) offset(root int32, delta paintRecordOffsets) {
	if root != 0 {
		slot := s.slot(root)
		slot.offset = slot.offset.plus(delta)
	}
}

func (s *paintRecordStore) push(root int32) {
	slot := s.slot(root)
	if slot.offset == (paintRecordOffsets{}) {
		return
	}
	slot.offset.apply(&slot.record)
	s.offset(slot.left, slot.offset)
	s.offset(slot.right, slot.offset)
	slot.offset = paintRecordOffsets{}
}

func (s *paintRecordStore) link(root, left, right int32) {
	slot := s.slot(root)
	slot.left, slot.right = left, right
	slot.count = s.count(left) + 1 + s.count(right)
	slot.parent = 0
	if left != 0 {
		s.slot(left).parent = root
	}
	if right != 0 {
		s.slot(right).parent = root
	}
}

func (s *paintRecordStore) detach(root int32) {
	if root != 0 {
		s.slot(root).parent = 0
	}
}

func (s *paintRecordStore) split(root, at int32) (int32, int32) {
	if at == 0 {
		s.detach(root)
		return 0, root
	}
	if at == s.count(root) {
		s.detach(root)
		return root, 0
	}
	s.push(root)
	slot := s.slot(root)
	leftCount := s.count(slot.left)
	if at <= leftCount {
		left, rest := s.split(slot.left, at)
		s.link(root, rest, slot.right)
		return left, root
	}
	rest, right := s.split(slot.right, at-leftCount-1)
	s.link(root, slot.left, rest)
	return root, right
}

func (s *paintRecordStore) join(left, right int32) int32 {
	if left == 0 {
		s.detach(right)
		return right
	}
	if right == 0 {
		s.detach(left)
		return left
	}
	l, r := s.slot(left), s.slot(right)
	if l.priority > r.priority {
		s.push(left)
		s.link(left, l.left, s.join(l.right, right))
		return left
	}
	s.push(right)
	s.link(right, s.join(left, r.left), r.right)
	return right
}

func (s *paintRecordStore) at(index int32) (int32, fpNode) {
	if len(s.byPosition) != 0 {
		slot := s.byPosition[index]
		return slot, s.slot(slot).record
	}
	var delta paintRecordOffsets
	for root := s.root; root != 0; {
		slot := s.slot(root)
		if slot.offset != (paintRecordOffsets{}) {
			delta = delta.plus(slot.offset)
		}
		leftCount := s.count(slot.left)
		if index < leftCount {
			root = slot.left
			continue
		}
		if index == leftCount {
			rec := slot.record
			if delta != (paintRecordOffsets{}) {
				delta.apply(&rec)
			}
			return root, rec
		}
		index -= leftCount + 1
		root = slot.right
	}
	return 0, fpNode{}
}

// indexPositions resolves lazy offsets once during an in-order traversal.
// Dense damage matching repeatedly looks up both records and their parents.
// When all old records need matching, this avoids a tree walk per lookup.
func (s *paintRecordStore) indexPositions() {
	s.byPosition = s.byPosition[:0]
	s.indexSubtree(s.root)
}

func (s *paintRecordStore) indexSubtree(root int32) {
	if root == 0 {
		return
	}
	s.push(root)
	slot := s.slot(root)
	s.indexSubtree(slot.left)
	slot.position = int32(len(s.byPosition))
	s.byPosition = append(s.byPosition, root)
	s.indexSubtree(slot.right)
}

func (s *paintRecordStore) lookup(index retainedPaintIndex, n *node) (int32, fpNode, bool) {
	s.offsetLookups++
	var delta paintRecordOffsets
	rank, ok := s.lookupPosition(index, n, &delta)
	if !ok {
		return 0, fpNode{}, false
	}
	rec := s.slot(index.index).record
	delta.apply(&rec)
	return rank, rec, true
}

// lookupPosition finds the published rank for a stable slot. Callers
// interested only in the rank can omit the accumulated paint offsets.
func (s *paintRecordStore) lookupPosition(index retainedPaintIndex, n *node, delta *paintRecordOffsets) (int32, bool) {
	slot := index.index
	if slot <= 0 || slot > s.slots {
		return 0, false
	}
	entry := s.slot(slot)
	if index.frame != entry.frame || entry.record.n != n {
		return 0, false
	}
	if len(s.byPosition) != 0 {
		rank := entry.position
		if rank < 0 || int(rank) >= len(s.byPosition) || s.byPosition[rank] != slot {
			return 0, false
		}
		// indexSubtree has already applied every lazy offset.
		if delta != nil {
			*delta = paintRecordOffsets{}
		}
		return rank, true
	}
	if delta != nil {
		*delta = entry.offset
	}
	rank := s.count(entry.left)
	for parent := entry.parent; parent != 0; parent = s.slot(parent).parent {
		entry = s.slot(parent)
		if delta != nil && entry.offset != (paintRecordOffsets{}) {
			*delta = delta.plus(entry.offset)
		}
		if entry.right == slot {
			rank += s.count(entry.left) + 1
		}
		slot = parent
	}
	if slot != s.root {
		return 0, false
	}
	return rank, true
}

func (s *paintRecordStore) first(root int32) *fpNode {
	s.push(root)
	for s.slot(root).left != 0 {
		root = s.slot(root).left
		s.push(root)
	}
	return &s.slot(root).record
}

type paintRecordRun struct {
	start, end   int32
	fresh        int32
	prior        int32 // -1 for a run of freshly recorded fingerprints
	delta        paintRecordOffsets
	parent, root int32
}

type paintRecordFrame struct {
	store     paintRecordStore
	runs      []paintRecordRun
	slots     []int32
	order     []int
	build     []int32
	patches   map[int32]fpNode
	roots     map[*node]int32
	count     int32
	active    bool
	published bool
}

func (f *paintRecordFrame) begin() {
	f.active = true
	f.published = false
	f.runs = f.runs[:0]
	f.slots = f.slots[:0]
	f.count = 0
	clear(f.patches)
	clear(f.roots)
}

func (f *paintRecordFrame) append(frame uint64, rec fpNode) int32 {
	var last *paintRecordRun
	if n := len(f.runs); n != 0 {
		last = &f.runs[n-1]
	}
	if last != nil && last.prior < 0 {
		last.end++
	} else {
		f.runs = append(f.runs, paintRecordRun{start: f.count, end: f.count + 1, fresh: int32(len(f.slots)), prior: -1})
	}
	slot := f.store.alloc(frame)
	f.store.slot(slot).position = f.count
	f.store.slot(slot).record = rec
	f.count++
	f.slots = append(f.slots, slot)
	return slot
}

func (f *paintRecordFrame) retain(n *node, old paintRange, delta paintRecordOffsets, parent int32) {
	if f.roots == nil {
		f.roots = make(map[*node]int32)
	}
	f.roots[n] = f.count
	end := f.count + int32(old.hi-old.lo)
	f.runs = append(f.runs, paintRecordRun{
		start: f.count, end: end, prior: int32(old.lo), delta: delta, parent: parent,
	})
	f.count = end
}

func (f *paintRecordFrame) runAt(index int32) *paintRecordRun {
	if n := len(f.runs); n != 0 && index >= f.runs[n-1].start {
		return &f.runs[n-1]
	}
	at := sort.Search(len(f.runs), func(i int) bool { return index < f.runs[i].end })
	return &f.runs[at]
}

func (f *paintRecordFrame) currentIndex(prior int32) (int32, bool) {
	for i := len(f.runs) - 1; i >= 0; i-- {
		run := &f.runs[i]
		if run.prior >= 0 && prior >= run.prior && prior-run.prior < run.end-run.start {
			return run.start + prior - run.prior, true
		}
	}
	return 0, false
}

func (f *paintRecordFrame) commit() {
	f.order = f.order[:0]
	last, ordered := int32(0), true
	for i := range f.runs {
		run := &f.runs[i]
		if run.prior >= 0 {
			ordered = ordered && run.prior >= last
			last = run.prior + run.end - run.start
			f.order = append(f.order, i)
		}
	}
	if !ordered {
		slices.SortFunc(f.order, func(a, b int) int { return int(f.runs[a].prior) - int(f.runs[b].prior) })
	}
	s := &f.store
	old, at := s.root, int32(0)
	for _, i := range f.order {
		run := &f.runs[i]
		var removed int32
		removed, old = s.split(old, run.prior-at)
		s.discard(removed)
		run.root, old = s.split(old, run.end-run.start)
		at = run.prior + run.end - run.start
		s.offset(run.root, run.delta)
		s.first(run.root).parent = run.parent
	}
	s.discard(old)
	s.root = 0
	for i := range f.runs {
		run := &f.runs[i]
		if run.prior < 0 {
			run.root = f.freshTree(f.slots[run.fresh : run.fresh+run.end-run.start])
		}
		s.root = s.join(s.root, run.root)
	}
	for index, rec := range f.patches {
		s.setAt(index, rec)
	}
}

// freshTree builds the same treap as repeated joins in one pass. The
// stack is the right edge of the tree, so each slot leaves it once.
func (f *paintRecordFrame) freshTree(slots []int32) int32 {
	s := &f.store
	edge := f.build[:0]
	for _, slot := range slots {
		var left int32
		for len(edge) != 0 && s.slot(edge[len(edge)-1]).priority <= s.slot(slot).priority {
			left = edge[len(edge)-1]
			edge = edge[:len(edge)-1]
			s.link(left, s.slot(left).left, s.slot(left).right)
		}
		s.slot(slot).left = left
		if len(edge) != 0 {
			s.slot(edge[len(edge)-1]).right = slot
		}
		edge = append(edge, slot)
	}
	for i := len(edge) - 1; i >= 0; i-- {
		slot := edge[i]
		s.link(slot, s.slot(slot).left, s.slot(slot).right)
	}
	f.build = edge[:0]
	return edge[0]
}

func (s *paintRecordStore) setAt(index int32, rec fpNode) {
	for root := s.root; root != 0; {
		s.push(root)
		slot := s.slot(root)
		leftCount := s.count(slot.left)
		if index == leftCount {
			slot.record = rec
			return
		}
		if index < leftCount {
			root = slot.left
		} else {
			index -= leftCount + 1
			root = slot.right
		}
	}
}
