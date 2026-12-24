package ui

import (
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

const (
	maxFullPaintNodes = 10
	maxFullPaintReuse = 20
	paintReuseWindow  = 8
)

type paintReuseSample struct {
	reused, visited int
}

// Repaint the whole tree with normal fingerprint recording so the next
// retained frame can use its commands, geometry and interaction output.
func (r *Runner) preferFullPaint() bool {
	// Scroll frames can reuse translated painters without reusing whole subtrees.
	if r.lastRecordedPaintNodes > maxFullPaintNodes || r.paintReuseFrames < paintReuseWindow ||
		!r.dmg.started || r.layoutFull || len(r.c.prevScroll) != 0 || r.list.IconNote != nil ||
		r.consecutiveFullPaint == paintReuseWindow {
		return false
	}
	var reused, visited int
	for _, sample := range r.paintReuseHistory {
		reused += sample.reused
		visited += sample.visited
	}
	return reused*100 <= maxFullPaintReuse*(reused+visited)
}

func (r *Runner) notePaintReuse() {
	c := r.c
	if r.lastRecordedPaintNodes > maxFullPaintNodes {
		r.paintReuseFrames, r.consecutiveFullPaint = 0, 0
		return
	}
	if c.repaintAll {
		r.consecutiveFullPaint++
		return
	}
	r.consecutiveFullPaint = 0
	if r.layoutFull || c.fullPaint || c.seedPaint || r.list.IconNote != nil {
		return
	}
	s := &c.paintSubtrees
	r.paintReuseHistory[r.paintReuseFrames%paintReuseWindow] = paintReuseSample{s.reused, s.visited}
	r.paintReuseFrames++
}

// Full frames can publish a new contiguous list directly. Existing explicit
// damage users keep their retained baseline for subsequent partial frames.
func (r *Runner) chooseFullPaint() bool {
	c := r.c
	if !r.dmg.started || c.declared || r.dmg.declared {
		return false
	}
	if r.layoutFull && (r.dmg.theme != c.Theme || r.dmg.scale != r.renderScale || r.dmg.size != c.size || r.dmg.reduce != c.reduceMotion) {
		return true
	}
	// A dense rebuild may still have a small damage region. Only skip its
	// records when the previous display list already requires a full redraw.
	if !r.dmg.unsafe || r.lastRecordedPaintNodes < 32 || len(c.layoutTouchInputs)*3 < r.lastRecordedPaintNodes*2 {
		return false
	}
	// A touched container or a widget with a paint key may leave its
	// previous paint valid. Count rebuilt custom painters conservatively.
	dirty := 0
	for _, touch := range c.layoutTouchInputs {
		n := touch.node
		if touch.rebuilt && n.paintKey == nil && n.boxWidget == nil &&
			(n.paint != nil || n.labelPainter() != nil || n.paintClipped != nil || n.over != nil) {
			dirty++
		}
	}
	return dirty*3 >= r.lastRecordedPaintNodes*2
}

func (c *Context) paintLayer(list *paint.List, root *node, clip geom.Rect, layer int) {
	if c.fullPaint {
		// The full frame needs one subscription until the next regular
		// traversal reestablishes subscriptions for individual painters.
		c.fullPaintObserver.TrackMore(func() { c.paintFullNode(list, root, 0, 0, clip, layer, c.parentPaintOwner(root)) })
		return
	}
	c.paintNode(list, root, 0, 0, clip, layer)
}

// paintFullNode emits the frame and its interaction output in paint order.
// A later local frame seeds retained ranges from a regular traversal.
func (c *Context) paintFullNode(l *paint.List, n *node, ox, oy float32, clip geom.Rect, layer int, owner *rscope) {
	c.paintSubtrees.visited++
	if c.owner != nil {
		if n.rs != nil {
			owner = n.rs
		}
		if owner != nil {
			c.owner[n.id] = owner
			if n.scroll != nil {
				c.owner[n.id^scrollTag] = owner
			}
		}
	}
	if e := n.env; e != nil && e != c.env {
		prev, prevTh := c.enterEnv(e)
		defer c.leaveEnv(prev, prevTh)
		if c.Theme != prevTh {
			prevStyle := l.IconStyle
			l.IconStyle = c.Theme.Icons
			defer func() { l.IconStyle = prevStyle }()
		}
	}
	box := n.ln.Rect
	r := geom.Rect{X: box.X + ox, Y: box.Y + oy, W: box.W, H: box.H}
	if offset := n.paintOffset(); offset != nil {
		r.Y += offset()
	}
	n.abs = r
	if n.xf != nil && c.paintTransformed(l, n, r, ox, oy, clip, layer) {
		return
	}
	screen := c.screenRect(r)
	c.setPaintRect(n.id, screen)
	vis := r.Intersect(clip)
	if n.ln.Deferred() && (!vis.Empty() || !c.deferredLayoutAllowed()) {
		n.ln.RealizeDeferred()
	}
	if vis.Empty() && !n.ln.Absolute {
		c.recordRects(n, r)
		if c.keepFocusIn > 0 {
			c.keepFocusables(n, layer)
		}
		return
	}
	if n.keepFocus {
		c.keepFocusIn++
		defer func() { c.keepFocusIn-- }()
	}
	n.layoutDeferredRoot = false
	n.drawn, n.scr = c.frameSeq, screen
	region := c.openRegion(n, vis, layer)
	if n.opacity > 0 {
		l.Opacity(n.opacity)
	}
	n.paintSelf(l, r)
	if n.paintClipped != nil {
		n.paintClipped(l, r, vis)
	}
	if n.hit {
		c.nextHits = append(c.nextHits, hit{id: n.id, label: n.label, rect: c.screenRect(vis), layer: layer, cursor: n.cursor, blocks: n.blocks})
		if n.focus {
			c.nextFocus = append(c.nextFocus, focusEntry{id: n.id, layer: layer, tab: !n.noTab})
		}
	}
	clipped := n.clip || n.scroll != nil
	if clipped {
		l.Clip(r, n.radii)
		clip = vis
	}
	var sx, sy float32
	var scrollIndex int
	if s := n.scroll; s != nil {
		s.kbPad = c.keyboardPad(screen)
		sx, sy = s.frame(r.Size(), n.ln.Content)
		sv := c.screenRect(vis)
		c.nextHits = append(c.nextHits, hit{id: n.id ^ scrollTag, rect: sv, layer: layer})
		scrollIndex = len(c.scrollTargets)
		c.scrollTargets = append(c.scrollTargets, scrollTarget{id: n.id, rect: sv, layer: layer, s: s, from: len(c.nextHits) - 1})
	}
	scrollLayer := c.openScrollLayer(l, n, clip, geom.Pt(r.X-sx, r.Y-sy))
	if scrollLayer >= 0 {
		sx, sy = c.positionScrollLayer(scrollLayer, r, sx, sy)
	}
	for _, child := range n.kids {
		c.paintFullNode(l, child, r.X-sx, r.Y-sy, clip, layer, owner)
	}
	c.closeScrollLayer(l, scrollLayer)
	if n.scroll != nil {
		c.scrollTargets[scrollIndex].to = len(c.nextHits)
	}
	c.closeRegion(region)
	if clipped {
		l.Pop()
	}
	if n.over != nil {
		n.over(l, r)
	}
	if n.opacity > 0 {
		l.Pop()
	}
}

func (c *Context) parentPaintOwner(n *node) *rscope {
	if c.owner != nil {
		for parent := n.parent; parent != nil; parent = parent.parent {
			if parent.rs != nil {
				return parent.rs
			}
		}
	}
	return nil
}
