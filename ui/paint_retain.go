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
	ops                             []paint.Op
	work                            []paint.Op
	overwrites, splices, movedBytes int
}

// commit keeps the renderer's contiguous backing buffer across frames. The
// fingerprint code continues to own its separate pair of working lists.
func (b *paintListBuffer) commit(ops []paint.Op, kept []retainedOps) []paint.Op {
	b.work = ops
	b.overwrites, b.splices, b.movedBytes = 0, 0, 0
	if b.ops == nil {
		// Leave room for the first frame's subsequent damage hints.
		b.ops = make([]paint.Op, 0, len(ops)+8)
	}
	// A reordered group cannot anchor an in-place patch. Rebuild that
	// frame's buffer in paint order.
	var oldEnd, newEnd int
	for _, span := range kept {
		if span.old.lo < oldEnd || span.old.hi > len(b.ops) ||
			span.next.lo < newEnd || span.next.hi > len(ops) {
			kept = nil
			break
		}
		oldEnd, newEnd = span.old.hi, span.next.hi
	}
	oldEnd, newEnd = len(b.ops), len(ops)
	// Work backwards so an earlier old index stays valid after a splice.
	for i := len(kept) - 1; i >= 0; i-- {
		span := kept[i]
		b.replace(span.old.hi, oldEnd, ops[span.next.hi:newEnd])
		oldEnd, newEnd = span.old.lo, span.next.lo
	}
	b.replace(0, oldEnd, ops[:newEnd])
	return b.ops
}

type retainedOps struct {
	old, next paintRange
}

func (c *Context) appendKeptOps(list *paint.List, lo, hi int32) {
	if lo == hi {
		return
	}
	old := paintRange{int(lo), int(hi)}
	at := len(list.Ops)
	list.Ops = append(list.Ops, c.fp.prevOps[lo:hi]...)
	kept := &c.paintSubtrees.kept
	if count := len(*kept); count != 0 {
		prior := &(*kept)[count-1]
		if prior.old.hi == old.lo && prior.next.hi == at {
			prior.old.hi, prior.next.hi = old.hi, len(list.Ops)
			return
		}
	}
	*kept = append(*kept, retainedOps{old, paintRange{at, len(list.Ops)}})
}

func (b *paintListBuffer) replace(from, to int, ops []paint.Op) {
	if from == to && len(ops) == 0 {
		return
	}
	if to-from == len(ops) {
		copy(b.ops[from:to], ops)
		b.overwrites++
		return
	}
	b.splices++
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
	kept                []retainedOps
	owned, priorOwned   bool
	rects, priorRects   []paintRectEntry
	owners, priorOwners []paintOwnerEntry
	visited, reused     int
}

func (s *paintSubtrees) begin(owned bool) {
	s.owned, s.priorOwned = owned, s.owned
	s.kept = s.kept[:0]
	clear(s.priorOwners)
	s.rects, s.priorRects = s.priorRects[:0], s.rects
	s.owners, s.priorOwners = s.priorOwners[:0], s.owners
	s.visited, s.reused = 0, 0
}

func (c *Context) notePaintBranch(n *node) {
	for n != nil && n.paintBranch != c.paintEpoch {
		n.paintBranch = c.paintEpoch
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
	c.paintSubtrees.owners = append(c.paintSubtrees.owners, paintOwnerEntry{id, scope})
}

func (c *Context) setPaintRect(id ID, rect geom.Rect) {
	c.nextRects[id] = rect
	c.paintSubtrees.rects = append(c.paintSubtrees.rects, paintRectEntry{id, rect})
}

func (c *Context) paintSpanStart() paintSubtreeSpan {
	s := &c.paintSubtrees
	return paintSubtreeSpan{
		hits: paintRange{lo: len(c.nextHits)}, focus: paintRange{lo: len(c.nextFocus)},
		regions: paintRange{lo: len(c.ptr.next)}, rects: paintRange{lo: len(s.rects)},
		owners: paintRange{lo: len(s.owners)},
	}
}

func (c *Context) closePaintSpan(span paintSubtreeSpan, n *node, record *fpNode) paintSubtreeSpan {
	s := &c.paintSubtrees
	span.end = int32(len(c.fp.cur))
	span.hits.hi, span.focus.hi, span.regions.hi = len(c.nextHits), len(c.nextFocus), len(c.ptr.next)
	span.rects.hi, span.owners.hi = len(s.rects), len(s.owners)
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
	hitDelta := len(c.nextHits) - span.hits.lo
	regionDelta := len(c.ptr.next) - span.regions.lo
	focusDelta := len(c.nextFocus) - span.focus.lo
	rectDelta := len(s.rects) - span.rects.lo
	ownerDelta := len(s.owners) - span.owners.lo
	opDelta := int32(len(list.Ops)) - last.a0
	fpDelta := int32(len(c.fp.cur)) - index.index
	c.appendKeptOps(list, last.a0, last.b1)
	c.nextHits = append(c.nextHits, c.hits[span.hits.lo:span.hits.hi]...)
	for _, entry := range c.focusList[span.focus.lo:span.focus.hi] {
		if entry.tab {
			c.nextFocusOrder.Add(entry.id)
		} else {
			c.nextFocusOrder.AddNoTab(entry.id)
		}
		c.nextFocus = append(c.nextFocus, entry)
	}
	for _, region := range c.ptr.regions[span.regions.lo:span.regions.hi] {
		region.from, region.to = region.from+hitDelta, region.to+hitDelta
		c.ptr.next = append(c.ptr.next, region)
	}
	for _, entry := range s.priorRects[span.rects.lo:span.rects.hi] {
		c.setPaintRect(entry.id, entry.rect)
	}
	for _, entry := range s.priorOwners[span.owners.lo:span.owners.hi] {
		c.setPaintOwner(entry.id, entry.scope)
	}
	for i := index.index; i < span.end; i++ {
		rec := c.fp.prev[i]
		rec.sh, rec.shKids = -1, -1
		rec.reusedFrom = i
		c.fp.noteDamageRecord(i+fpDelta, rec.flags)
		if i == index.index {
			rec.parent = c.fp.parent
		} else {
			rec.parent += fpDelta
		}
		rec.a0, rec.a1 = rec.a0+opDelta, rec.a1+opDelta
		rec.b0, rec.b1 = rec.b0+opDelta, rec.b1+opDelta
		rec.subtree.end += fpDelta
		rec.subtree.hits = rec.subtree.hits.shifted(hitDelta)
		rec.subtree.focus = rec.subtree.focus.shifted(focusDelta)
		rec.subtree.regions = rec.subtree.regions.shifted(regionDelta)
		rec.subtree.rects = rec.subtree.rects.shifted(rectDelta)
		rec.subtree.owners = rec.subtree.owners.shifted(ownerDelta)
		rec.n.retainedPaint = retainedPaintIndex{frame: c.frameSeq, index: i + fpDelta}
		rec.n.drawn = c.frameSeq
		rec.setInheritance(c.fp.cur)
		c.fp.cur = append(c.fp.cur, rec)
	}
	s.reused += int(span.end - index.index)
	return true
}
