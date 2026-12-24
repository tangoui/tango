// Package flexbox is the flexbox-style layout solver of the Tango
// self-drawn UI: Row/Column with Grow/Shrink/Basis, Gap, Padding, Margin,
// Align, Justify and Wrap, plus Stack (children overlap) and absolute
// positioning for overlays. Sizes are measured on both axes: leaves expose
// a Measure callback that receives the available width and height (text
// wraps to the width it is given).
//
// Deliberate difference from Viva's solver: an item with Grow > 0 and no
// explicit Basis is distributed from a basis of 0 (CSS `flex: 1`) on both
// axes, so equal Grow factors give equal sizes even in a Column.
//
// The solver is internal: the public API is the opaque layout.Option and
// its constructors in package ui/layout.
package flexbox

import (
	"math"
	"sync/atomic"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/flexbox/flexstyle"
	"github.com/tangoui/tango/ui/layout"
)

// Style is the layout input of a node (see flexstyle.Style).
type Style = flexstyle.Style[layout.Direction, layout.Align, layout.Justify]

// Pos holds absolute offsets; layout.Unset (NaN) means unset.
type Pos = flexstyle.Pos

// Apply runs opts on s.
func Apply(s *Style, opts ...layout.Option) {
	for _, o := range opts {
		flexstyle.Apply(s, flexstyle.Option(o))
	}
}

func sameFloat(a, b float32) bool { return math.Float32bits(a) == math.Float32bits(b) }

func sameSize(a, b geom.Size) bool { return sameFloat(a.W, b.W) && sameFloat(a.H, b.H) }

func set(v float32) bool { return !math.IsNaN(float64(v)) }

// Node is a layout tree node. Callers fill Style/Children/Measure, call
// Solve, then read Rect (relative to the parent's border box) and Content.
type Node struct {
	Style
	Children []*Node
	// Measure returns the content size of a leaf given the available inner
	// width and height (either may be +Inf).
	Measure func(maxW, maxH float32) geom.Size
	Ref     any
	Rect    geom.Rect // output: border box relative to parent
	Content geom.Size // output: size of laid-out content incl. padding

	parent                 *Node
	dirtyChild, dirtyNext  *Node
	dirtySelf, dirtyDesc   bool
	arranged, memoOverflow bool
	arrangedSinceCheck     bool
	DirectMeasure          bool // use the measurement receiver in Ref
	deferred               bool
	lastSize               geom.Size

	gen uint32
	// Most nodes need at most two constraint combinations. Keep the full
	// six-entry cache, but only pay for its tail on complex layouts.
	memo      [2]memoEntry
	memoMore  *[4]memoEntry
	nmemo     int32
	parentGen uint32
}

type layoutMeasurer interface {
	MeasureLayout(maxW, maxH float32) geom.Size
}

func (n *Node) Measured() bool { return n.DirectMeasure || n.Measure != nil }

func (n *Node) MeasureContent(maxW, maxH float32) geom.Size {
	if n.DirectMeasure {
		return n.Ref.(layoutMeasurer).MeasureLayout(maxW, maxH)
	}
	return n.Measure(maxW, maxH)
}

type memoEntry struct {
	cw, ch float32
	fw, fh bool
	out    geom.Size
}

// solves numbers the solves of every tree. Windows on their own UI threads
// solve their trees at the same time, so the counter is atomic and each
// solve captures its number once (a pass) and carries it down instead of
// reading a shared global per node.
var solves atomic.Uint32

// Full solves use a fresh generation to invalidate old measurements lazily.
// The incremental pass reuses measurements settled before arrangement.
type pass uint32

const incrementalPass pass = 0

func newPass() pass {
	g := pass(solves.Add(1))
	if g == incrementalPass {
		g = pass(solves.Add(1))
	}
	return g
}

// Solve lays out root to exactly w×h.
func Solve(root *Node, w, h float32) {
	g := newPass()
	root.parent = nil
	root.Rect = geom.Rect{W: w, H: h}
	g.arrange(root, w, h)
}

// SolveAt lays out root in a box of up to w×h, sizing it to content on
// axes not forced (used for overlays). Returns the chosen size.
func SolveAt(root *Node, w, h float32, fw, fh bool) geom.Size {
	g := newPass()
	root.parent = nil
	sz := g.measure(root, w, h, fw, fh)
	root.Rect.W, root.Rect.H = sz.W, sz.H
	g.arrange(root, sz.W, sz.H)
	return sz
}

func clamp(v, lo, hi float32) float32 {
	if hi > 0 && v > hi {
		v = hi
	}
	if v < lo {
		v = lo
	}
	return v
}

// measure returns the border-box size of n. cw/ch are the available sizes;
// fw/fh force the size on that axis to exactly cw/ch.
func (g pass) measure(n *Node, cw, ch float32, fw, fh bool) geom.Size {
	// Definite dimensions are independent of child measurements.
	// Only retain constraints whose result can change on a dirty subtree.
	if fw && fh {
		return geom.Size{W: cw, H: ch}
	}
	if (fw || n.Width > 0) && (fh || n.Height > 0) {
		if !fw {
			cw = clamp(n.Width, n.MinW, n.MaxW)
		}
		if !fh {
			ch = clamp(n.Height, n.MinH, n.MaxH)
		}
		return geom.Size{W: cw, H: ch}
	}
	if g != incrementalPass && n.gen != uint32(g) {
		n.gen = uint32(g)
		n.nmemo = 0
		n.memoOverflow = false
	}
	for i := 0; i < int(n.nmemo); i++ {
		m := n.memoAt(i)
		if sameFloat(m.cw, cw) && sameFloat(m.ch, ch) && m.fw == fw && m.fh == fh {
			return m.out
		}
	}
	out := g.measureUncached(n, cw, ch, fw, fh)
	m := memoEntry{cw, ch, fw, fh, out}
	if n.nmemo < 6 {
		if int(n.nmemo) == len(n.memo) && n.memoMore == nil {
			n.memoMore = new([4]memoEntry)
		}
		*n.memoAt(int(n.nmemo)) = m
		n.nmemo++
	} else {
		n.memoOverflow = true
		for i := 0; i < 5; i++ {
			*n.memoAt(i) = *n.memoAt(i + 1)
		}
		*n.memoAt(5) = m
	}
	return out
}

func (n *Node) memoAt(i int) *memoEntry {
	if i < len(n.memo) {
		return &n.memo[i]
	}
	return &n.memoMore[i-len(n.memo)]
}

func (g pass) measureUncached(n *Node, cw, ch float32, fw, fh bool) geom.Size {
	s := &n.Style
	w, h := float32(0), float32(0)
	knownW, knownH := false, false
	if fw {
		w, knownW = cw, true
	} else if s.Width > 0 {
		w, knownW = s.Width, true
	}
	if fh {
		h, knownH = ch, true
	} else if s.Height > 0 {
		h, knownH = s.Height, true
	}
	if knownW && !fw {
		w = clamp(w, s.MinW, s.MaxW)
	}
	if knownH && !fh {
		h = clamp(h, s.MinH, s.MaxH)
	}
	if knownW && knownH {
		return geom.Size{W: w, H: h}
	}
	availW := cw
	if knownW {
		availW = w
	} else if s.MaxW > 0 && s.MaxW < availW {
		availW = s.MaxW
	}
	availH := ch
	if knownH {
		availH = h
	} else if s.MaxH > 0 && s.MaxH < availH {
		availH = s.MaxH
	}
	innerW := max(0, availW-s.Padding.Horizontal())
	innerH := max(0, availH-s.Padding.Vertical())
	var content geom.Size
	if n.Measured() && len(n.Children) == 0 {
		content = n.MeasureContent(innerW, innerH)
	} else {
		if s.ScrollX {
			innerW = geom.Inf
		}
		if s.ScrollY {
			innerH = geom.Inf
		}
		content = g.flex(n, innerW, innerH, knownW && !s.ScrollX, knownH && !s.ScrollY, false)
	}
	if !knownW {
		w = clamp(content.W+s.Padding.Horizontal(), s.MinW, s.MaxW)
	}
	if !knownH {
		h = clamp(content.H+s.Padding.Vertical(), s.MinH, s.MaxH)
	}
	return geom.Size{W: w, H: h}
}

// arrange positions n's children for a final size w×h.
func (g pass) arrange(n *Node, w, h float32) {
	if n.deferred {
		n.deferred = false
		if g == incrementalPass {
			g = newPass()
		}
	}
	if g == incrementalPass {
		if n.arranged && !n.dirtySelf && sameSize(n.lastSize, geom.Size{W: w, H: h}) {
			deferrer := n.childDeferrer()
			for child := n.dirtyChild; child != nil; {
				next := child.dirtyNext
				g.arrangeChild(child, deferrer)
				child = next
			}
			n.dirtyDesc = false
			n.dirtyChild, n.dirtyNext = nil, nil
			return
		}
	} else if n.gen != uint32(g) {
		n.gen = uint32(g)
		n.nmemo = 0
		n.memoOverflow = false
	}
	n.arranged = true
	n.arrangedSinceCheck = true
	n.lastSize = geom.Size{W: w, H: h}
	n.dirtySelf, n.dirtyDesc = false, false
	n.dirtyChild, n.dirtyNext = nil, nil
	s := &n.Style
	innerW := max(0, w-s.Padding.Horizontal())
	innerH := max(0, h-s.Padding.Vertical())
	defW, defH := true, true
	if s.ScrollX {
		innerW, defW = geom.Inf, false
	}
	if s.ScrollY {
		innerH, defH = geom.Inf, false
	}
	var c geom.Size
	if len(n.Children) > 0 {
		c = g.flex(n, innerW, innerH, defW, defH, true)
	} else if n.Measured() && (s.ScrollX || s.ScrollY) {
		c = n.MeasureContent(innerW, innerH)
	}
	n.Content = geom.Size{W: c.W + s.Padding.Horizontal(), H: c.H + s.Padding.Vertical()}
	if !s.ScrollX {
		n.Content.W = max(n.Content.W, w)
	}
	if !s.ScrollY {
		n.Content.H = max(n.Content.H, h)
	}
	// Absolute children relative to the padding box.
	for _, ch := range n.Children {
		ch.parent = n
		ch.parentGen = n.gen
		if !ch.Absolute {
			continue
		}
		g.placeAbsolute(ch, w, h)
	}
	if s.RTL {
		mirror(n, w)
	}
}

// ChildDeferrer may postpone arranging a child with a resolved border box.
type ChildDeferrer interface {
	DeferLayoutChild(*Node) bool
}

const MinDeferredChildren = 32

func (n *Node) childDeferrer() ChildDeferrer {
	if n.Dir != layout.Column || len(n.Children) < MinDeferredChildren {
		return nil
	}
	deferrer, _ := n.Ref.(ChildDeferrer)
	return deferrer
}

func (g pass) arrangeChild(child *Node, deferrer ChildDeferrer) {
	if deferrer != nil && deferrer.DeferLayoutChild(child) {
		if !child.arranged || child.dirtySelf || child.dirtyDesc || !sameSize(child.lastSize, child.Rect.Size()) || g != incrementalPass {
			child.deferred = true
			child.arranged = false
			child.dirtySelf, child.dirtyDesc = false, false
			child.dirtyChild, child.dirtyNext = nil, nil
		}
		return
	}
	g.arrange(child, child.Rect.W, child.Rect.H)
}

// Deferred reports whether a node's border box is known but its subtree
// has not been arranged for the currently recorded inputs.
func (n *Node) Deferred() bool { return n.deferred }

// RealizeDeferred arranges the subtree without changing its border box.
func (n *Node) RealizeDeferred() {
	if n.deferred {
		newPass().arrange(n, n.Rect.W, n.Rect.H)
	}
}

// mirror flips the children's x inside an RTL box after the logical solve.
// Each child has already arranged its own subtree in its own coordinates,
// so only its Rect.X moves. Scrolling boxes flip inside the content width
// so the logical start ends up at the right edge of the scroll range.
func mirror(n *Node, w float32) {
	span := w
	if n.ScrollX {
		span = max(w, n.Content.W)
	}
	for _, ch := range n.Children {
		if !ch.NoMirror {
			ch.Rect.X = span - ch.Rect.X - ch.Rect.W
		}
	}
}

func (g pass) placeAbsolute(ch *Node, w, h float32) {
	p := ch.Pos
	cw, fw := w, false
	if set(p.Left) && set(p.Right) {
		cw, fw = max(0, w-p.Left-p.Right), true
	}
	chh, fh := h, false
	if set(p.Top) && set(p.Bottom) {
		chh, fh = max(0, h-p.Top-p.Bottom), true
	}
	sz := g.measure(ch, cw, chh, fw, fh)
	x := float32(0)
	switch {
	case set(p.Left):
		x = p.Left
	case set(p.Right):
		x = w - p.Right - sz.W
	}
	y := float32(0)
	switch {
	case set(p.Top):
		y = p.Top
	case set(p.Bottom):
		y = h - p.Bottom - sz.H
	}
	ch.Rect = geom.Rect{X: x, Y: y, W: sz.W, H: sz.H}
	g.arrange(ch, sz.W, sz.H)
}

type item struct {
	n            *Node
	basis, main  float32
	cross        float32
	frozen       bool
	mMain, mCrs  float32 // margins along each axis (sum)
	mMainStart   float32
	mCrossStart  float32
	align        layout.Align
	fixedCross   bool
	fixedCrossSz float32
}

// wrapLines is kept separate so appending wrapped lines cannot make the
// non-wrapping path's stack-backed indices escape through the lines slice.
func wrapLines(items []item, mainAvail, gap float32) [][]int {
	var lines [][]int
	var cur []int
	used := float32(0)
	for i, it := range items {
		sz := it.basis + it.mMain
		if len(cur) > 0 && used+gap+sz > mainAvail+0.01 {
			lines = append(lines, cur)
			cur, used = nil, 0
		}
		if len(cur) > 0 {
			used += gap
		}
		used += sz
		cur = append(cur, i)
	}
	if len(cur) > 0 {
		lines = append(lines, cur)
	}
	return lines
}

// flex lays out in-flow children inside an inner box and returns the content
// size. When commit is set, child Rects are written and children arranged.
// flexTestHook is installed only by serial tests to count solver visits.
var flexTestHook func(*Node, bool)

// StartFlexCallCount counts flex calls until the returned function is called.
// Use it in serial tests with no other layout workloads running.
func StartFlexCallCount() func() int {
	previous := flexTestHook
	calls := 0
	flexTestHook = func(*Node, bool) { calls++ }
	return func() int {
		flexTestHook = previous
		return calls
	}
}

func (g pass) flex(n *Node, innerW, innerH float32, defW, defH, commit bool) geom.Size {
	if flexTestHook != nil {
		flexTestHook(n, commit)
	}
	s := &n.Style
	if s.Dir == layout.Stack {
		return g.stack(n, innerW, innerH, defW, defH, commit)
	}
	row := s.Dir == layout.Row
	mainAvail, crossAvail := innerH, innerW
	defMain, defCross := defH, defW
	if row {
		mainAvail, crossAvail = innerW, innerH
		defMain, defCross = defW, defH
	}
	if geom.IsInf(mainAvail) {
		defMain = false
	}
	if geom.IsInf(crossAvail) {
		defCross = false
	}
	// Small containers are common; their scratch must not escape to the
	// heap. Larger and wrapped containers retain the general layout path.
	var smallItems [8]item
	items := smallItems[:0]
	if len(n.Children) > len(smallItems) {
		items = make([]item, 0, len(n.Children))
	}
	for _, c := range n.Children {
		if c.Absolute {
			continue
		}
		it := item{n: c}
		cs := &c.Style
		if row {
			it.mMain, it.mCrs = cs.Margin.Horizontal(), cs.Margin.Vertical()
			it.mMainStart, it.mCrossStart = cs.Margin.Left, cs.Margin.Top
		} else {
			it.mMain, it.mCrs = cs.Margin.Vertical(), cs.Margin.Horizontal()
			it.mMainStart, it.mCrossStart = cs.Margin.Top, cs.Margin.Left
		}
		it.align = cs.AlignSelf
		if it.align == layout.AlignAuto {
			it.align = s.Align
		}
		if it.align == layout.AlignAuto {
			it.align = layout.AlignStretch
		}
		if it.align == layout.AlignStretch && cs.NoStretch {
			it.align = layout.AlignStart
		}
		fixedMain := cs.Height
		fixedCross := cs.Width
		if row {
			fixedMain, fixedCross = cs.Width, cs.Height
		}
		it.fixedCross = fixedCross > 0
		it.fixedCrossSz = fixedCross
		crossForSizing := max(0, crossAvail-it.mCrs)
		stretchCross := it.align == layout.AlignStretch && !it.fixedCross && defCross
		switch {
		case cs.HasBasis:
			it.basis = cs.Basis
		case cs.Grow > 0 && defMain:
			it.basis = 0
		case fixedMain > 0:
			it.basis = fixedMain
		default:
			sz := g.measureAxis(c, row, geom.Inf, crossForSizing, false, stretchCross)
			if row {
				it.basis = sz.W
			} else {
				it.basis = sz.H
			}
			// In a definite box, don't let auto basis overflow the main axis
			// beyond what's there: CSS would still overflow; we keep it.
		}
		items = append(items, it)
	}
	gap := s.Gap
	// Break into lines.
	var smallIndices [8]int
	var singleLine [1][]int
	var lines [][]int
	if s.Wrap && !geom.IsInf(mainAvail) {
		lines = wrapLines(items, mainAvail, gap)
	} else {
		idx := smallIndices[:0]
		if len(items) <= len(smallIndices) {
			idx = smallIndices[:len(items)]
		} else {
			idx = make([]int, len(items))
		}
		for i := range idx {
			idx[i] = i
		}
		singleLine[0] = idx
		lines = singleLine[:]
	}
	// Resolve main sizes per line.
	var contentMain float32
	var singleCross [1]float32
	lineCross := singleCross[:0]
	if len(lines) <= len(singleCross) {
		lineCross = singleCross[:len(lines)]
	} else {
		lineCross = make([]float32, len(lines))
	}
	for li, ln := range lines {
		sum := float32(0)
		for k, i := range ln {
			if k > 0 {
				sum += gap
			}
			sum += items[i].basis + items[i].mMain
			items[i].main = items[i].basis
		}
		if defMain {
			free := mainAvail - sum
			resolveFlexible(items, ln, free, row)
		}
		for _, i := range ln {
			it := &items[i]
			cs := &it.n.Style
			if row {
				it.main = clamp(it.main, cs.MinW, cs.MaxW)
			} else {
				it.main = clamp(it.main, cs.MinH, cs.MaxH)
			}
		}
		total := float32(0)
		for k, i := range ln {
			if k > 0 {
				total += gap
			}
			total += items[i].main + items[i].mMain
		}
		contentMain = max(contentMain, total)
		// Cross sizes.
		var lc float32
		for _, i := range ln {
			it := &items[i]
			crossFor := max(0, crossAvail-it.mCrs)
			stretch := it.align == layout.AlignStretch && !it.fixedCross && defCross && len(lines) == 1
			sz := g.measureAxis(it.n, row, it.main, crossFor, true, stretch)
			if row {
				it.cross = sz.H
			} else {
				it.cross = sz.W
			}
			lc = max(lc, it.cross+it.mCrs)
		}
		if len(lines) == 1 && defCross {
			lc = max(lc, crossAvail)
		}
		lineCross[li] = lc
	}
	contentCross := float32(0)
	for li, lc := range lineCross {
		if li > 0 {
			contentCross += s.LineGap
		}
		contentCross += lc
	}
	if !commit {
		if row {
			return geom.Size{W: contentMain, H: contentCross}
		}
		return geom.Size{W: contentCross, H: contentMain}
	}
	// Positions.
	padL, padT := s.Padding.Left, s.Padding.Top
	deferrer := n.childDeferrer()
	crossPos := float32(0)
	for li, ln := range lines {
		lc := lineCross[li]
		total := float32(0)
		for k, i := range ln {
			if k > 0 {
				total += gap
			}
			total += items[i].main + items[i].mMain
		}
		free := float32(0)
		if !geom.IsInf(mainAvail) {
			free = mainAvail - total
		}
		pos, between := justify(s.Justify, free, len(ln))
		for k, i := range ln {
			it := &items[i]
			if k > 0 {
				pos += gap + between
			}
			cross := it.cross
			if it.align == layout.AlignStretch && !it.fixedCross {
				cross = max(0, lc-it.mCrs)
				if cs := &it.n.Style; row {
					cross = clamp(cross, cs.MinH, cs.MaxH)
				} else {
					cross = clamp(cross, cs.MinW, cs.MaxW)
				}
			}
			off := float32(0)
			switch it.align {
			case layout.AlignCenter:
				off = (lc - it.mCrs - cross) / 2
			case layout.AlignEnd:
				off = lc - it.mCrs - cross
			}
			mp := pos + it.mMainStart
			cp := crossPos + off + it.mCrossStart
			if row {
				it.n.Rect = geom.Rect{X: padL + mp, Y: padT + cp, W: it.main, H: cross}
			} else {
				it.n.Rect = geom.Rect{X: padL + cp, Y: padT + mp, W: cross, H: it.main}
			}
			g.arrangeChild(it.n, deferrer)
			pos += it.main + it.mMain
		}
		crossPos += lc + s.LineGap
	}
	if row {
		return geom.Size{W: contentMain, H: contentCross}
	}
	return geom.Size{W: contentCross, H: contentMain}
}

// measureAxis measures a child with main size either forced or unbounded.
func (g pass) measureAxis(c *Node, row bool, main, cross float32, forceMain, forceCross bool) geom.Size {
	if row {
		return g.measure(c, main, cross, forceMain, forceCross)
	}
	return g.measure(c, cross, main, forceCross, forceMain)
}

func resolveFlexible(items []item, ln []int, free float32, row bool) {
	if free > 0 {
		var g float32
		for _, i := range ln {
			g += items[i].n.Grow
		}
		if g == 0 {
			return
		}
		// Iterate to honour max constraints.
		for iter := 0; iter < 4 && free > 0.01; iter++ {
			g = 0
			for _, i := range ln {
				if !items[i].frozen {
					g += items[i].n.Grow
				}
			}
			if g == 0 {
				break
			}
			spent := float32(0)
			for _, i := range ln {
				it := &items[i]
				if it.frozen || it.n.Grow == 0 {
					continue
				}
				add := free * it.n.Grow / g
				mx := it.n.MaxH
				if row {
					mx = it.n.MaxW
				}
				if mx > 0 && it.main+add > mx {
					add = mx - it.main
					it.frozen = true
				}
				it.main += add
				spent += add
			}
			free -= spent
		}
		return
	}
	if free < 0 {
		var w float32
		for _, i := range ln {
			w += items[i].n.Shrink * items[i].basis
		}
		if w == 0 {
			return
		}
		for _, i := range ln {
			it := &items[i]
			it.main = max(0, it.main+free*it.n.Shrink*it.basis/w)
		}
	}
}

func justify(j layout.Justify, free float32, n int) (start, between float32) {
	if free < 0 {
		free = 0
	}
	switch j {
	case layout.JustifyCenter:
		return free / 2, 0
	case layout.JustifyEnd:
		return free, 0
	case layout.JustifySpaceBetween:
		if n > 1 {
			return 0, free / float32(n-1)
		}
	case layout.JustifySpaceAround:
		if n > 0 {
			b := free / float32(n)
			return b / 2, b
		}
	case layout.JustifySpaceEvenly:
		b := free / float32(n+1)
		return b, b
	}
	return 0, 0
}

func (g pass) stack(n *Node, innerW, innerH float32, defW, defH, commit bool) geom.Size {
	s := &n.Style
	var cw, chh float32
	for _, c := range n.Children {
		if c.Absolute {
			continue
		}
		al := c.AlignSelf
		if al == layout.AlignAuto {
			al = s.Align
		}
		stretch := (al == layout.AlignAuto || al == layout.AlignStretch) && !c.NoStretch
		fw := stretch && c.Width == 0 && defW
		fh := stretch && c.Height == 0 && defH
		sz := g.measure(c, max(0, innerW-c.Margin.Horizontal()), max(0, innerH-c.Margin.Vertical()), fw, fh)
		cw = max(cw, sz.W+c.Margin.Horizontal())
		chh = max(chh, sz.H+c.Margin.Vertical())
		if commit {
			bw, bh := innerW, innerH
			if !defW {
				bw = sz.W + c.Margin.Horizontal()
			}
			if !defH {
				bh = sz.H + c.Margin.Vertical()
			}
			x, y := c.Margin.Left, c.Margin.Top
			switch al {
			case layout.AlignCenter:
				x += (bw - c.Margin.Horizontal() - sz.W) / 2
				y += (bh - c.Margin.Vertical() - sz.H) / 2
			case layout.AlignEnd:
				x += bw - c.Margin.Horizontal() - sz.W
				y += bh - c.Margin.Vertical() - sz.H
			}
			c.Rect = geom.Rect{X: s.Padding.Left + x, Y: s.Padding.Top + y, W: sz.W, H: sz.H}
			g.arrange(c, sz.W, sz.H)
		}
	}
	return geom.Size{W: cw, H: chh}
}
