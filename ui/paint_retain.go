package ui

import (
	"math"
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
		n.scroll != nil || n.xf != nil || c.paintVisualChanged(n) {
		return fpNode{}, false
	}
	_, last, ok := c.previousPaintRecord(n, index)
	if !ok || last.culled || last.self || last.paintEffects {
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
	scrolls, rows, layers, transforms   paintRange
	reusable                            bool
	flags                               damageOpFlags
}

type retainedScrollInput struct {
	culledScrollInput
	node *node
}

func (old retainedScrollInput) matches(c *Context) bool {
	s := old.state
	if old.node.scroll != s {
		return false
	}
	vecBits := func(v vec64) [2]uint64 { return [2]uint64{math.Float64bits(v.X), math.Float64bits(v.Y)} }
	return vecBits(s.off) == vecBits(old.off) && vecBits(s.base) == vecBits(old.base) &&
		vecBits(s.extent) == vecBits(old.extent) && paintFloat(s.kbPad) == paintFloat(old.kbPad) &&
		paintFloat(c.keyboardPad(old.node.scr)) == paintFloat(old.kbPad)
}

type retainedTransformInput struct {
	node   *node
	rect   geom.Rect
	matrix geom.Affine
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
	scrollTail, previousScrollTail       culledPaintTail
	scrollTailDirty                      bool
	tailDirty, rootArranged, cullSafe    bool
	cullScrolls                          []culledScrollInput
	kept                                 []retainedOps
	owned, priorOwned                    bool
	rects, priorRects                    []paintRectEntry
	owners, priorOwners                  []paintOwnerEntry
	scrollInputs, priorScrollInputs      []retainedScrollInput
	transforms, priorTransforms          []retainedTransformInput
	scrollProof, priorScrollProof        bool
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
	s.scrollTail, s.previousScrollTail = s.previousScrollTail.empty(), s.scrollTail
	clear(s.cullScrolls)
	s.cullScrolls = s.cullScrolls[:0]
	s.rootArranged = false
	clear(s.priorScrollInputs)
	clear(s.priorTransforms)
	s.priorScrollProof, s.scrollProof = s.scrollProof, false
	s.scrollInputs, s.priorScrollInputs = s.priorScrollInputs[:0], s.scrollInputs
	s.transforms, s.priorTransforms = s.priorTransforms[:0], s.transforms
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
		if _, wasCulled := c.paintSubtrees.scrollTail.members[n]; wasCulled {
			c.paintSubtrees.scrollTailDirty = true
		}
		if _, wasCulled := c.paintSubtrees.previousScrollTail.members[n]; wasCulled {
			c.paintSubtrees.scrollTailDirty = true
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
	if len(c.deferredLayout.nodes) != 0 {
		delete(c.deferredLayout.nodes, id)
	}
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
		owners:  paintRange{lo: len(s.owners) + s.ownerRanges.omitted},
		scrolls: paintRange{lo: len(c.scrollTargets)}, rows: paintRange{lo: len(c.nextScrollRows)},
		layers: paintRange{lo: c.scrollLayerCount()}, transforms: paintRange{lo: len(s.transforms)},
	}
}

func (c *Context) closePaintSpan(span paintSubtreeSpan, n *node, record *fpNode) paintSubtreeSpan {
	s := &c.paintSubtrees
	span.end = int32(c.fp.currentLen())
	span.hits.hi, span.focus.hi, span.regions.hi = c.nextHitCount(), len(c.nextFocus)+s.focusRanges.omitted, len(c.ptr.next)+s.regionRanges.omitted
	span.rects.hi, span.owners.hi = len(s.rects)+s.rectRanges.omitted, len(s.owners)+s.ownerRanges.omitted
	span.scrolls.hi, span.rows.hi = len(c.scrollTargets), len(c.nextScrollRows)
	span.layers.hi, span.transforms.hi = c.scrollLayerCount(), len(s.transforms)
	span.reusable = !record.self && !record.paintEffects && n.paintClipped == nil && n.paintOffset() == nil
	span.flags = record.flags
	if span.reusable {
		for _, child := range n.kids {
			index, ok := c.currentPaintIndex(child, false)
			if !ok {
				span.reusable = false
				break
			}
			piece := c.fp.currentRecord(index).subtree
			if !piece.reusable {
				span.reusable = false
				break
			}
			span.flags |= piece.flags
		}
	}
	return span
}

func (c *Context) retainPaintSubtree(list *paint.List, n *node) bool {
	if c.inFullLayoutFrame || n.paintBranch == c.paintEpoch || len(c.layoutAfters) != 0 ||
		list.IconNote != nil || n.xf != nil {
		return false
	}
	index, last, ok := c.previousPaintRecord(n, n.retainedPaint())
	span := last.subtree
	if !ok || !span.reusable || c.paintSubtrees.owned != c.paintSubtrees.priorOwned {
		return false
	}
	// A parent painter can change a child's Tab stop before reaching it.
	// The root's own focus entry, when present, leads its retained range.
	if n.hit && n.focus && !last.culled {
		if span.focus.lo == span.focus.hi {
			return false
		}
		old := c.focusList[span.focus.lo]
		if old.id != n.id || old.tab != !n.noTab {
			return false
		}
	}
	if !c.retainedPaintInputsMatch(list, last) {
		return false
	}

	s := &c.paintSubtrees
	hitDelta := c.nextHitCount() - span.hits.lo
	regionDelta := len(c.ptr.next) + s.regionRanges.omitted - span.regions.lo
	focusDelta := len(c.nextFocus) + s.focusRanges.omitted - span.focus.lo
	rectDelta := len(s.rects) + s.rectRanges.omitted - span.rects.lo
	ownerDelta := len(s.owners) + s.ownerRanges.omitted - span.owners.lo
	start := c.fp.currentLen()
	delta := paintRecordOffsets{
		record: int32(start) - index, op: int32(c.paintCommandCount(list)) - last.a0,
		hit: hitDelta, focus: focusDelta, region: regionDelta, rect: rectDelta, owner: ownerDelta,
		scroll: len(c.scrollTargets) - span.scrolls.lo, row: len(c.nextScrollRows) - span.rows.lo,
		layer: c.scrollLayerCount() - span.layers.lo, transform: len(s.transforms) - span.transforms.lo,
	}
	c.appendKeptOps(list, last.a0, last.b1)
	s.hitRanges.keep(len(c.nextHits), span.hits)
	s.focusRanges.keep(len(c.nextFocus), span.focus)
	s.regionRanges.keep(len(c.ptr.next), span.regions)
	s.rectRanges.keep(len(s.rects), span.rects)
	s.ownerRanges.keep(len(s.owners), span.owners)
	c.appendRetainedPaintInputs(span, delta)
	root := last
	root.parent = c.fp.parent
	s.inheritanceChecks++
	root.setInheritance(c.fp.currentRecord)
	// Every descendant retains its geometry, clip, and local opacity.
	// Its inherited fingerprint only changes if the subtree root's did.
	sameInheritance := root.inh == last.inh
	if sameInheritance {
		c.fp.ranges.retain(n, paintRange{int(index), int(span.end)}, delta, c.fp.parent)
		c.fp.frameFlags |= span.flags
		if span.flags&damageBlur != 0 {
			c.fp.hintRecords = append(c.fp.hintRecords, paintRange{start, c.fp.currentLen()})
		}
	} else {
		for i := index; i < span.end; i++ {
			rec := c.fp.previousRecord(i)
			if i == index {
				rec = root
			}
			delta.apply(&rec)
			if i == index {
				rec.parent = c.fp.parent
			} else {
				s.inheritanceChecks++
				rec.setInheritance(c.fp.currentRecord)
			}
			rec.sh, rec.shKids = -1, -1
			rec.hashed = false
			rec.reusedFrom, rec.priorIndex = i, i
			next, retained := c.fp.appendRecord(c.frameSeq, rec)
			c.fp.noteDamageRecord(next, rec.flags)
			c.nodePaintState(rec.n).index = retained
			if !rec.culled {
				rec.n.drawn = c.frameSeq
			}
			s.recordsCopied++
			s.indexWrites++
		}
	}
	if sameInheritance && fpParent(c.fp.currentRecord, &root) == fpParent(c.fp.previousRecord, &last) {
		kept := &c.fp.recordRanges
		next := matchedPaintRecords{paintRange{int(index), int(span.end)}, paintRange{start, c.fp.currentLen()}}
		if count := len(*kept); count != 0 && (*kept)[count-1].old.hi == next.old.lo && (*kept)[count-1].next.hi == next.next.lo {
			(*kept)[count-1].old.hi, (*kept)[count-1].next.hi = next.old.hi, next.next.hi
		} else {
			*kept = append(*kept, next)
		}
	}
	s.reused += int(span.end - index)
	return true
}

func (c *Context) scrollLayerCount() int {
	if c.scrollPaint == nil {
		return 0
	}
	return len(c.scrollPaint.layers)
}

func (c *Context) retainedPaintInputsMatch(list *paint.List, last fpNode) bool {
	s, span := &c.paintSubtrees, last.subtree
	for _, old := range s.priorTransforms[span.transforms.lo:span.transforms.hi] {
		n := old.node
		if n.paintBranch == c.paintEpoch || n.xf == nil ||
			paintAffineBits(n.xf(old.rect)) != paintAffineBits(old.matrix) {
			return false
		}
	}
	if span.scrolls.lo == span.scrolls.hi {
		return true
	}
	// Layer eligibility and pixel snapping depend on what precedes the
	// viewport. A kept prefix proves the same backdrop for every layer.
	if !s.priorScrollProof || len(c.shifts) != 0 || len(list.Ops) != 0 || s.omitted != int(last.a0) ||
		(s.omitted != 0 && (len(s.kept) != 1 || s.kept[0].old != (paintRange{0, s.omitted}))) {
		return false
	}
	for _, old := range s.priorScrollInputs[span.scrolls.lo:span.scrolls.hi] {
		if !old.matches(c) {
			return false
		}
	}
	return true
}

func (c *Context) appendRetainedPaintInputs(span paintSubtreeSpan, delta paintRecordOffsets) {
	s := &c.paintSubtrees
	s.transforms = append(s.transforms, s.priorTransforms[span.transforms.lo:span.transforms.hi]...)
	if span.scrolls.lo == span.scrolls.hi {
		return
	}
	for _, target := range c.prevScroll[span.scrolls.lo:span.scrolls.hi] {
		target.from += delta.hit
		target.to += delta.hit
		c.scrollTargets = append(c.scrollTargets, target)
	}
	s.scrollInputs = append(s.scrollInputs, s.priorScrollInputs[span.scrolls.lo:span.scrolls.hi]...)
	c.nextScrollRows = append(c.nextScrollRows, c.scrollRows[span.rows.lo:span.rows.hi]...)
	if c.scrollPaint != nil {
		f := c.scrollPaint
		for _, layer := range f.priorLayers[span.layers.lo:span.layers.hi] {
			layer.begin += int(delta.op)
			layer.end += int(delta.op)
			layer.bodyBegin += int(delta.op)
			layer.bodyEnd += int(delta.op)
			layer.first += int(delta.record)
			layer.last += int(delta.record)
			if layer.parent < span.layers.lo {
				layer.parent = f.current
			} else {
				layer.parent += delta.layer
			}
			layer.Damage, layer.Exposed, layer.ink = nil, nil, nil
			f.layers = append(f.layers, layer)
		}
	}
}

// culledPaintTail describes a contiguous run of children of the page root.
// A frame need only replay their semantic rects and owners while their layout
// and scroll translations stay the same.
type culledPaintTail struct {
	root          *node
	geometry      paintGeometry
	origin        geom.Point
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
	c.paintChildrenWithTail(l, n, ox, oy, clip, layer, &s.tail, &s.previousTail, s.tailDirty, s.rootArranged)
}

func (c *Context) paintChildrenWithTail(l *paint.List, n *node, ox, oy float32, clip geom.Rect, layer int, tail, prev *culledPaintTail, dirty, arranged bool) {
	s := &c.paintSubtrees
	origin := geom.Pt(ox, oy)
	canReuse := c.canRetainCulledTail(n, prev, origin, dirty, arranged)
	end := len(n.kids)
	if canReuse {
		end = prev.first
	}
	tail.root, tail.first, tail.count, tail.geometry, tail.origin = n, end, len(n.kids), n.paintGeometry(), origin
	for i := range end {
		child := n.kids[i]
		rects, owners := len(s.rects)+s.rectRanges.omitted, len(s.owners)+s.ownerRanges.omitted
		s.cullSafe = false
		s.cullScrolls = s.cullScrolls[:0]
		c.paintChild(l, child, ox, oy, clip, layer)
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

func (c *Context) canRetainCulledTail(root *node, prev *culledPaintTail, origin geom.Point, dirty, arranged bool) bool {
	s := &c.paintSubtrees
	if c.repaintAll || c.inFullLayoutFrame || arranged || dirty || c.keepFocusIn != 0 ||
		len(c.layoutUpdates) != 0 || len(c.layoutAfters) != 0 ||
		s.owned != s.priorOwned || prev.root != root || prev.first >= prev.count ||
		prev.count != len(root.kids) || !prev.geometry.equal(root.paintGeometry()) || prev.origin != origin {
		return false
	}
	for _, scroll := range prev.scrolls {
		if !scroll.same() {
			return false
		}
	}
	return true
}
