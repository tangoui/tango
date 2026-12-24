package ui

import (
	"slices"

	"github.com/tangoui/tango/ui/geom"
)

type artifactRanges struct {
	kept    []retainedOps
	omitted int
}

func (r *artifactRanges) reset() {
	r.kept = r.kept[:0]
	r.omitted = 0
}

func (r *artifactRanges) keep(recorded int, span paintRange) {
	if span.lo == span.hi {
		return
	}
	r.omitted += span.hi - span.lo
	end := recorded + r.omitted
	if n := len(r.kept); n > 0 {
		previous := &r.kept[n-1]
		if previous.recordedAt == recorded && previous.old.hi == span.lo {
			previous.old.hi, previous.end = span.hi, end
			return
		}
	}
	r.kept = append(r.kept, retainedOps{old: span, end: end, recordedAt: recorded})
}

func (r *artifactRanges) ordered() bool {
	end := 0
	for _, span := range r.kept {
		if span.old.lo < end {
			return false
		}
		end = span.old.hi
	}
	return true
}

func snapshotArtifacts[T any](old, recorded []T, ranges artifactRanges) []T {
	all := make([]T, 0, len(recorded)+ranges.omitted)
	start := 0
	for _, span := range ranges.kept {
		all = append(all, recorded[start:span.recordedAt]...)
		all = append(all, old[span.old.lo:span.old.hi]...)
		start = span.recordedAt
	}
	return append(all, recorded[start:]...)
}

// Pointer regions use the hit range of their fingerprint record. The
// region itself can then be kept even when earlier hits move the range.
func (c *Context) pointerRegionHits(g *ptrRegion) (int, int) {
	if g.node == nil {
		return g.from, g.to
	}
	if index, ok := c.currentPaintIndex(g.node, true); ok {
		at := c.fp.currentRecord
		if c.fp.ranges.published {
			at = c.fp.previousRecord
		}
		hits := at(index).subtree.hits
		return hits.lo, hits.hi
	}
	return g.from, g.to
}

func (c *Context) resolvedPointerRegions(regions []ptrRegion) []ptrRegion {
	for i := range regions {
		g := &regions[i]
		g.from, g.to = c.pointerRegionHits(g)
		g.node = nil
	}
	return regions
}

func spliceArtifacts[T any](old, recorded []T, ranges artifactRanges) []T {
	if !ranges.ordered() {
		return snapshotArtifacts(old, recorded, ranges)
	}
	oldEnd, newEnd := len(old), len(recorded)
	for i := len(ranges.kept) - 1; i >= 0; i-- {
		span := ranges.kept[i]
		old = slices.Replace(old, span.old.hi, oldEnd, recorded[span.recordedAt:newEnd]...)
		oldEnd, newEnd = span.old.lo, span.recordedAt
	}
	return slices.Replace(old, 0, oldEnd, recorded[:newEnd]...)
}

func removeUnpainted[T any](old []T, ranges artifactRanges, id func(T) ID, written map[ID]struct{}, remove func(ID)) {
	if !ranges.ordered() {
		// Visual order changes still retain the identity of moved entries.
		for _, span := range ranges.kept {
			for _, entry := range old[span.old.lo:span.old.hi] {
				written[id(entry)] = struct{}{}
			}
		}
		for _, entry := range old {
			if key := id(entry); !hasPaintID(written, key) {
				remove(key)
			}
		}
		return
	}
	end := 0
	for _, span := range ranges.kept {
		for _, entry := range old[end:span.old.lo] {
			if key := id(entry); !hasPaintID(written, key) {
				remove(key)
			}
		}
		end = span.old.hi
	}
	for _, entry := range old[end:] {
		if key := id(entry); !hasPaintID(written, key) {
			remove(key)
		}
	}
}

type paintRectChange struct {
	paintRectEntry
	removed bool
}

func hasPaintID(ids map[ID]struct{}, id ID) bool {
	_, ok := ids[id]
	return ok
}

func (c *Context) nextHitCount() int {
	return len(c.nextHits) + c.paintSubtrees.hitRanges.omitted
}

func (c *Context) beginPaintRectMap() {
	s := &c.paintSubtrees
	if c.fullPaint || c.seedPaint {
		clear(c.nextRects)
		clear(c.owner)
		clear(s.priorOwners)
		s.priorOwners, s.priorRects, s.rectChanges = s.priorOwners[:0], s.priorRects[:0], s.rectChanges[:0]
		s.tail, s.previousTail = s.tail.empty(), s.previousTail.empty()
		s.scrollTail, s.previousScrollTail = s.scrollTail.empty(), s.previousScrollTail.empty()
		return
	}
	for _, change := range s.rectChanges {
		if change.removed {
			delete(c.nextRects, change.id)
		} else {
			c.nextRects[change.id] = change.rect
		}
	}
	s.rectChanges = s.rectChanges[:0]
	s.preserveTail = s.tail.first < s.tail.count
}

func (c *Context) finishPaintMaps() {
	s := &c.paintSubtrees
	removeUnpainted(s.priorRects, s.rectRanges, func(entry paintRectEntry) ID { return entry.id }, s.rectWritten, func(id ID) {
		delete(c.nextRects, id)
		s.rectChanges = append(s.rectChanges, paintRectChange{paintRectEntry: paintRectEntry{id: id}, removed: true})
	})
	s.priorRects = spliceArtifacts(s.priorRects, s.rects, s.rectRanges)
	if c.owner != nil {
		removeUnpainted(s.priorOwners, s.ownerRanges, func(entry paintOwnerEntry) ID { return entry.id }, s.ownerWritten, func(id ID) { delete(c.owner, id) })
		s.priorOwners = spliceArtifacts(s.priorOwners, s.owners, s.ownerRanges)
	} else {
		clear(s.priorOwners)
		s.priorOwners = s.priorOwners[:0]
	}
}

func (c *Context) recordedPaintRect(id ID) (geom.Rect, bool) {
	if rect, ok := scrollRowRect(c.nextScrollRows, id); ok {
		return rect, true
	}
	if c.fullPaint {
		rect, ok := c.nextRects[id]
		return rect, ok
	}
	s := &c.paintSubtrees
	if hasPaintID(s.rectWritten, id) {
		rect, ok := c.nextRects[id]
		return rect, ok
	}
	for _, span := range s.rectRanges.kept {
		for _, entry := range s.priorRects[span.old.lo:span.old.hi] {
			if entry.id == id {
				return entry.rect, true
			}
		}
	}
	return geom.Rect{}, false
}

func (c *Context) paintOwner(id ID) *rscope {
	s := &c.paintSubtrees
	if c.fullPaint || c.painting == nil || hasPaintID(s.ownerWritten, id) {
		return c.owner[id]
	}
	for _, span := range s.ownerRanges.kept {
		for _, entry := range s.priorOwners[span.old.lo:span.old.hi] {
			if entry.id == id {
				return entry.scope
			}
		}
	}
	return nil
}
