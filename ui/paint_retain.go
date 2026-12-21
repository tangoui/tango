package ui

import (
	"slices"
	"unsafe"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

type retainedPaintIndex struct {
	frame uint64
	index int32
}

type paintListBuffer struct {
	copiedCommands                  int
	ops                             []paint.Op
	work                            []paint.Op
	overwrites, splices, movedBytes int
}

// commit patches the retained list after damage has read the old spans.
func (b *paintListBuffer) commit(ops []paint.Op, kept []retainedOps) []paint.Op {
	b.work = ops
	b.overwrites, b.splices, b.movedBytes = 0, 0, 0
	if b.ops == nil {
		b.ops = make([]paint.Op, 0, len(ops)+8)
	}
	var oldEnd int
	for _, span := range kept {
		if span.old.lo < oldEnd {
			// Reordering spans can overwrite a future source.
			ops = (paintCommands{recorded: ops, previous: b.ops, kept: kept}).snapshot()
			b.copiedCommands += len(ops)
			kept = nil
			break
		}
		oldEnd = span.old.hi
	}
	oldEnd, newEnd := len(b.ops), len(ops)
	for i := len(kept) - 1; i >= 0; i-- {
		span := kept[i]
		b.replace(span.old.hi, oldEnd, ops[span.recordedAt:newEnd])
		oldEnd, newEnd = span.old.lo, span.recordedAt
	}
	b.replace(0, oldEnd, ops[:newEnd])
	return b.ops
}

type retainedOps struct {
	old             paintRange
	end, recordedAt int
}

func (c *Context) appendKeptOps(list *paint.List, lo, hi int32) {
	if c.paintSubtrees.recordWholeList {
		list.Ops = append(list.Ops, c.fp.prevOps[lo:hi]...)
		c.paintSubtrees.copiedCommands += int(hi - lo)
		return
	}
	if lo == hi {
		return
	}
	s := &c.paintSubtrees
	s.omitted += int(hi - lo)
	span := retainedOps{
		old: paintRange{int(lo), int(hi)},
		end: len(list.Ops) + s.omitted, recordedAt: len(list.Ops),
	}
	if count := len(s.kept); count != 0 {
		prior := &s.kept[count-1]
		if prior.old.hi == span.old.lo && prior.recordedAt == span.recordedAt {
			prior.old.hi, prior.end = span.old.hi, span.end
			return
		}
	}
	s.kept = append(s.kept, span)
}

func (b *paintListBuffer) replace(from, to int, ops []paint.Op) {
	if from == to && len(ops) == 0 {
		return
	}
	b.copiedCommands += len(ops)
	if to-from == len(ops) {
		copy(b.ops[from:to], ops)
		b.overwrites++
		return
	}
	b.splices++
	b.copiedCommands += len(b.ops) - to
	if len(b.ops)-to+from+len(ops) > cap(b.ops) {
		b.copiedCommands += from
	}
	b.movedBytes += (len(b.ops) - to) * int(unsafe.Sizeof(paint.Op(nil)))
	b.ops = slices.Replace(b.ops, from, to, ops...)
}

func (c *Context) priorPaint(n *node, l *paint.List, index retainedPaintIndex) (fpNode, bool) {
	if c.inFullLayoutFrame || l.IconNote != nil || n.paintKey == nil || n.paintDirty ||
		n.scroll != nil || n.xf != nil || c.paintVisualChanged(n) ||
		index.frame+1 != c.frameSeq || int(index.index) >= len(c.fp.prev) {
		return fpNode{}, false
	}
	last := c.fp.prev[index.index]
	if last.n != n || last.self || last.paintEffects {
		return fpNode{}, false
	}
	return last, true
}

func (c *Context) appendRetainedPre(l *paint.List, last fpNode) {
	lo, hi := last.a0, last.a1
	if last.opacity > 0 {
		lo++
	}
	if last.clips {
		hi--
	}
	c.appendKeptOps(l, lo, hi)
}

func (c *Context) appendRetainedOver(l *paint.List, last fpNode) {
	lo, hi := last.b0, last.b1
	if last.clips {
		lo++
	}
	if last.opacity > 0 {
		hi--
	}
	c.appendKeptOps(l, lo, hi)
}

type paintRange struct{ lo, hi int }

func (r paintRange) shifted(delta int) paintRange {
	return paintRange{r.lo + delta, r.hi + delta}
}

type paintSubtreeSpan struct {
	end                                 int32 // exclusive index in the frame's fingerprint records
	hits, focus, regions, rects, owners paintRange
	reusable                            bool
}

type paintRectEntry struct {
	id   ID
	rect geom.Rect
}

type paintOwnerEntry struct {
	id    ID
	scope *rscope
}

type paintSubtrees struct {
	copiedCommands                       int
	recordWholeList                      bool
	omitted                              int
	hitRanges, focusRanges, regionRanges artifactRanges
	rectRanges, ownerRanges              artifactRanges
	rectChanges                          []paintRectChange
	rectWritten, ownerWritten            map[ID]struct{}
	preserveTail                         bool
	tail, previousTail                   culledPaintTail
	tailDirty, rootArranged, cullSafe    bool
	cullScrolls                          []culledScrollInput
	kept                                 []retainedOps
	owned, priorOwned                    bool
	rects, priorRects                    []paintRectEntry
	owners, priorOwners                  []paintOwnerEntry
	visited, reused, inheritanceChecks   int
	recordsCopied, indexWrites           int
}

func (s *paintSubtrees) begin(owned bool) {
	s.copiedCommands = 0
	s.inheritanceChecks = 0
	s.recordsCopied, s.indexWrites = 0, 0
	s.owned, s.priorOwned = owned, s.owned
	s.kept = s.kept[:0]
	s.omitted = 0
	s.recordWholeList = false
	s.tail, s.previousTail = s.previousTail.empty(), s.tail
	clear(s.cullScrolls)
	s.cullScrolls = s.cullScrolls[:0]
	s.rootArranged = false
	s.rects = s.rects[:0]
	clear(s.owners)
	s.owners = s.owners[:0]
	s.hitRanges.reset()
	s.focusRanges.reset()
	s.regionRanges.reset()
	s.rectRanges.reset()
	s.ownerRanges.reset()
	clear(s.rectWritten)
	clear(s.ownerWritten)
	s.visited, s.reused = 0, 0
}

func (c *Context) notePaintBranch(n *node) {
	if c.fullPaint || c.inFullLayoutFrame {
		return
	}
	for n != nil && n.paintBranch != c.paintEpoch {
		n.paintBranch = c.paintEpoch
		if _, wasCulled := c.paintSubtrees.tail.members[n]; wasCulled {
			c.paintSubtrees.tailDirty = true
		}
		if _, wasCulled := c.paintSubtrees.previousTail.members[n]; wasCulled {
			c.paintSubtrees.tailDirty = true
		}
		n = n.parent
	}
}

func (c *Context) recordPaintOwner(n *node) {
	if c.owner == nil {
		return
	}
	for parent := n; parent != nil; parent = parent.parent {
		if parent.rs == nil {
			continue
		}
		c.setPaintOwner(n.id, parent.rs)
		if n.scroll != nil {
			c.setPaintOwner(n.id^scrollTag, parent.rs)
		}
		return
	}
}

func (c *Context) setPaintOwner(id ID, scope *rscope) {
	c.owner[id] = scope
	if c.fullPaint {
		return
	}
	s := &c.paintSubtrees
	if s.ownerWritten == nil {
		s.ownerWritten = make(map[ID]struct{})
	}
	s.ownerWritten[id] = struct{}{}
	s.owners = append(s.owners, paintOwnerEntry{id, scope})
}

func (c *Context) setPaintRect(id ID, rect geom.Rect) {
	if c.fullPaint {
		c.nextRects[id] = rect
		return
	}
	s := &c.paintSubtrees
	if s.rectWritten == nil {
		s.rectWritten = make(map[ID]struct{})
	}
	s.rectWritten[id] = struct{}{}
	entry := paintRectEntry{id, rect}
	if old, ok := c.nextRects[id]; !ok || paintRectBits(old) != paintRectBits(rect) {
		c.nextRects[id] = rect
		s.rectChanges = append(s.rectChanges, paintRectChange{paintRectEntry: entry})
	}
	s.rects = append(s.rects, entry)
}

func (c *Context) paintSpanStart() paintSubtreeSpan {
	s := &c.paintSubtrees
	return paintSubtreeSpan{
		hits: paintRange{lo: c.nextHitCount()}, focus: paintRange{lo: len(c.nextFocus) + s.focusRanges.omitted},
		regions: paintRange{lo: len(c.ptr.next) + s.regionRanges.omitted}, rects: paintRange{lo: len(s.rects) + s.rectRanges.omitted},
		owners: paintRange{lo: len(s.owners) + s.ownerRanges.omitted},
	}
}

func (c *Context) closePaintSpan(span paintSubtreeSpan, n *node, record *fpNode) paintSubtreeSpan {
	s := &c.paintSubtrees
	span.end = int32(len(c.fp.cur))
	span.hits.hi, span.focus.hi, span.regions.hi = c.nextHitCount(), len(c.nextFocus)+s.focusRanges.omitted, len(c.ptr.next)+s.regionRanges.omitted
	span.rects.hi, span.owners.hi = len(s.rects)+s.rectRanges.omitted, len(s.owners)+s.ownerRanges.omitted
	known := n.paintKey != nil || n.paint == nil && n.paintClipped == nil && n.over == nil
	span.reusable = known && !record.self && !record.paintEffects && n.scroll == nil && n.xf == nil && !c.paintXfOn
	if span.reusable {
		for _, child := range n.kids {
			index := child.retainedPaint
			if index.frame != c.frameSeq || !c.fp.cur[index.index].subtree.reusable {
				span.reusable = false
				break
			}
		}
	}
	return span
}

func (c *Context) retainPaintSubtree(list *paint.List, n *node) bool {
	index := n.retainedPaint
	if c.inFullLayoutFrame || n.paintBranch == c.paintEpoch || len(c.layoutAfters) != 0 ||
		list.IconNote != nil || n.xf != nil || c.paintXfOn ||
		index.frame+1 != c.frameSeq || int(index.index) >= len(c.fp.prev) {
		return false
	}
	last := c.fp.prev[index.index]
	span := last.subtree
	if last.n != n || !span.reusable || c.paintSubtrees.owned != c.paintSubtrees.priorOwned {
		return false
	}

	s := &c.paintSubtrees
	hitDelta := c.nextHitCount() - span.hits.lo
	regionDelta := len(c.ptr.next) + s.regionRanges.omitted - span.regions.lo
	focusDelta := len(c.nextFocus) + s.focusRanges.omitted - span.focus.lo
	rectDelta := len(s.rects) + s.rectRanges.omitted - span.rects.lo
	ownerDelta := len(s.owners) + s.ownerRanges.omitted - span.owners.lo
	opDelta := int32(c.paintCommandCount(list)) - last.a0
	fpDelta := int32(len(c.fp.cur)) - index.index
	c.appendKeptOps(list, last.a0, last.b1)
	s.hitRanges.keep(len(c.nextHits), span.hits)
	s.focusRanges.keep(len(c.nextFocus), span.focus)
	if hitDelta == 0 {
		s.regionRanges.keep(len(c.ptr.next), span.regions)
	} else {
		for _, region := range c.ptr.regions[span.regions.lo:span.regions.hi] {
			region.from, region.to = region.from+hitDelta, region.to+hitDelta
			c.ptr.next = append(c.ptr.next, region)
		}
	}
	s.rectRanges.keep(len(s.rects), span.rects)
	s.ownerRanges.keep(len(s.owners), span.owners)
	start := len(c.fp.cur)
	root := last
	root.parent = c.fp.parent
	s.inheritanceChecks++
	root.setInheritance(c.fp.cur)
	// Every descendant retains its geometry, clip, and local opacity.
	// Its inherited fingerprint only changes if the subtree root's did.
	sameInheritance := root.inh == last.inh
	for i := index.index; i < span.end; i++ {
		rec := c.fp.prev[i]
		s.recordsCopied++
		if i == index.index {
			rec = root
		} else {
			rec.parent += fpDelta
			if !sameInheritance {
				s.inheritanceChecks++
				rec.setInheritance(c.fp.cur)
			}
		}
		rec.sh, rec.shKids = -1, -1
		rec.reusedFrom, rec.priorIndex = i, i
		c.fp.noteDamageRecord(i+fpDelta, rec.flags)
		rec.a0, rec.a1 = rec.a0+opDelta, rec.a1+opDelta
		rec.b0, rec.b1 = rec.b0+opDelta, rec.b1+opDelta
		rec.subtree.end += fpDelta
		rec.subtree.hits = rec.subtree.hits.shifted(hitDelta)
		rec.subtree.focus = rec.subtree.focus.shifted(focusDelta)
		rec.subtree.regions = rec.subtree.regions.shifted(regionDelta)
		rec.subtree.rects = rec.subtree.rects.shifted(rectDelta)
		rec.subtree.owners = rec.subtree.owners.shifted(ownerDelta)
		rec.n.retainedPaint = retainedPaintIndex{frame: c.frameSeq, index: i + fpDelta}
		s.indexWrites++
		rec.n.drawn = c.frameSeq
		c.fp.cur = append(c.fp.cur, rec)
	}
	if sameInheritance && fpParent(c.fp.cur, &c.fp.cur[start]) == fpParent(c.fp.prev, &last) {
		kept := &c.fp.recordRanges
		next := matchedPaintRecords{paintRange{int(index.index), int(span.end)}, paintRange{start, len(c.fp.cur)}}
		if count := len(*kept); count != 0 && (*kept)[count-1].old.hi == next.old.lo && (*kept)[count-1].next.hi == next.next.lo {
			(*kept)[count-1].old.hi, (*kept)[count-1].next.hi = next.old.hi, next.next.hi
		} else {
			*kept = append(*kept, next)
		}
	}
	s.reused += int(span.end - index.index)
	return true
}

// culledPaintTail describes a contiguous run of children of the page root.
// A frame need only replay their semantic rects and owners while their layout
// and scroll translations stay the same.
type culledPaintTail struct {
	root          *node
	geometry      paintGeometry
	first, count  int
	rects, owners paintRange
	members       map[*node]struct{}
	scrolls       []culledScrollInput
}

func (t culledPaintTail) empty() culledPaintTail {
	clear(t.members)
	clear(t.scrolls)
	return culledPaintTail{members: t.members, scrolls: t.scrolls[:0]}
}

type culledScrollInput struct {
	state             *scrollState
	off, base, extent vec64
	kbPad             float32
}

func (v culledScrollInput) same() bool {
	return v.state.off == v.off && v.state.base == v.base &&
		v.state.extent == v.extent && v.state.kbPad == v.kbPad
}

func (c *Context) paintRootChildren(l *paint.List, n *node, ox, oy float32, clip geom.Rect, layer int) {
	s := &c.paintSubtrees
	prev := &s.previousTail
	canReuse := c.canRetainCulledTail(n)
	end := len(n.kids)
	if canReuse {
		end = prev.first
	}
	tail := &s.tail
	tail.root, tail.first, tail.count, tail.geometry = n, end, len(n.kids), n.paintGeometry
	for i := range end {
		child := n.kids[i]
		rects, owners := len(s.rects)+s.rectRanges.omitted, len(s.owners)+s.ownerRanges.omitted
		s.cullSafe = false
		s.cullScrolls = s.cullScrolls[:0]
		c.paintNode(l, child, ox, oy, clip, layer)
		if canReuse {
			continue
		}
		if !s.cullSafe || child.xf != nil || child.ln.Absolute || !child.abs.Intersect(clip).Empty() {
			tail.first = i + 1
			clear(tail.members)
			clear(tail.scrolls)
			tail.scrolls = tail.scrolls[:0]
			continue
		}
		if tail.first >= i {
			tail.first = i
			tail.rects.lo, tail.owners.lo = rects, owners
		}
		if tail.members == nil {
			tail.members = make(map[*node]struct{})
		}
		tail.members[child] = struct{}{}
		tail.scrolls = append(tail.scrolls, s.cullScrolls...)
	}
	if canReuse {
		tail.rects.lo, tail.owners.lo = len(s.rects)+s.rectRanges.omitted, len(s.owners)+s.ownerRanges.omitted
		tail.members, prev.members = prev.members, tail.members
		tail.scrolls, prev.scrolls = prev.scrolls, tail.scrolls
		s.rectRanges.keep(len(s.rects), prev.rects)
		s.ownerRanges.keep(len(s.owners), prev.owners)
	}
	tail.rects.hi, tail.owners.hi = len(s.rects)+s.rectRanges.omitted, len(s.owners)+s.ownerRanges.omitted
}

func (c *Context) canRetainCulledTail(root *node) bool {
	s := &c.paintSubtrees
	prev := &s.previousTail
	if c.inFullLayoutFrame || s.rootArranged || s.tailDirty || c.keepFocusIn != 0 ||
		len(c.layoutUpdates) != 0 || len(c.layoutAfters) != 0 ||
		s.owned != s.priorOwned || prev.root != root || prev.first >= prev.count ||
		prev.count != len(root.kids) || !prev.geometry.equal(root.paintGeometry) {
		return false
	}
	for _, scroll := range prev.scrolls {
		if !scroll.same() {
			return false
		}
	}
	return true
}
