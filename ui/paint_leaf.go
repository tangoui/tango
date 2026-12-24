package ui

import (
	"image"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
)

// tryPaintLeaf preserves the published list and interaction data when one
// untransformed leaf has changed ink and its command range stays the same.
func (r *Runner) tryPaintLeaf() bool {
	c := r.c
	if !r.dmg.started || r.dmg.declared || r.dmg.unsafe || r.layoutFull || r.paintNeedsSeed ||
		c.a11yOn || r.editAware != 0 || r.stateOn || r.Animating() || !c.wakeAt.IsZero() ||
		!r.dmg.sameInteraction(c) ||
		c.declared || len(c.damage) != 0 || len(c.shifts) != 0 ||
		len(c.overlays) != 0 || len(r.dmg.overlays) != 0 || len(c.layoutAfters) != 0 || len(c.layoutUpdates) != 0 ||
		len(c.deferred) != 0 || c.kb.pending || r.list.IconNote != nil ||
		r.scrollPaint.published != nil || len(c.paintSubtrees.priorTransforms) != 0 {
		return false
	}
	// The direct path can only apply to one rebuilt leaf. Check the cheap
	// cardinality before walking retained records or linking touched layout.
	if len(c.paintMarked) > 1 {
		return false
	}
	fp := &c.fp
	ops := r.paintBuffer.ops
	if !fp.frameReady || !fp.ranges.published || fp.prevFlags != 0 || fp.paintEnd >= cap(ops) {
		return false
	}
	_, root, ok := c.previousPaintRecord(c.root, c.root.retainedPaint())
	if !ok || !root.subtree.reusable {
		return false
	}
	if !c.linkLeafPaintTouches() {
		return false
	}
	r.flushLayoutDirty()
	self, desc := c.root.ln.Dirty()
	if self || desc || len(c.paintMarked) != 1 {
		return false
	}
	n := c.paintMarked[0]
	if len(n.kids) != 0 || n.paintClipped != nil || n.over != nil ||
		n.hit || n.focus || n.ptr != 0 || n.clip || n.opacity != 0 || n.scroll != nil ||
		n.xf != nil || n.paintOffset() != nil || c.paintDeps[n] != nil ||
		!leafPainter(n) {
		return false
	}
	_, old, ok := c.previousPaintRecord(n, n.retainedPaint())
	if !ok || old.culled || old.xfOn || old.clips || old.opacity != 0 ||
		old.a0 < 0 || old.a0 >= old.a1 || old.a1 != old.b1 || int(old.a1) > fp.paintEnd ||
		old.subtree.hits.lo != old.subtree.hits.hi || old.subtree.focus.lo != old.subtree.focus.hi ||
		old.subtree.regions.lo != old.subtree.regions.hi || !n.paintGeometry().valid {
		return false
	}

	leaf := r.list
	leaf.Ops = r.leafPaintOps[:0]
	c.withEnv(n.env, func() { n.paintSelf(&leaf, n.paintGeometry().rect) })
	r.leafPaintOps = leaf.Ops
	defer clear(leaf.Ops)
	if len(leaf.Ops) != int(old.a1-old.a0) {
		return false
	}
	before, okBefore := leafInkBounds(ops[old.a0:old.a1])
	after, okAfter := leafInkBounds(leaf.Ops)
	if !okBefore || !okAfter {
		return false
	}
	r.prepareLeafPaintShadow(n)

	// Only this record's content changed. A later normal frame can match
	// the same slot and hash its new commands if it needs a fingerprint.
	fp.ranges.store.slot(n.retainedPaint().index).record.hashed = false
	fp.prevHashed = false
	fp.scannedCommands, fp.matchedRecords = 0, 0
	r.paintBuffer.copiedCommands = len(leaf.Ops)
	r.paintBuffer.overwrites, r.paintBuffer.splices, r.paintBuffer.movedBytes = 1, 0, 0
	c.paintSubtrees.visited, c.paintSubtrees.recordsCopied, c.paintSubtrees.indexWrites = 0, 0, 0
	copy(ops[old.a0:old.a1], leaf.Ops)
	clear(ops[fp.paintEnd:])
	r.list.Ops = ops[:fp.paintEnd]
	damage := before.Union(after).Intersect(old.clip)
	r.lastDirty = r.dmg.pixels[:0]
	if damage.Empty() {
		r.list.Add(paint.Damage{})
		if r.lastDirty == nil {
			r.lastDirty = []image.Rectangle{}
		}
	} else {
		r.list.Damage(damage)
		r.lastDirty = append(r.lastDirty, damagePixels(damage, r.renderScale))
	}
	r.dmg.pixels = r.lastDirty
	r.paintBuffer.ops = r.list.Ops
	r.dmg.now = c.now
	n.abs, n.scr, n.drawn = n.paintGeometry().rect, old.rect, c.frameSeq
	c.paintFrameBegun = false
	r.checkPaintShadow(r.lastDirty)
	return true
}

// A rebuilt scope can use the same path when it recreated just one label or box
// and all touched layout child lists are unchanged.
func (c *Context) linkLeafPaintTouches() bool {
	if len(c.layoutTouchInputs) == 0 {
		return true
	}
	if len(c.layoutTouchInputs) > 8 {
		return false
	}
	var leaf *node
	for _, touch := range c.layoutTouchInputs {
		n := touch.node
		children := n.ln.Children
		if len(n.kids) != len(children) || len(children) > 8 {
			return false
		}
		for i, child := range n.kids {
			if children[i] != &child.ln {
				return false
			}
		}
		if touch.rebuilt {
			if leaf != nil || len(children) != 0 || !n.layoutLinked || !leafPainter(n) {
				return false
			}
			leaf = n
		}
	}
	if leaf == nil {
		return false
	}
	c.linkTouched()
	return true
}

func leafPainter(n *node) bool {
	return n.labelPainter() != nil || n.paint != nil && appendOnlyPainter(n.paint, boxPaintCode)
}

// leafInkBounds is limited to the commands a plain label or box emits.
// Glyph extents use the same conservative bounds as damage fingerprints.
func leafInkBounds(ops []paint.Op) (geom.Rect, bool) {
	var bounds geom.Rect
	for _, op := range ops {
		switch x := op.(type) {
		case paint.FillRect:
			bounds = bounds.Union(x.Rect)
		case paint.StrokeRect:
			bounds = bounds.Union(x.Rect.Expand(x.Width))
		case paint.Text:
			if len(x.Shadows) != 0 || x.Stroke.Visible() {
				return geom.Rect{}, false
			}
			for _, g := range x.Glyphs {
				if _, known := g.Src.(*text.Face); !known {
					return geom.Rect{}, false
				}
				size := abs32(g.Size)
				bounds = bounds.Union(geom.R(x.Origin.X+g.X-size/2, x.Origin.Y+g.Y-1.5*size, 2.5*size, 2*size))
			}
		default:
			return geom.Rect{}, false
		}
	}
	return bounds, true
}
