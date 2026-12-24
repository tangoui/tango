package ui

import (
	"image/color"
	"math"
	"unsafe"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
)

// Paint fingerprints: the safety net under the redraw hints.
//
// Damage and ScrollShift declarations are a performance hint, and a
// partial frame is only correct when every pixel that changed is covered.
// Widgets that do not declare (most of them) would leave stale pixels the
// moment another widget declares something. So, in every frame that ends
// up partial, the Runner compares what each node painted with what it
// painted the frame before and damages the nodes whose output changed:
//
//   - paintNode records, per node, the ranges of the frame's paint.List its
//     own paint and over functions filled (not its children's, which have
//     their own records), its screen rect, the clip it was painted under
//     and the transform it was painted through (fpNode). This is all a
//     frame pays when it is not partial.
//   - A partial frame hashes every record (fpState.hash): the ops, with
//     their coordinates relative to the node's origin, the node's size and
//     the opacity and transform it inherits. The previous frame's records
//     and ops are kept (one frame, by swapping slices), so when the last
//     frame was not partial its records are hashed then, lazily, instead
//     of hashing every frame "just in case". This relies on display list
//     data not being modified once recorded (already the rule for paths
//     and images, see paint.FillPath and paint.Image).
//   - Records are matched by node ID. A node whose hash, rect or clip
//     changed is damaged where it painted last frame (and where a
//     ScrollShift copy carried those pixels) and where it paints now; new
//     nodes are damaged where they paint, vanished ones where they painted.
//     A node inside a ScrollShift's content that moved by exactly the
//     shift's delta and painted the same thing is left to the copy.
//   - A node's fingerprint covers its own ops only. A paint.BackdropBlur
//     also shows what was painted under it, so the Runner damages every
//     blur a change (or a scroll copy) reaches after the fingerprints
//     (addBlurDamage in damage.go).
//   - A node that declared its own damage while painting (Context.Damage,
//     Box.ScrollShift or paint.List hint ops from its paint or over
//     function: a code editor) is trusted: its declarations are finer than
//     a fingerprint, which only knows that something in the node changed.

// fpPad pads the painted bounds of what a node draws through a rotating or
// skewing transform: its anti-aliased edges reach about a pixel beyond the
// transformed bounding box. Other bounds need no pad: they are already
// conservative (strokes, paths, shadows, glyphs) and dirty rects are
// rounded out to whole device pixels, so a node that changes inside the
// rect a widget declared for it adds nothing.
const fpPad = 1

// fpNode is what paintNode records about one painted node.
type fpNode struct {
	id     ID
	n      *node // this frame's node (shift classification)
	parent int32 // index of the parent's record, -1 for roots
	// [a0, a1): the node's opacity group, paint function and clip push;
	// [b0, b1): its clip pop, over function and opacity pop.
	a0, a1, b0, b1 int32
	sh, shKids     int16 // c.shifts index the node / its kids move with, -1 none
	self           bool  // declared its own damage while painting
	paintEffects   bool  // callback schedules work beyond this display list
	clips          bool
	culled         bool // paintNode pushed a clip around the children
	xfOn           bool
	opacity        float32
	org            geom.Point // paint-space origin (the r passed to paint)
	rect           geom.Rect  // screen rect
	clip           geom.Rect  // screen-space clip it was painted under
	xf             geom.Affine
	clipRadii      geom.Radii
	subtree        paintSubtreeSpan
	flags          damageOpFlags
	reusedFrom     int32
	priorIndex     int32
	hashed         bool

	// Filled in by fpState.hash.
	inh uint64    // inherited opacity and transform
	sum uint64    // fingerprint of the node's own drawing
	vis geom.Rect // screen bounds of that drawing, padded and clipped
}

// fpState is the Runner's fingerprint bookkeeping.
type fpState struct {
	scannedCommands int
	matchedRecords  int
	recordRanges    []matchedPaintRecords
	cur, prev       []fpNode // full reference records used by the paint shadow
	ranges          paintRecordFrame
	prevOps         []paint.Op // the last frame's display list (records index it)
	frameFlags      damageOpFlags
	prevFlags       damageOpFlags
	frameReady      bool
	hintRecords     []paintRange
	paintEnd        int
	ownedImages     []int // draw indices of immutable widget-owned bitmaps
	prevHashed      bool  // prev's sums are computed
	unbounded       bool  // a record uses drawing we cannot safely bound
	prevUnbounded   bool
	parent          int32 // record of the node being painted (-1: none)
	idx             map[ID]int32
	used            []bool
	stack           []geom.Affine
	unknown         uint64 // makes unhashable ops differ every time
}

// fpBegin starts a frame with the previous renderer buffer still readable.
func (s *fpState) fpBegin(last []paint.Op) {
	s.cur = s.cur[:0]
	s.ranges.begin()
	s.ranges.store.offsetLookups = 0
	s.recordRanges = s.recordRanges[:0]
	s.matchedRecords = 0
	s.scannedCommands = 0
	s.frameFlags = 0
	s.frameReady = true
	s.hintRecords = s.hintRecords[:0]
	s.paintEnd = 0
	s.ownedImages = s.ownedImages[:0]
	s.parent = -1
	s.prevOps = last
}

// fpEnd ends a frame: its records become the baseline of the next one.
func (s *fpState) fpEnd(hashed bool) {
	if s.ranges.active {
		s.ranges.store.byPosition = s.ranges.store.byPosition[:0]
		s.ranges.commit()
		s.ranges.begin()
		s.ranges.published = true
	} else {
		s.prev, s.cur = s.cur, s.prev[:0]
	}
	s.prevHashed = hashed
	s.prevFlags = s.frameFlags
	s.prevUnbounded = hashed && s.unbounded
}

func (s *fpState) currentLen() int {
	if s.ranges.active {
		return int(s.ranges.count)
	}
	return len(s.cur)
}

func (s *fpState) previousLen() int {
	if s.ranges.active {
		return int(s.ranges.store.count(s.ranges.store.root))
	}
	return len(s.prev)
}

func (s *fpState) currentRecord(index int32) fpNode {
	if !s.ranges.active {
		return s.cur[index]
	}
	f := &s.ranges
	run := f.runAt(index)
	position := index - run.start
	if run.prior < 0 {
		return f.store.slot(f.slots[run.fresh+position]).record
	}
	if patch, ok := f.patches[index]; ok {
		return patch
	}
	old := run.prior + position
	rec := s.previousRecord(old)
	run.delta.apply(&rec)
	if position == 0 {
		rec.parent = run.parent
	}
	rec.sh, rec.shKids = -1, -1
	rec.priorIndex, rec.reusedFrom = old, old
	return rec
}

func (s *fpState) setCurrentRecord(index int32, rec fpNode) {
	if !s.ranges.active {
		s.cur[index] = rec
		return
	}
	f := &s.ranges
	run := f.runAt(index)
	if run.prior < 0 {
		f.store.slot(f.slots[run.fresh+index-run.start]).record = rec
		return
	}
	if f.patches == nil {
		f.patches = make(map[int32]fpNode)
	}
	f.patches[index] = rec
}

func (s *fpState) freshRecord(index int32) *fpNode {
	if !s.ranges.active {
		return &s.cur[index]
	}
	run := s.ranges.runAt(index)
	return &s.ranges.store.slot(s.ranges.slots[run.fresh+index-run.start]).record
}

func (s *fpState) previousRecord(index int32) fpNode {
	if !s.ranges.active {
		return s.prev[index]
	}
	_, rec := s.ranges.store.at(index)
	return rec
}

func (s *fpState) previousSnapshot() []fpNode {
	result := make([]fpNode, s.previousLen())
	for i := range result {
		result[i] = s.previousRecord(int32(i))
	}
	return result
}

func (s *fpState) appendRecord(frame uint64, rec fpNode) (int32, retainedPaintIndex) {
	index := int32(s.currentLen())
	slot := index
	if s.ranges.active {
		slot = s.ranges.append(frame, rec)
	} else {
		s.cur = append(s.cur, rec)
	}
	return index, retainedPaintIndex{frame: frame, index: slot}
}

func (c *Context) previousPaintRecord(n *node, index retainedPaintIndex) (int32, fpNode, bool) {
	if c.fp.ranges.active {
		return c.fp.ranges.store.lookup(index, n)
	}
	if index.frame+1 == c.frameSeq && index.index >= 0 && int(index.index) < len(c.fp.prev) {
		rec := c.fp.prev[index.index]
		return index.index, rec, rec.n == n
	}
	return 0, fpNode{}, false
}

func (c *Context) previousPaintIndex(n *node, index retainedPaintIndex) (int32, bool) {
	if c.fp.ranges.active {
		return c.fp.ranges.store.lookupPosition(index, n, nil)
	}
	at, _, ok := c.previousPaintRecord(n, index)
	return at, ok
}

func (c *Context) currentPaintIndex(n *node, descendants bool) (int32, bool) {
	f := &c.fp.ranges
	index := n.retainedPaint()
	if index.frame == c.frameSeq {
		if !f.active {
			return index.index, true
		}
		return f.store.slot(index.index).position, true
	}
	if direct, ok := f.roots[n]; ok {
		return direct, true
	}
	if descendants && f.active && !c.fullPaint {
		old, ok := c.previousPaintIndex(n, index)
		if ok {
			if f.published {
				return old, true
			}
			return f.currentIndex(old)
		}
	}
	return 0, false
}

func (c *Context) nodeDrawn(n *node) bool {
	if n.drawn == c.frameSeq {
		return true
	}
	index, ok := c.currentPaintIndex(n, true)
	if !ok {
		return false
	}
	if c.fp.ranges.published {
		return !c.fp.previousRecord(index).culled
	}
	return !c.fp.currentRecord(index).culled
}

// fpOpen appends the record of n, painted at r (paint space) under clip
// (paint space), and returns its index.
func (c *Context) fpOpen(n *node, r, clip geom.Rect, ops int) int32 {
	s := &c.fp
	previous := int32(-1)
	old := n.retainedPaint()
	if index, ok := c.previousPaintIndex(n, old); ok {
		previous = index
	}
	rec := fpNode{
		id: n.id, n: n, parent: s.parent, a0: int32(ops), sh: -1, shKids: -1, reusedFrom: -1, priorIndex: previous,
		xfOn: c.paintXfOn, xf: c.paintXf, opacity: n.opacity, clips: n.clip || n.scroll != nil,
		org: r.Min(), rect: n.scr, clip: c.screenRect(clip),
	}
	if n.clip || n.scroll != nil {
		rec.clipRadii = n.radii
	}
	rec.setInheritance(s.currentRecord)
	index, retained := s.appendRecord(c.frameSeq, rec)
	c.nodePaintState(n).index = retained
	c.paintSubtrees.indexWrites++
	return index
}

// setInheritance records the part of a fingerprint supplied by ancestors.
func (rec *fpNode) setInheritance(at func(int32) fpNode) {
	var inh uint64
	if p := rec.parent; p >= 0 {
		parent := at(p)
		inh = fpRadii(fpMix(parent.inh, uint64(math.Float32bits(parent.opacity))), parent.clipRadii)
		if !parent.clipRadii.IsZero() {
			inh = fpMix(fpMix(inh, fpPair(parent.rect.X-rec.rect.X, parent.rect.Y-rec.rect.Y)), fpPair(parent.rect.W, parent.rect.H))
		}
	}
	if rec.xfOn {
		m := rec.xf
		inh = fpMix(fpMix(fpMix(inh, fpPair(m.A, m.B)), fpPair(m.C, m.D)), fpPair(m.E, m.F))
	}
	if inh != rec.inh {
		rec.hashed = false
		rec.inh = inh
	}
}

// hash computes the complete reference, including nodes with cached bounds.
func (s *fpState) hash(recs []fpNode, ops []paint.Op) {
	s.unbounded = false
	at := func(index int32) fpNode { return recs[index] }
	for i := range recs {
		rec := &recs[i]
		rec.setInheritance(at)
		s.hashNode(rec, paintCommands{recorded: ops})
	}
}

// hashNode visits only the two spans contributed by this node.
func (s *fpState) hashNode(rec *fpNode, ops paintCommands) {
	if rec.culled {
		rec.sum, rec.vis, rec.hashed = 0, geom.Rect{}, true
		return
	}
	m := geom.Identity()
	if rec.xfOn {
		m = rec.xf
	}
	h := fpMix(fpMix(fpSeed, rec.inh), fpPair(rec.rect.W, rec.rect.H))
	s.stack = append(s.stack[:0], m)
	var bounds geom.Rect
	ops.visit(int(rec.a0), int(rec.a1), func(span []paint.Op) {
		h, bounds = s.scan(rec, span, h, bounds)
	})
	// Only paintNode's own clip and opacity may span the children.
	wantDepth := 1
	if rec.clips {
		wantDepth++
	}
	if rec.opacity > 0 {
		wantDepth++
	}
	s.unbounded = s.unbounded || len(s.stack) != wantDepth
	// The two ranges surround the children. A draw moving across
	// that boundary can change which pixels are visible.
	h = fpMix(h, uint64(rec.a1-rec.a0))
	ops.visit(int(rec.b0), int(rec.b1), func(span []paint.Op) {
		h, bounds = s.scan(rec, span, h, bounds)
	})
	s.unbounded = s.unbounded || len(s.stack) != 1
	rec.sum = h
	rec.vis = bounds.Intersect(rec.clip)
	rec.hashed = true
}

func (s *fpState) ensurePreviousBounds(index int32, rec *fpNode) {
	if rec.hashed {
		return
	}
	s.hashNode(rec, paintCommands{recorded: s.prevOps, scanned: &s.scannedCommands})
	if s.ranges.active {
		slot, _ := s.ranges.store.at(index)
		original := &s.ranges.store.slot(slot).record
		original.sum, original.vis, original.hashed = rec.sum, rec.vis, true
	} else {
		s.prev[index] = *rec
	}
}

func (s *fpState) ensureNodeBounds(rec *fpNode, ops paintCommands) {
	if !rec.hashed {
		s.hashNode(rec, ops)
	}
}

// scan hashes ops (coordinates relative to rec.org) into h and adds their
// screen bounds to b.
func (s *fpState) scan(rec *fpNode, ops []paint.Op, h uint64, b geom.Rect) (uint64, geom.Rect) {
	o := rec.org
	add := func(r geom.Rect) {
		if m := &s.stack[len(s.stack)-1]; *m != (geom.Affine{A: 1, D: 1}) {
			r = m.Bounds(r)
			if m.B != 0 || m.C != 0 {
				r = r.Expand(fpPad)
			}
		}
		b = b.Union(r)
	}
	rel := func(h uint64, r geom.Rect) uint64 {
		return fpMix(fpMix(h, fpPair(r.X-o.X, r.Y-o.Y)), fpPair(r.W, r.H))
	}
	for _, op := range ops {
		switch v := op.(type) {
		case paint.FillRect:
			h = fpRadii(fpColor(rel(fpMix(h, 1), v.Rect), v.Color), v.Radii)
			add(v.Rect)
		case paint.StrokeRect:
			h = fpRadii(fpColor(rel(fpMix(h, 2), v.Rect), v.Color), v.Radii)
			h = fpMix(h, uint64(math.Float32bits(v.Width)))
			for _, d := range v.Dash {
				h = fpMix(h, uint64(math.Float32bits(d)))
			}
			add(v.Rect.Expand(v.Width))
		case paint.ShadowRect:
			sh := v.Shadow
			h = fpRadii(fpColor(rel(fpMix(h, 3), v.Rect), sh.Color), v.Radii)
			h = fpMix(fpMix(h, fpPair(sh.X, sh.Y)), fpPair(sh.Blur, sh.Spread))
			add(v.Rect.Offset(sh.X, sh.Y).Expand(abs32(sh.Spread) + 1.5*abs32(sh.Blur) + 1))
		case paint.FillPath:
			var pb geom.Rect
			h, pb = fpPath(fpColor(fpMix(h, 4), v.Color), v.Path, o)
			add(pb)
		case paint.LinearGradient:
			h = fpRadii(rel(fpMix(h, 5), v.Rect), v.Radii)
			h = fpMix(fpMix(h, fpPair(v.P0.X-o.X, v.P0.Y-o.Y)), fpPair(v.P1.X-o.X, v.P1.Y-o.Y))
			h = fpColor(fpColor(h, v.From), v.To)
			add(v.Rect)
		case paint.Gradient:
			h = fpRadii(rel(fpMix(h, 6+uint64(v.Kind)<<8), v.Rect), v.Radii)
			h = fpMix(fpMix(h, fpPair(v.Start.X-o.X, v.Start.Y-o.Y)), fpPair(v.End.X-o.X, v.End.Y-o.Y))
			for _, st := range v.Stops {
				h = fpColor(fpMix(h, uint64(math.Float32bits(st.Offset))), st.Color)
			}
			if v.Path != nil {
				var pb geom.Rect
				h, pb = fpPath(h, v.Path, o)
				add(pb)
			} else {
				add(v.Rect)
			}
		case paint.Checker:
			h = fpRadii(rel(fpMix(h, 7), v.Rect), v.Radii)
			h = fpColor(fpColor(fpMix(h, uint64(math.Float32bits(v.Cell))), v.A), v.B)
			add(v.Rect)
		case paint.Text:
			h = fpColor(fpMix(fpMix(h, 8), fpPair(v.Origin.X-o.X, v.Origin.Y-o.Y)), v.Color)
			var stroke float32
			if v.Stroke.Visible() {
				stroke = v.Stroke.Width
				h = fpColor(fpMix(h, uint64(math.Float32bits(stroke))), v.Stroke.Color)
			}
			for _, layer := range v.Shadows {
				h = fpColor(fpMix(fpMix(h, fpPair(layer.X, layer.Y)), uint64(math.Float32bits(layer.Blur))), layer.Color)
			}
			if len(v.Shadows) != 0 {
				b := v.ShadowBounds(geom.Identity(), 1)
				add(geom.R(float32(b.Min.X), float32(b.Min.Y), float32(b.Dx()), float32(b.Dy())))
			}
			var src uint64
			// A glyph's outline is unknown here: assume it stays within an
			// em above, two ems right and half an em around its origin
			// (wide glyphs, synthetic italics, accents).
			x0, y0 := float32(math.Inf(1)), float32(math.Inf(1))
			x1, y1 := float32(math.Inf(-1)), float32(math.Inf(-1))
			for i := range v.Glyphs {
				g := &v.Glyphs[i]
				if id := fpIdentity(g.Src); i == 0 || id != src {
					src = id
					h = fpMix(h, id)
					if _, ok := g.Src.(*text.Face); g.Src != nil && !ok {
						s.unbounded = true
					}
				}
				h = fpMix(fpMix(h, uint64(g.ID)<<32|uint64(math.Float32bits(g.Size))), fpPair(g.X, g.Y))
				if g.Skew != 0 {
					h = fpMix(h, uint64(math.Float32bits(g.Skew)))
				}
				sz := abs32(g.Size)
				x0, y0 = min(x0, g.X-sz/2), min(y0, g.Y-1.5*sz)
				x1, y1 = max(x1, g.X+2*sz), max(y1, g.Y+sz/2)
			}
			if x1 > x0 {
				add((geom.Rect{X: v.Origin.X + x0, Y: v.Origin.Y + y0, W: x1 - x0, H: y1 - y0}).Expand(stroke))
			}
		case paint.Image:
			// Renderers cache images by value (pointer); in-place pixel
			// changes need InvalidateImage and a declaration.
			h = fpRadii(rel(fpMix(fpMix(h, 9), fpIdentity(v.Img)), v.Rect), v.Radii)
			add(v.Rect)
		case paint.ExternalTexture:
			h = fpRadii(fpColor(rel(fpMix(h, 16), v.Rect), v.Fallback), v.Radii)
			h = fpMix(fpMix(fpMix(fpMix(h, uint64(v.Handle)), v.Gen), uint64(v.W)), uint64(v.H))
			if v.Video != nil {
				h = fpMix(h, fpIdentity(v.Video.Source))
			}
			add(v.Rect)
		case paint.BackdropBlur:
			// What it draws depends on what lies under it too: the Runner
			// damages it whenever a change reaches it (addBlurDamage).
			h = fpRadii(rel(fpMix(h, 14), v.Rect), v.Radii)
			h = fpMix(h, uint64(math.Float32bits(v.Radius)))
			add(v.Rect)
		case paint.PushClip:
			h = fpRadii(rel(fpMix(h, 10), v.Rect), v.Radii)
			s.stack = append(s.stack, s.stack[len(s.stack)-1])
		case paint.PushOpacity:
			h = fpMix(fpMix(h, 11), uint64(math.Float32bits(v.Alpha)))
			s.stack = append(s.stack, s.stack[len(s.stack)-1])
		case paint.PushTransform:
			// Conjugate by the node's origin, so a node that moves
			// rigidly hashes the same: M'(q) = M(q+o) - o.
			m := v.M
			e := m.A*o.X + m.C*o.Y + m.E - o.X
			f := m.B*o.X + m.D*o.Y + m.F - o.Y
			h = fpMix(fpMix(fpMix(fpMix(h, 12), fpPair(m.A, m.B)), fpPair(m.C, m.D)), fpPair(e, f))
			s.stack = append(s.stack, s.stack[len(s.stack)-1].Mul(m))
		case paint.Pop:
			h = fpMix(h, 13)
			if len(s.stack) > 1 {
				s.stack = s.stack[:len(s.stack)-1]
			} else {
				s.unbounded = true
			}
		case paint.Damage, paint.ScrollRegion:
			rec.self = true // hints recorded by the node's own paint
		default:
			s.unknown++
			h = fpMix(h, s.unknown|1<<63)
		}
	}
	return h, b
}

// fingerprintDamage appends to dam the damage of the nodes whose painting
// changed without a declaration (see the top of this file). ops is this
// frame's display list.
func (c *Context) fingerprintDamage(dam []geom.Rect, ops []paint.Op, inferred bool) ([]geom.Rect, bool) {
	s := &c.fp
	if !s.prevHashed {
		s.hash(s.prev, s.prevOps)
		s.prevHashed = true
		s.prevUnbounded = s.unbounded
	}
	s.hash(s.cur, ops)
	strict := inferred || c.runner != nil && c.runner.cpu != nil
	if strict && (s.unbounded || s.prevUnbounded) {
		return dam, false
	}
	return c.damageFromRecords(dam, paintCommands{recorded: ops}, inferred, false)
}

// damageFromRecords matches records by paint order and by ID when the order
// changes. Incremental frames scan draw operations only for new, edited,
// moved or removed records.
func (c *Context) damageFromRecords(dam []geom.Rect, ops paintCommands, inferred, incremental bool) ([]geom.Rect, bool) {
	s := &c.fp
	strict := inferred || c.runner != nil && c.runner.cpu != nil
	orderedRanges := false
	if incremental {
		s.unbounded = false
		if strict && (s.frameFlags|s.prevFlags)&damageUnbounded != 0 {
			return dam, false
		}
		orderedRanges = len(c.shifts) == 0 && len(s.recordRanges) > 0 && s.recordsInOrder()
		if s.ranges.active && s.densePreviousMatch(orderedRanges) {
			store := &s.ranges.store
			if len(store.byPosition) == 0 {
				store.indexPositions()
			}
			defer func() { store.byPosition = store.byPosition[:0] }()
		}
	}

	// The ScrollShift each node moves with, as layoutShiftDamage decides
	// it: the content of a Box.ScrollShift moves with its kids, the kids
	// of a scroll container move.
	if len(c.shifts) > 0 {
		for i := range s.currentLen() {
			rec := s.currentRecord(int32(i))
			in := int16(-1)
			if rec.parent >= 0 {
				in = s.currentRecord(rec.parent).shKids
			}
			own := int16(-1)
			for k := range c.shifts {
				if c.shifts[k].content == rec.n {
					own = int16(k)
					break
				}
			}
			switch {
			case own < 0:
				rec.sh, rec.shKids = in, in
			case rec.n.scroll == nil:
				rec.sh, rec.shKids = own, own
			default:
				rec.sh, rec.shKids = in, own
			}
			s.setCurrentRecord(int32(i), rec)
		}
	}

	if orderedRanges {
		oldEnd, newEnd := 0, 0
		for _, span := range s.recordRanges {
			var ok bool
			dam, ok = c.damageRecordGap(dam, ops, paintRange{oldEnd, span.old.lo}, paintRange{newEnd, span.next.lo}, inferred, strict, incremental)
			if !ok {
				return dam, false
			}
			oldEnd, newEnd = span.old.hi, span.next.hi
		}
		return c.damageRecordGap(dam, ops, paintRange{oldEnd, s.previousLen()}, paintRange{newEnd, s.currentLen()}, inferred, strict, incremental)
	}
	return c.damageRecordGap(dam, ops, paintRange{0, s.previousLen()}, paintRange{0, s.currentLen()}, inferred, strict, incremental)
}

// Index the old tree once when a match must visit a large fraction of
// its records. Sparse retained ranges keep their logarithmic gap lookups.
func (s *fpState) densePreviousMatch(orderedRanges bool) bool {
	if !orderedRanges {
		return true
	}
	previous := s.previousLen()
	changed := previous
	for _, span := range s.recordRanges {
		changed -= span.old.hi - span.old.lo
	}
	return changed >= (previous+1)/2
}

type matchedPaintRecords struct {
	old, next paintRange
}

// recordsInOrder checks only the edits between retained spans. When a
// retained node crosses one of those spans, use the general matcher.
func (s *fpState) recordsInOrder() bool {
	oldEnd, newEnd := 0, 0
	for _, span := range s.recordRanges {
		if span.old.lo < oldEnd || !s.matchGapOrder(oldEnd, span.old.lo, newEnd, span.next.lo) {
			return false
		}
		oldEnd, newEnd = span.old.hi, span.next.hi
	}
	return s.matchGapOrder(oldEnd, s.previousLen(), newEnd, s.currentLen())
}

func (s *fpState) matchGapOrder(oldStart, oldEnd, newStart, newEnd int) bool {
	for i := newStart; i < newEnd; i++ {
		previous := int(s.currentRecord(int32(i)).priorIndex)
		if previous >= 0 && (previous < oldStart || previous >= oldEnd) {
			return false
		}
	}
	return true
}

func (c *Context) damageRecordGap(dam []geom.Rect, ops paintCommands, old, next paintRange, inferred, strict, incremental bool) ([]geom.Rect, bool) {
	s := &c.fp
	var used []bool
	byIndex := true // records still line up with last frame's
	last := int32(old.lo - 1)
	for i := next.lo; i < next.hi; i++ {
		s.matchedRecords++
		cr := s.currentRecord(int32(i))
		j := int32(-1)
		aligned := old.lo + i - next.lo
		if byIndex && aligned < old.hi && s.previousRecord(int32(aligned)).id == cr.id {
			j = int32(aligned)
		} else {
			if byIndex {
				byIndex = false
				used = s.resetUsed(old.hi-old.lo, i-next.lo)
				if s.idx == nil {
					s.idx = make(map[ID]int32, old.hi-old.lo)
				}
				clear(s.idx)
				for k := old.lo; k < old.hi; k++ {
					s.idx[s.previousRecord(int32(k)).id] = int32(k)
				}
			}
			if k, ok := s.idx[cr.id]; ok && !used[int(k)-old.lo] {
				j = k
			}
		}
		if j < 0 {
			if incremental {
				s.ensureNodeBounds(&cr, ops)
				s.setCurrentRecord(int32(i), cr)
			}
			if !cr.self {
				if bounds := cr.damageBounds(inferred); !bounds.Empty() {
					dam = append(dam, bounds)
				}
			}
			continue
		}
		pr := s.previousRecord(int32(j))
		// Equal paint still changes pixels when overlapping nodes trade
		// places, or when a node crosses a parent's over-paint or group.
		if strict && (j <= last || fpParent(s.currentRecord, &cr) != fpParent(s.previousRecord, &pr)) {
			return dam, false
		}
		if !byIndex {
			used[int(j)-old.lo] = true
		}
		last = j
		if incremental {
			if len(c.shifts) == 0 && cr.reusedFrom == j && cr.inh == pr.inh {
				continue
			}
			if len(c.shifts) == 0 && s.sameSolidRecord(&pr, &cr, ops) {
				if pr.hashed {
					cr.sum, cr.vis, cr.hashed = pr.sum, pr.vis, true
					s.setCurrentRecord(int32(i), cr)
				}
				continue
			}
			s.ensureNodeBounds(&cr, ops)
			s.setCurrentRecord(int32(i), cr)
			s.ensurePreviousBounds(int32(j), &pr)
		}
		if cr.self {
			continue // declares its own damage
		}
		if k := cr.sh; k >= 0 {
			sh := &c.shifts[k]
			if pr.sum == cr.sum && pr.rect.Offset(sh.d.X, sh.d.Y) == cr.rect &&
				(pr.clip == cr.clip || pr.clip.Offset(sh.d.X, sh.d.Y) == cr.clip) {
				// Moved with the content: the copy redraws it, except
				// where it lies outside the copied region.
				dam = appendOutside(dam, pr.damageBounds(inferred), sh.r)
				dam = appendOutside(dam, cr.damageBounds(inferred), sh.r)
				continue
			}
		}
		if pr.sum == cr.sum && pr.rect == cr.rect && pr.clip == cr.clip {
			continue
		}
		old := pr.damageBounds(inferred)
		if inferred {
			if !old.Empty() {
				dam = append(dam, old)
			}
			if cr.vis != old && !cr.vis.Empty() {
				dam = append(dam, cr.vis)
			}
			continue
		}
		dam = append(dam, old)
		dam, _ = c.appendShiftGhosts(dam, old, geom.Rect{})
		dam = append(dam, cr.damageBounds(inferred))
	}
	if byIndex {
		if old.hi-old.lo == next.hi-next.lo {
			return dam, true
		}
		used = s.resetUsed(old.hi-old.lo, next.hi-next.lo)
	}
	for j := old.lo; j < old.hi; j++ {
		if !used[j-old.lo] {
			pr := s.previousRecord(int32(j)) // vanished
			if incremental {
				s.ensurePreviousBounds(int32(j), &pr)
			}
			old := pr.damageBounds(inferred)
			dam = append(dam, old)
			dam, _ = c.appendShiftGhosts(dam, old, geom.Rect{})
		}
	}
	return dam, true
}

// sameSolidRecord compares simple immutable commands directly for stationary
// records. Other commands, including resource-dependent images and paths,
// continue through the conservative bounds and fingerprint path.
func (s *fpState) sameSolidRecord(pr, cr *fpNode, ops paintCommands) bool {
	if len(ops.kept) != 0 || pr.self || cr.self || pr.culled != cr.culled ||
		pr.flags != 0 || cr.flags != 0 || pr.rect != cr.rect || pr.clip != cr.clip ||
		pr.org != cr.org || pr.inh != cr.inh || pr.xfOn != cr.xfOn || pr.xf != cr.xf ||
		pr.clips != cr.clips || pr.opacity != cr.opacity || pr.clipRadii != cr.clipRadii {
		return false
	}
	return sameSolidOps(s.prevOps[pr.a0:pr.a1], ops.recorded[cr.a0:cr.a1]) &&
		sameSolidOps(s.prevOps[pr.b0:pr.b1], ops.recorded[cr.b0:cr.b1])
}

func sameSolidOps(a, b []paint.Op) bool {
	if len(a) != len(b) {
		return false
	}
	for i, op := range a {
		switch x := op.(type) {
		case paint.FillRect:
			y, ok := b[i].(paint.FillRect)
			if !ok || x != y {
				return false
			}
		case paint.PushClip:
			y, ok := b[i].(paint.PushClip)
			if !ok || x != y {
				return false
			}
		case paint.PushOpacity:
			y, ok := b[i].(paint.PushOpacity)
			if !ok || x != y {
				return false
			}
		case paint.Pop:
			if _, ok := b[i].(paint.Pop); !ok {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (s *fpState) resetUsed(n, prefix int) []bool {
	if cap(s.used) < n {
		s.used = make([]bool, n)
	}
	used := s.used[:n]
	for i := range used[:prefix] {
		used[i] = true
	}
	clear(used[prefix:])
	return used
}

func (n *fpNode) damageBounds(inferred bool) geom.Rect {
	if n.culled {
		return geom.Rect{}
	}
	if inferred {
		return n.vis
	}
	return n.vis.Union(n.rect.Intersect(n.clip))
}

func fpParent(at func(int32) fpNode, n *fpNode) ID {
	if n.parent < 0 {
		return 0
	}
	return at(n.parent).id
}

// Inline 64-bit FNV-style hashing over words: every step is a bijection of
// h, so two sequences that differ in one word never hash alike.
const (
	fpSeed  = 14695981039346656037
	fpPrime = 1099511628211
)

func fpMix(h, x uint64) uint64 { return (h ^ x) * fpPrime }

func fpPair(a, b float32) uint64 {
	return uint64(math.Float32bits(a))<<32 | uint64(math.Float32bits(b))
}

func fpColor(h uint64, c color.NRGBA) uint64 {
	return fpMix(h, uint64(c.R)<<24|uint64(c.G)<<16|uint64(c.B)<<8|uint64(c.A))
}

func fpRadii(h uint64, r geom.Radii) uint64 {
	if r == (geom.Radii{}) {
		return fpMix(h, 0)
	}
	return fpMix(fpMix(h, fpPair(r.TL, r.TR)), fpPair(r.BR, r.BL))
}

// fpPath hashes p's segments relative to o and returns their bounds (the
// control points bound the curves).
func fpPath(h uint64, p *paint.Path, o geom.Point) (uint64, geom.Rect) {
	if p == nil {
		return fpMix(h, 0), geom.Rect{}
	}
	x0, y0 := float32(math.Inf(1)), float32(math.Inf(1))
	x1, y1 := float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, sg := range p.Segs {
		h = fpMix(h, uint64(sg.Op))
		n := 3
		switch sg.Op {
		case paint.SegMove, paint.SegLine:
			n = 1
		case paint.SegQuad:
			n = 2
		case paint.SegClose:
			n = 0
		}
		for _, pt := range sg.P[:n] {
			h = fpMix(h, fpPair(pt.X-o.X, pt.Y-o.Y))
			x0, y0, x1, y1 = min(x0, pt.X), min(y0, pt.Y), max(x1, pt.X), max(y1, pt.Y)
		}
	}
	if x1 < x0 {
		return h, geom.Rect{}
	}
	// Zero-width bounds (a straight line) still cover a pixel.
	return h, geom.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}.Expand(1)
}

// fpIdentity identifies a retained object (a font, an image) by the data
// word of its interface value: the pointer for pointer types. A value
// type is boxed anew whenever it is stored in an interface, so it rarely
// matches, which only costs a redraw.
func fpIdentity(v any) uint64 {
	if v == nil {
		return 0
	}
	return uint64((*[2]uintptr)(unsafe.Pointer(&v))[1])
}
