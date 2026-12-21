package ui

import (
	"image/color"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/internal/paintstate"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

type retainedTestLeaf struct {
	tint  *Signal[uint8]
	extra *Signal[bool]
	calls *int
}

func buildRetainedTestLeaf(c *Context, config retainedTestLeaf) {
	n := c.add("retained-test-leaf", "")
	n.ln.Width, n.ln.Height = 20, 16
	c.interact(n, true, input.CursorPointer)
	n.paintKey = config
	n.paint = func(l *paint.List, r geom.Rect) {
		(*config.calls)++
		l.Fill(r, geom.Radii{}, color.NRGBA{R: config.tint.Get(c), A: 255})
		if config.extra != nil && config.extra.Get(c) {
			l.Fill(r.Expand(-3), geom.Radii{}, color.NRGBA{B: 195, A: 255})
		}
	}
}

func TestCleanSubtreeNotRepainted(t *testing.T) {
	changed := NewSignal(false)
	tint := NewSignal(uint8(40))
	var calls int
	const count = 1000
	g := newDamageRig(t, func(c *Context) {
		label := "A"
		if changed.Get(c) {
			label = "B"
		}
		Text(c, label).Layout(layout.Size(20, 20))
		for range count {
			Comp(c, buildRetainedTestLeaf, retainedTestLeaf{tint: tint, calls: &calls})
		}
	}, &damageWin{size: geom.Size{W: 400, H: count*17 + 100}, scale: 1}, RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)
	g.frame(t)
	if calls != count {
		t.Fatalf("first frame painted %d of %d nodes", calls, count)
	}
	calls = 0
	changed.Set(true)
	g.frame(t)
	if calls != 0 {
		t.Fatalf("editing one label repainted %d stable siblings", calls)
	}
	if got := g.r.c.paintSubtrees.reused; got < count {
		t.Fatalf("retained %d stable node outputs, want at least %d", got, count)
	}
}

func TestInPlaceOverwriteVsSplice(t *testing.T) {
	a, b := NewSignal(uint8(81)), NewSignal(uint8(94))
	extra := NewSignal(false)
	var calls int
	g := newDamageRig(t, func(c *Context) {
		buildRetainedTestLeaf(c, retainedTestLeaf{tint: a, extra: extra, calls: &calls})
		buildRetainedTestLeaf(c, retainedTestLeaf{tint: b, calls: &calls})
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)
	g.frame(t)
	ops := g.r.List().Ops
	first := &ops[0]
	a.Set(82)
	g.frame(t)
	if &g.r.List().Ops[0] != first {
		t.Fatal("same-length edit replaced the command buffer")
	}
	extra.Set(true)
	g.frame(t)
	b.Set(95)
	g.frame(t)
	list := drawingCommands(g.r.List().Ops)
	want := []color.NRGBA{{R: 82, A: 255}, {B: 195, A: 255}, {R: 95, A: 255}}
	if len(list) != len(want) {
		t.Fatalf("recorded %d draw commands, want %d", len(list), len(want))
	}
	for i, op := range list {
		if fill, ok := op.(paint.FillRect); !ok || fill.Color != want[i] {
			t.Errorf("command %d = %v, want fill color %v", i, op, want[i])
		}
	}
}

type retainedRandomState struct {
	tint     uint8
	mask     uint8
	inset    int
	shift    int
	reversed bool
}

func TestRetainedPaintMatchesFull(t *testing.T) {
	state := NewSignal(retainedRandomState{mask: 255})
	page := func(c *Context) {
		settings := state.Get(c)
		Scroll(c, func() {
			for i := range 8 {
				if settings.reversed {
					i = 7 - i
				}
				if settings.mask&(1<<i) == 0 {
					continue
				}
				Key(c, i, func() {
					Button(c, string(rune('A'+i))).Layout(layout.Size(80+float32(settings.inset), 28))
				})
			}
		}, layout.Size(160, 120)).ScrollTo(0, float64(settings.shift))
		Div(c, layout.Size(20, 20)).Bg(color.NRGBA{R: settings.tint, A: 255})
	}
	makeRig := func() *damageRig {
		g := newDamageRig(t, page, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
		t.Cleanup(g.r.Close)
		return g
	}
	incremental, full := makeRig(), makeRig()
	random := rand.New(rand.NewPCG(4, 2))
	for frame := range 2000 {
		settings := retainedRandomState{
			tint: uint8(random.Uint32()), mask: uint8(random.Uint32()),
			inset: random.IntN(12), shift: random.IntN(60), reversed: random.IntN(2) == 0,
		}
		state.Set(settings)
		if frame%7 == 0 {
			event := input.Pointer{Kind: input.Move, Pos: geom.Pt(16, float32(random.IntN(150)))}
			incremental.r.HandleEvent(event)
			full.r.HandleEvent(event)
		}
		incremental.frame(t)
		full.r.Invalidate()
		full.frame(t)
		checkPaintFrameMatch(t, frame, incremental.r, full.r)
		incremental.now = incremental.now.Add(time.Millisecond)
		full.now = incremental.now
	}
}

func checkPaintFrameMatch(t *testing.T, frame int, got, want *Runner) {
	t.Helper()
	a, b := drawingCommands(got.List().Ops), drawingCommands(want.List().Ops)
	if len(a) != len(b) {
		t.Fatalf("frame %d recorded %d and %d drawing commands", frame, len(a), len(b))
	}
	for i, op := range a {
		if !paintstate.EqualOp(op, b[i]) {
			t.Fatalf("frame %d command %d differs: %v vs %v", frame, i, op, b[i])
		}
	}
	x, y := got.c, want.c
	if !slices.Equal(x.hits, y.hits) || !slices.Equal(x.focusList, y.focusList) ||
		!maps.Equal(x.rects, y.rects) || !slices.Equal(
		x.resolvedPointerRegions(slices.Clone(x.ptr.regions)), y.resolvedPointerRegions(slices.Clone(y.ptr.regions)),
	) {
		t.Fatalf("frame %d differs in hits, focus, geometry or pointer regions", frame)
	}
	if len(x.prevScroll) != len(y.prevScroll) {
		t.Fatalf("frame %d has %d and %d scroll targets", frame, len(x.prevScroll), len(y.prevScroll))
	}
	for i, target := range x.prevScroll {
		ref := y.prevScroll[i]
		if target.s.kbPad != ref.s.kbPad {
			t.Fatalf("frame %d target %d keyboard padding differs", frame, i)
		}
		target.s, ref.s = nil, nil
		if target != ref {
			t.Fatalf("frame %d target %d differs: %v vs %v", frame, i, target, ref)
		}
	}
}

func TestRetainedSubtreeChildRemoved(t *testing.T) {
	checkRetainedSubtreeChildChange(t, -1)
}

func TestRetainedSubtreeChildReparented(t *testing.T) {
	checkRetainedSubtreeChildChange(t, 1)
}

func TestRetainedSubtreePointerHitOffset(t *testing.T) {
	prefix := NewSignal(false)
	g := newDamageRig(t, func(c *Context) {
		if prefix.Get(c) {
			n := Div(c).n
			flexLayoutAbsolute(n, geom.R(140, 0, 40, 40))
			c.interact(n, true, input.CursorPointer)
		}
		Comp(c, buildRetainedPointerRegion, struct{}{})
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)
	g.frame(t)
	c := g.r.c
	if len(c.ptr.regions) != 1 {
		t.Fatalf("painted %d pointer regions, want one", len(c.ptr.regions))
	}
	initial := c.ptr.regions[0]
	for _, on := range []bool{true, false, true} {
		prefix.Set(on)
		g.frame(t)
		if c.paintSubtrees.regionRanges.omitted != 1 || c.ptr.regions[0] != initial {
			t.Fatal("copied a retained pointer region when its hit indices moved")
		}
		want := 0
		if on {
			want = 1
		}
		region := &c.ptr.regions[0]
		from, to := c.pointerRegionHits(region)
		p := geom.Pt(10, 10)
		hit, layer := c.hitAt(p)
		if from != want || to != want+1 || hit != want || !c.pointerRegionCovers(region, p, hit, layer, true) {
			t.Fatalf("prefix=%v: region hits=[%d,%d), hit=%d, want [%d,%d)", on, from, to, hit, want, want+1)
		}
	}
}

func buildRetainedPointerRegion(c *Context, _ struct{}) {
	b := Div(c, layout.Size(60, 60)).TakePointer(PanXY)
	b.n.paintKey = true
	b.inline(func() {
		n := Div(c, layout.Size(30, 30)).n
		n.paintKey = true
		c.interact(n, true, input.CursorPointer)
	})
}

func checkRetainedSubtreeChildChange(t *testing.T, destination int) {
	t.Helper()
	host := NewSignal(0)
	makeRig := func() (*damageRig, **node) {
		var child *node
		g := newDamageRig(t, func(c *Context) {
			left := Div(c, layout.Size(150, 80)).n
			right := Div(c, layout.Size(150, 80)).n
			left.paintKey, right.paintKey = true, true
			child = nil
			i := host.Get(c)
			if i < 0 {
				return
			}
			parent := [2]*node{left, right}[i]
			// Keep the key scope fixed as the same child changes layout hosts.
			prev := c.cur
			c.cur = parent
			Key(c, "moving child", func() {
				b := Div(c, layout.Size(40, 28)).Bg(color.NRGBA{R: 90, A: 255})
				child = b.n
				child.paintKey = true
				c.interact(child, true, input.CursorPointer)
			})
			c.cur = prev
		}, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
		t.Cleanup(g.r.Close)
		return g, &child
	}
	retained, child := makeRig()
	full, _ := makeRig()
	var original *node
	var originalHost *node
	for frame := range 5 {
		if frame == 2 {
			host.Set(destination)
		}
		retained.frame(t)
		full.r.Invalidate()
		full.frame(t)
		checkPaintFrameMatch(t, frame, retained.r, full.r)
		c := retained.r.c
		if frame == 0 {
			original = *child
			originalHost = original.parent
		}
		if frame < 2 {
			continue
		}
		if destination == -1 {
			if _, ok := c.RectOf(original.id); ok || c.focusOrder.Contains(original.id) || c.layerOf(original.id) >= 0 {
				t.Fatalf("frame %d still exposes the removed child", frame)
			}
		} else if *child != original || original.parent == originalHost || mirrorCollect(c)[original.id].n != original {
			t.Fatalf("frame %d did not paint the retained child in its new parent", frame)
		}
	}
}

func TestRetainedSubtreeHundredFrames(t *testing.T) {
	marker := NewSignal(uint8(0))
	var calls int
	const count = 100
	g := newDamageRig(t, func(c *Context) {
		buildRetainedTestLeaf(c, retainedTestLeaf{tint: marker, calls: &calls})
		Comp(c, buildPaintFixedCostShell, count)
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)
	g.frame(t)
	c := g.r.c
	shell := c.root.kids[1]
	last := shell.kids[count-1]
	lastIndex := last.retainedPaint
	var peak, recorded, slots int
	g.r.observePaintWork = func(bool) { peak = max(peak, len(c.fp.ranges.slots)) }
	for frame := range 100 {
		peak = 0
		marker.Set(uint8(frame + 1))
		g.frame(t)
		s := &c.paintSubtrees
		if s.reused < count || s.recordsCopied > 1 || s.indexWrites > 4 {
			t.Fatalf("frame %d reused %d, copied %d records and wrote %d indices", frame, s.reused, s.recordsCopied, s.indexWrites)
		}
		if frame == 0 {
			recorded, slots = peak, len(c.fp.ranges.store.nodes)
		}
		if peak > recorded || len(c.fp.ranges.store.nodes) > slots {
			t.Fatalf("frame %d grew paint record storage: freshly recorded %d/%d, slots %d/%d", frame, peak, recorded, len(c.fp.ranges.store.nodes), slots)
		}
		if last.retainedPaint != lastIndex || !c.nodeDrawn(last) {
			t.Fatalf("frame %d lost direct access to the original leaf record", frame)
		}
	}
}

func TestRetainedSubtreeThemeScaleRTL(t *testing.T) {
	dir := NewSignal(LTR)
	makeRig := func() *damageRig {
		g := newDamageRig(t, func(c *Context) {
			ConfigProvider(c).Direction(dir.Get(c)).Body(func() {
				Row(c, func() {
					Text(c, "First").Layout(layout.Size(48, 28))
					Button(c, "Second").Layout(layout.Size(82, 32))
					Comp(c, buildPaintFixedCostShell, 30)
				})
			})
		}, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
		t.Cleanup(g.r.Close)
		return g
	}
	retained, full := makeRig(), makeRig()
	dark := theme.AntDesign(theme.Dark())
	for frame := range 8 {
		if frame == 2 {
			retained.r.SetTheme(dark)
			full.r.SetTheme(dark)
		}
		if frame == 4 {
			retained.r.SetUIScale(1.25)
			full.r.SetUIScale(1.25)
		}
		if frame == 6 {
			dir.Set(RTL)
		}
		retained.frame(t)
		full.r.Invalidate()
		full.frame(t)
		checkPaintFrameMatch(t, frame, retained.r, full.r)
	}
}

func TestRetainedPaintOverlayLayers(t *testing.T) {
	order := NewSignal([2]int{1, 2})
	var ids [3]ID
	g := newDamageRig(t, func(c *Context) {
		for _, panel := range order.Get(c) {
			if panel == 0 {
				continue
			}
			Key(c, panel, func() {
				Overlay(c, OverlayOptions{Place: ScreenCenter}, func() {
					ids[panel] = Button(c, "Overlay target").n.id
				}, layout.Size(120, 70))
			})
		}
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)
	for _, next := range [][2]int{{1, 2}, {2, 1}, {2, 0}, {1, 2}} {
		order.Set(next)
		g.frame(t)
		for layer, panel := range next {
			if panel == 0 {
				continue
			}
			if got := g.r.c.layerOf(ids[panel]); got != layer+1 {
				t.Fatalf("panels %v: hit layer=%d, want %d", next, got, layer+1)
			}
			at := slices.IndexFunc(g.r.c.focusList, func(e focusEntry) bool { return e.id == ids[panel] })
			if at != layer || g.r.c.focusList[at].layer != layer+1 {
				t.Fatalf("panels %v: focus order/layer differs: %v", next, g.r.c.focusList)
			}
		}
	}
}

func TestRetainedPaintClippedFocus(t *testing.T) {
	shift := NewSignal(0)
	var button ID
	g := newDamageRig(t, func(c *Context) {
		scroll := Scroll(c, func() {
			Column(c, func() {
				button = Button(c, "Visible again").n.id
				Div(c, layout.H(360))
			}).n.keepFocus = true
		}, layout.Size(160, 100))
		scroll.ScrollTo(0, float64(shift.Get(c)))
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)
	for _, offset := range []int{0, 140, 0} {
		shift.Set(offset)
		g.frame(t)
		c := g.r.c
		got := slices.ContainsFunc(c.hits, func(h hit) bool { return h.id == button })
		if got != (offset == 0) || !c.focusOrder.Contains(button) {
			t.Fatalf("scroll %d: hit=%v focus=%v", offset, got, c.focusOrder.Contains(button))
		}
		rect, ok := c.rects[button]
		if !ok || (rect.Y < 0) != (offset > 0) {
			t.Fatalf("scroll %d: semantic rect=%v present=%v", offset, rect, ok)
		}
	}
}

func TestRetainedPaintUnmountAndReuseID(t *testing.T) {
	show, tint := NewSignal(true), NewSignal(uint8(91))
	var id ID
	var calls int
	g := newDamageRig(t, func(c *Context) {
		if show.Get(c) {
			buildRetainedTestLeaf(c, retainedTestLeaf{tint: tint, calls: &calls})
			id = c.root.kids[0].id
		}
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)
	g.frame(t)
	first := id
	show.Set(false)
	g.frame(t)
	if len(drawingCommands(g.r.List().Ops)) != 0 || g.r.c.layerOf(id) >= 0 || g.r.c.focusOrder.Contains(id) {
		t.Fatal("unmounted node still contributes drawing, hits or focus order")
	}
	tint.Set(123)
	show.Set(true)
	g.frame(t)
	drawing := drawingCommands(g.r.List().Ops)
	if id != first || len(drawing) != 1 || drawing[0].(paint.FillRect).Color.R != 123 || !g.r.c.focusOrder.Contains(id) {
		t.Fatalf("remount ID=%v first=%v drawing=%v focus=%v", id, first, drawing, g.r.c.focusOrder.Contains(id))
	}
}

func TestRetainedPaintExpiresScrollShift(t *testing.T) {
	shift := NewSignal(false)
	tint := NewSignal(uint8(40))
	var calls int
	view := geom.Rect{W: 60, H: 60}
	g := newDamageRig(t, func(c *Context) {
		Div(c, layout.Size(60, 60)).Body(func() {
			if shift.Get(c) {
				c.ScrollShift(view, geom.Pt(0, 5))
			}
			Comp(c, buildRetainedTestLeaf, retainedTestLeaf{tint: tint, calls: &calls})
		})
		c.Damage(geom.Rect{X: 80, W: 2, H: 2})
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)
	g.frame(t)
	shift.Set(true)
	g.frame(t)
	found := slices.ContainsFunc(g.r.c.fp.previousSnapshot(), func(rec fpNode) bool {
		return rec.n.kind == "retained-test-leaf" && rec.sh >= 0
	})
	if !found {
		t.Fatal("scroll shift did not reach the retained child")
	}
	shift.Set(false)
	g.frame(t)
	if got := g.r.c.paintSubtrees.reused; got == 0 {
		t.Fatal("frame did not reuse the child from the shifted frame")
	}
}

func TestEditableLabelRepaintsSuffixOnPointerMove(t *testing.T) {
	text := NewSignal("Edit this label")
	var label *Label
	g := newDamageRig(t, func(c *Context) {
		label = Text(c, text.Get(c)).Editable(text)
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)
	g.frame(t)
	st := label.typo()
	if len(st.rects) == 0 {
		t.Fatal("edit icon had no painted rectangle")
	}
	hover := g.r.c.ThemeFor(theme.CompTypography).Components.Typography.ActionHoverColor
	hasHoverIcon := func() bool {
		for _, op := range g.r.List().Ops {
			if path, ok := op.(paint.FillPath); ok && path.Color == hover {
				return true
			}
		}
		return false
	}
	if hasHoverIcon() {
		t.Fatal("edit icon started in its hover color")
	}
	rect := st.rects[0]
	g.r.HandleEvent(input.Pointer{Kind: input.Move, Pos: geom.Pt(rect.X+rect.W/2, rect.Y+rect.H/2)})
	g.frame(t)
	if !hasHoverIcon() {
		t.Fatal("edit icon retained its idle color under the pointer")
	}
}

func TestRetainedPaintChecksInheritanceOncePerStableSubtree(t *testing.T) {
	changed := NewSignal(uint8(10))
	tint := NewSignal(uint8(40))
	var calls, edited int
	const stableCount = 400
	g := newDamageRig(t, func(c *Context) {
		buildRetainedTestLeaf(c, retainedTestLeaf{tint: changed, calls: &edited})
		Column(c, func() {
			for range stableCount {
				buildRetainedTestLeaf(c, retainedTestLeaf{tint: tint, calls: &calls})
			}
		}).n.paintKey = true
	}, &damageWin{size: geom.Size{W: 400, H: 10000}, scale: 1}, RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)
	g.frame(t)
	changed.Set(20)
	calls = 0
	g.frame(t)
	s := &g.r.c.paintSubtrees
	if calls != 0 || s.reused < stableCount {
		t.Fatalf("stable children repainted=%d reused=%d", calls, s.reused)
	}
	if s.inheritanceChecks > 4 {
		t.Fatalf("checked paint inheritance for %d retained records, visited %d nodes", s.inheritanceChecks, s.visited)
	}
}
