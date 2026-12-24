//go:build tango_dev

package ui

import (
	"flag"
	"fmt"
	"image"
	"log"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/paintstate"
	"github.com/tangoui/tango/ui/paint"
)

type paintShadow struct {
	scrollInputs map[*scrollState]scrollState
	capture      bool
	active       bool
	primary      []paint.Op
	source       map[*node]fpNode
	leaf         *node
	list         []paint.Op
	records      fpState
}

func (r *Runner) beginPaintShadow() {
	r.c.paintShadow = paintShadow{}
	if r.win == nil || r.layoutFull || r.c.fullPaint || r.c.seedPaint || r.list.IconNote != nil {
		return
	}
	enabled := os.Getenv("TANGO_PAINT_SHADOW")
	r.c.paintShadow.capture = enabled != "0" && (enabled == "1" || flag.Lookup("test.v") != nil)
}

func (c *Context) recordPaintScrollInput(s *scrollState) {
	shadow := &c.paintShadow
	if !shadow.capture {
		return
	}
	if shadow.scrollInputs == nil {
		shadow.scrollInputs = make(map[*scrollState]scrollState)
	}
	shadow.scrollInputs[s] = *s
}

func (r *Runner) preparePaintShadow() {
	if r.c.paintShadow.capture {
		r.paintShadowFrame(nil)
	}
}

func (r *Runner) prepareLeafPaintShadow(leaf *node) {
	if os.Getenv("TANGO_PAINT_SHADOW") != "0" {
		r.paintShadowFrame(leaf)
	}
}

func (r *Runner) paintShadowFrame(leaf *node) {
	c := r.c
	saved := *c
	animationCount := len(r.animationNext)
	var primaryRegions []ptrRegion
	if leaf == nil {
		primaryRegions = c.resolvedPointerRegions(snapshotArtifacts(c.ptr.regions, c.ptr.next, c.paintSubtrees.regionRanges))
	}
	nodes := map[*node]node{}
	paintStates := map[*node]nodePaintState{}
	drawn := map[*node]bool{}
	scrolls := map[*scrollState]scrollState{}
	var snapshot func(*node)
	snapshot = func(n *node) {
		if _, seen := nodes[n]; seen {
			return
		}
		nodes[n] = *n
		if n.paintState != nil {
			paintStates[n] = *n.paintState
		}
		drawn[n] = c.nodeDrawn(n)
		if n.scroll != nil {
			scrolls[n.scroll] = *n.scroll
		}
		for _, child := range n.kids {
			snapshot(child)
		}
	}
	snapshot(c.root)
	for _, o := range c.overlays {
		snapshot(o.root)
	}
	for s, before := range saved.paintShadow.scrollInputs {
		*s = before
	}
	defer func() {
		clear(r.animationNext[animationCount:])
		r.animationNext = r.animationNext[:animationCount]
		candidate := c.paintShadow
		*c = saved
		c.paintShadow = paintShadow{list: candidate.list, records: candidate.records}
		for n, state := range nodes {
			*n = state
			if state.paintState != nil {
				*state.paintState = paintStates[n]
			}
		}
		for s, state := range scrolls {
			*s = state
		}
	}()

	before := saved.fp.previousSnapshot()
	previousOps := saved.fp.prevOps
	source := make(map[*node]fpNode)
	var primary []paint.Op
	if leaf == nil {
		primary = c.paintCommands(r.list.Ops).snapshot()
		for i := range saved.fp.currentLen() {
			rec := saved.fp.currentRecord(int32(i))
			source[rec.n] = rec
		}
	} else {
		// Direct painting overwrites the published list and its leaf
		// record in place. Snapshot the old commands before the write.
		primary = r.list.Ops[:saved.fp.paintEnd]
		previousOps = primary
		for _, rec := range before {
			source[rec.n] = rec
		}
	}
	c.paintShadow = paintShadow{active: true, primary: primary, source: source, leaf: leaf}
	c.inFullLayoutFrame = true
	c.fp = fpState{parent: -1}
	c.paintSubtrees = paintSubtrees{}
	c.paintStateFree = nil
	c.scrollPaint = &scrollLayerFrame{current: -1}
	c.nextHits, c.nextFocus, c.ptr.next, c.scrollTargets = nil, nil, nil, nil
	c.nextRects = make(map[ID]geom.Rect, len(saved.nextRects))
	c.deferredLayout.nodes = maps.Clone(saved.deferredLayout.nodes)
	c.nextScrollRows = nil
	if saved.owner != nil {
		c.owner = make(map[ID]*rscope, len(saved.owner))
	}
	c.paintMarked = nil
	c.anims = make(map[animKey]*anim, len(saved.anims))
	for key, animation := range saved.anims {
		clone := *animation
		c.anims[key] = &clone
	}
	list := paint.List{Background: r.list.Background, RoundShapeBounds: r.list.RoundShapeBounds, IconStyle: r.list.IconStyle}
	view := geom.Rect{W: c.size.W, H: c.size.H}
	c.paintNode(&list, c.root, 0, 0, view, 0)
	for i, o := range c.overlays {
		c.paintNode(&list, o.root, 0, 0, view, i+1)
	}

	c.paintShadow.list = list.Ops
	c.paintShadow.records = fpState{cur: c.fp.cur, prev: before, prevOps: slices.Clone(previousOps)}
	if leaf != nil {
		// Direct frames keep the published interaction data in place.
		return
	}

	checkPaintOutput("hits", slices.Equal(snapshotArtifacts(saved.hits, saved.nextHits, saved.paintSubtrees.hitRanges), c.nextHits), c.root)
	checkPaintOutput("focus order", slices.Equal(snapshotArtifacts(saved.focusList, saved.nextFocus, saved.paintSubtrees.focusRanges), c.nextFocus), c.root)
	checkPaintOutput("semantic rects", maps.Equal(saved.nextRects, c.nextRects) && sameScrollRowViews(saved.nextScrollRows, c.nextScrollRows), c.root)
	checkPaintOutput("pointer regions", slices.Equal(primaryRegions, c.ptr.next), c.root)
	checkPaintOutput("owners", maps.Equal(saved.owner, c.owner), c.root)
	checkPaintOutput("scroll targets", slices.Equal(saved.scrollTargets, c.scrollTargets), c.root)
	for n, actual := range nodes {
		checkPaintOutput("node geometry", paintRectBits(actual.abs) == paintRectBits(n.abs) &&
			paintRectBits(actual.scr) == paintRectBits(n.scr) && drawn[n] == c.nodeDrawn(n), n)
		if n.scroll != nil {
			checkPaintOutput("keyboard padding", paintFloat(scrolls[n.scroll].kbPad) == paintFloat(n.scroll.kbPad), n)
		}
	}
}

// Opaque callbacks may mutate editor state, emit redraw declarations or call
// application code. They already ran this frame. Replay their own two spans
// while independently walking the tree and repainting the supported keys.
func (c *Context) shadowPainter(n *node, list *paint.List, r, vis geom.Rect, over bool) bool {
	s := &c.paintShadow
	if !s.active {
		return false
	}
	record, found := s.source[n]
	if !found {
		return true
	}
	pure := n.paintKey != nil && !record.self && !record.paintEffects && n.kind != "input" &&
		n.kind != "" && (n.kind != "text" || n.labelWidget != nil)
	if !over && (n == s.leaf || pure && n.kind == "text") {
		if label := n.labelWidget; label != nil {
			layout, key := label.lay, label.layKey
			label.lay = nil
			defer func() { label.lay, label.layKey = layout, key }()
		}
		if n.paint != nil {
			n.paint(list, r)
		}
		if n.paintClipped != nil {
			n.paintClipped(list, r, vis)
		}
		return true
	}
	if pure {
		switch n.kind {
		case "icon", "button", "tag", "badge", "divider", "card":
			if over {
				n.over(list, r)
			} else {
				if n.paint != nil {
					n.paint(list, r)
				}
				if n.paintClipped != nil {
					n.paintClipped(list, r, vis)
				}
			}
			return true
		}
	}

	lo, hi := record.a0, record.a1
	if over {
		lo, hi = record.b0, record.b1
		if record.clips {
			lo++
		}
		if record.opacity > 0 {
			hi--
		}
	} else {
		if record.opacity > 0 {
			lo++
		}
		if record.clips {
			hi--
		}
	}
	list.Ops = append(list.Ops, s.primary[lo:hi]...)
	return true
}

func (c *Context) shadowPaintDeclared(n *node) bool {
	return c.paintShadow.active && c.paintShadow.source[n].self
}

func (r *Runner) checkPaintShadow(dirty []image.Rectangle) {
	c := r.c
	s := c.paintShadow
	c.paintShadow = paintShadow{}
	if s.records.cur == nil {
		return
	}
	actual := r.list.Ops[:c.fp.paintEnd]
	if len(actual) != len(s.list) {
		reportPaintShadow(c.root, fmt.Sprintf("command count %d differs from full paint %d", len(actual), len(s.list)))
	} else {
		for i, op := range actual {
			if !paintstate.EqualOp(op, s.list[i]) {
				n := c.root
				for _, rec := range s.records.cur {
					if i >= int(rec.a0) && i < int(rec.a1) || i >= int(rec.b0) && i < int(rec.b1) {
						n = rec.n
						break
					}
				}
				reportPaintShadow(n, fmt.Sprintf("command %d differs: incremental %T, full %T", i, op, s.list[i]))
				break
			}
		}
	}
	if dirty == nil {
		return
	}
	reference := Context{runner: r, fp: s.records, shifts: c.shifts}
	inferred := !c.declared && c.fp.frameFlags&damageHints == 0
	bounds, ordered := reference.fingerprintDamage(nil, s.list, inferred)
	if !ordered {
		reportPaintShadow(c.root, "fingerprint requires full damage")
		return
	}
	view := geom.Rect{W: min(c.size.W, r.renderSize.W), H: min(c.size.H, r.renderSize.H)}
	for _, rect := range bounds {
		if pixels := damagePixels(rect.Intersect(view), r.renderScale); !pixels.Empty() && !paintPixelsCovered(pixels, dirty) {
			reportPaintShadow(c.root, fmt.Sprintf("damage %v misses fingerprint bounds %v", dirty, rect))
			break
		}
	}
}

func paintPixelsCovered(rect image.Rectangle, dirty []image.Rectangle) bool {
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; {
			right := x
			for _, part := range dirty {
				if image.Pt(x, y).In(part) {
					right = max(right, part.Max.X)
				}
			}
			if right == x {
				return false
			}
			x = right
		}
	}
	return true
}

func checkPaintOutput(artifact string, equal bool, n *node) {
	if !equal {
		reportPaintShadow(n, artifact+" differs")
	}
}

func reportPaintShadow(n *node, difference string) {
	var path []string
	for child := n; child.parent != nil; child = child.parent {
		path = append(path, strconv.Itoa(slices.Index(child.parent.kids, child)))
	}
	slices.Reverse(path)
	name := "root"
	if len(path) > 0 {
		name += "/" + strings.Join(path, "/")
	}
	message := fmt.Sprintf("paint shadow %s kind=%q id=%x: %s", name, n.kind, n.id, difference)
	if purityReport != nil {
		purityReport(message)
	} else {
		log.Print(message)
	}
}
