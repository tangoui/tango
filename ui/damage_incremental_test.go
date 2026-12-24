package ui

import (
	"image/color"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

func TestIncrementalDamageCoversFingerprint(t *testing.T) {
	const boxes = 12
	var colors [boxes]*Signal[uint8]
	for i := range colors {
		colors[i] = NewSignal(uint8(i + 20))
	}
	rect := func(i int) geom.Rect {
		return geom.Rect{X: float32(i%4*38 + 14), Y: float32(i/4*38 + 14), W: 15, H: 15}
	}
	h := newFPHost(t, func(c *Context) {
		for i, signal := range colors {
			r := rect(i)
			n := c.add("damage-probe", "")
			n.paintKey = signal
			flexLayoutAbsolute(n, r)
			n.paint = func(l *paint.List, r geom.Rect) {
				l.Fill(r, geom.Radii{}, color.NRGBA{R: signal.Get(c), A: 255})
			}
		}
	}, geom.Size{W: 320, H: 220})
	t.Cleanup(h.r.Close)
	h.frame()
	random := rand.New(rand.NewPCG(43, 88))
	for frame := range 200 {
		i := random.IntN(boxes)
		previous := h.r.c.fp.previousSnapshot()
		previousOps := slices.Clone(h.r.List().Ops)
		colors[i].Set(uint8(frame + 71))
		if !h.frame() {
			t.Fatalf("frame %d did not exercise the partial renderer", frame)
		}
		damage, shift := hints(h.r)
		reference := Context{fp: fpState{
			cur:  h.r.c.fp.previousSnapshot(),
			prev: previous, prevOps: previousOps,
		}}
		want, ok := reference.fingerprintDamage(nil, h.r.List().Ops, true)
		if !ok || len(want) == 0 {
			t.Fatalf("reference frame %d did not find damage: %v (ordered=%v)", frame, want, ok)
		}
		for _, bounds := range want {
			if !covered(damage, bounds) {
				t.Fatalf("frame %d misses fingerprint damage %v: %v", frame, bounds, damage)
			}
		}
		if len(shift) != 0 || len(damage) == 0 || !covered(damage, rect(i)) {
			t.Fatalf("frame %d does not cover box %d: %v", frame, i, damage)
		}
		for _, r := range damage {
			if r != r.Intersect(rect(i)) {
				t.Fatalf("frame %d damages area outside changed box %d: %v", frame, i, r)
			}
		}
		if h.r.c.fp.prevHashed {
			t.Fatalf("frame %d hashed the full node list", frame)
		}
	}
}

func flexLayoutAbsolute(n *node, r geom.Rect) {
	n.ln.Absolute = true
	n.ln.Pos.Left, n.ln.Pos.Top = r.X, r.Y
	n.ln.Pos.Right, n.ln.Pos.Bottom = layout.Unset, layout.Unset
	n.ln.Width, n.ln.Height = r.W, r.H
}

func TestBlurDamageIncremental(t *testing.T) {
	col := NewSignal(uint8(50))
	blur := geom.Rect{X: 90, Y: 40, W: 45, H: 45}
	changed := geom.Rect{X: 82, Y: 50, W: 5, H: 5}
	g := newDamageRig(t, func(c *Context) {
		Div(c, layout.Abs(changed.X, changed.Y, layout.Unset, layout.Unset), layout.Size(changed.W, changed.H)).
			Paint(func(l *paint.List, r geom.Rect) {
				l.Fill(r, geom.Radii{}, color.NRGBA{R: col.Get(c), A: 255})
				c.Damage(r)
			})
		Div(c, layout.Abs(blur.X, blur.Y, layout.Unset, layout.Unset), layout.Size(blur.W, blur.H)).
			Paint(func(l *paint.List, r geom.Rect) { l.BackdropBlur(r, geom.Radii{}, 6) })
	}, newWin(), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	t.Cleanup(g.r.Close)
	g.frame(t)
	col.Set(190)
	g.frame(t)
	damage, _ := hints(g.r)
	if !covered(damage, blur) {
		t.Fatalf("change within blur reach is missing blur output damage: %v", damage)
	}
	if g.r.c.fp.prevHashed {
		t.Fatal("blur frame hashed the full node list")
	}
}

func TestScrollShiftDamageUnchanged(t *testing.T) {
	t.Run("copy and exposed strip", TestFingerprintPureScroll)
	t.Run("sticky header and copied ghost", TestScrollShiftStickyHeaderDamaged)
	t.Run("declaration expired", TestRetainedPaintExpiresScrollShift)
}

func TestDenseDamageIndexesPreviousRecords(t *testing.T) {
	const boxes = 128
	revision := NewSignal(uint8(0))
	h := newFPHost(t, func(c *Context) {
		value := revision.Get(c)
		for i := range boxes {
			n := c.add("dense-damage-probe", "")
			flexLayoutAbsolute(n, geom.R(float32(i%16*10), float32(i/16*10), 8, 8))
			n.paint = func(l *paint.List, r geom.Rect) {
				l.Fill(r, geom.Radii{}, color.NRGBA{R: value, A: 255})
			}
		}
	}, geom.Size{W: 320, H: 220})
	t.Cleanup(h.r.Close)
	h.frame()
	for _, value := range []uint8{12, 25, 37} {
		previous := h.r.c.fp.previousSnapshot()
		previousOps := slices.Clone(h.r.List().Ops)
		revision.Set(value)
		h.frame()
		store := &h.r.c.fp.ranges.store
		if len(store.byPosition) != 0 || cap(store.byPosition) < len(previous) {
			t.Fatalf("dense match did not index %d previous records or retained its index after commit", len(previous))
		}
		reference := Context{fp: fpState{
			cur: h.r.c.fp.previousSnapshot(), prev: previous, prevOps: previousOps,
		}}
		want, ok := reference.fingerprintDamage(nil, h.r.List().Ops, true)
		damage, _ := hints(h.r)
		if !ok || len(want) == 0 {
			t.Fatalf("reference damage is empty or unordered: %v", want)
		}
		for _, bounds := range want {
			if !covered(damage, bounds) {
				t.Fatalf("dense match missed %v: %v", bounds, damage)
			}
		}
	}
}

func TestIdenticalSolidRecordNeedsNoFingerprintScan(t *testing.T) {
	r := geom.R(5, 7, 20, 30)
	ops := []paint.Op{paint.FillRect{Rect: r, Color: color.NRGBA{R: 10, A: 255}}}
	rec := fpNode{id: 1, parent: -1, a1: 1, b0: 1, b1: 1, rect: r, clip: r, org: r.Min(), sh: -1, shKids: -1, reusedFrom: -1}
	c := Context{fp: fpState{prev: []fpNode{rec}, cur: []fpNode{rec}, prevOps: ops}}
	commands := paintCommands{recorded: ops, scanned: &c.fp.scannedCommands}
	got, ok := c.damageRecordGap(nil, commands, paintRange{0, 1}, paintRange{0, 1}, true, true, true)
	if !ok || len(got) != 0 {
		t.Fatalf("unchanged solid record damaged %v, ordered=%v", got, ok)
	}
	if c.fp.scannedCommands != 0 {
		t.Fatalf("unchanged solid record fingerprinted %d commands", c.fp.scannedCommands)
	}
	changed := []paint.Op{paint.FillRect{Rect: r, Color: color.NRGBA{R: 11, A: 255}}}
	c.fp.cur[0] = rec
	got, ok = c.damageRecordGap(nil, paintCommands{recorded: changed}, paintRange{0, 1}, paintRange{0, 1}, true, true, true)
	if !ok || !covered(got, r) {
		t.Fatalf("changed solid record damage=%v ordered=%v", got, ok)
	}
}

func TestPaintRecordPositionIndexRebasesLazyOffsets(t *testing.T) {
	var f paintRecordFrame
	f.begin()
	for i := range 64 {
		f.append(1, fpNode{id: ID(i + 1), a0: int32(i), parent: -1})
	}
	f.commit()
	store := &f.store
	left, right := store.split(store.root, 17)
	store.offset(right, paintRecordOffsets{op: 7, record: 3, hit: 2})
	store.root = store.join(right, left)
	type entry struct {
		slot int32
		rec  fpNode
	}
	want := make([]entry, 64)
	for i := range want {
		want[i].slot, want[i].rec = store.at(int32(i))
	}
	store.indexPositions()
	if len(store.byPosition) != len(want) {
		t.Fatalf("indexed %d records, want %d", len(store.byPosition), len(want))
	}
	for i, entry := range want {
		slot, rec := store.at(int32(i))
		if slot != entry.slot || rec != entry.rec || store.slot(slot).offset != (paintRecordOffsets{}) {
			t.Fatalf("indexed record %d differs from tree lookup", i)
		}
		if got := store.slot(slot).position; got != int32(i) {
			t.Fatalf("indexed record rank = %d, want %d", got, i)
		}
	}
}

func TestDensePaintOpeningUsesRankOnly(t *testing.T) {
	const boxes = 128
	revision := NewSignal(uint8(0))
	h := newFPHost(t, func(c *Context) {
		value := revision.Get(c)
		for i := range boxes {
			n := c.add("paint-rank-probe", "")
			flexLayoutAbsolute(n, geom.R(float32(i%16*10), float32(i/16*10), 8, 8))
			n.paint = func(l *paint.List, r geom.Rect) {
				l.Fill(r, geom.Radii{}, color.NRGBA{R: value, A: 255})
			}
		}
	}, geom.Size{W: 320, H: 220})
	t.Cleanup(h.r.Close)
	h.frame()
	revision.Set(23)
	h.frame()
	if got := h.r.c.fp.ranges.store.offsetLookups; got > 4 {
		t.Fatalf("opening %d rebuilt records requested %d full offset lookups", boxes, got)
	}
}

func TestPaintRecordRankAfterMove(t *testing.T) {
	var f paintRecordFrame
	f.begin()
	nodes := make([]node, 32)
	indices := make([]retainedPaintIndex, len(nodes))
	for i := range nodes {
		slot := f.append(1, fpNode{n: &nodes[i], id: ID(i + 1), a0: int32(i), parent: -1})
		indices[i] = retainedPaintIndex{frame: 1, index: slot}
	}
	f.commit()
	s := &f.store
	left, right := s.split(s.root, 8)
	s.offset(right, paintRecordOffsets{op: 11, record: -8, hit: 2})
	s.root = s.join(right, left)
	for i, index := range indices {
		want := int32((i + 24) % 32)
		rank, ok := s.lookupPosition(index, &nodes[i], nil)
		if !ok || rank != want {
			t.Fatalf("rank %d: got %d, %t, want %d", i, rank, ok, want)
		}
		at, rec, ok := s.lookup(index, &nodes[i])
		_, expected := s.at(want)
		if !ok || at != want || rec != expected {
			t.Fatalf("full offset lookup differs after moving record %d", i)
		}
	}
	bad := indices[0]
	bad.frame++
	if _, ok := s.lookupPosition(bad, &nodes[0], nil); ok {
		t.Fatal("rank lookup accepted a stale slot generation")
	}
}

func TestDenseDamageIndexesMixedRetainedRecords(t *testing.T) {
	const boxes = 128
	revision := NewSignal(uint8(0))
	stable := func(c *Context, _ struct{}) {
		n := c.add("stable-damage-probe", "")
		flexLayoutAbsolute(n, geom.R(200, 120, 12, 12))
		n.paint = func(l *paint.List, r geom.Rect) {
			l.Fill(r, geom.Radii{}, color.NRGBA{G: 180, A: 255})
		}
	}
	h := newFPHost(t, func(c *Context) {
		Comp(c, stable, struct{}{})
		value := revision.Get(c)
		for i := range boxes {
			n := c.add("dense-damage-probe", "")
			flexLayoutAbsolute(n, geom.R(float32(i%16*10), float32(i/16*10), 8, 8))
			n.paint = func(l *paint.List, r geom.Rect) {
				l.Fill(r, geom.Radii{}, color.NRGBA{R: value, A: 255})
			}
		}
	}, geom.Size{W: 320, H: 220})
	t.Cleanup(h.r.Close)
	h.frame()
	for _, value := range []uint8{12, 25, 37} {
		previous := h.r.c.fp.previousSnapshot()
		previousOps := slices.Clone(h.r.List().Ops)
		revision.Set(value)
		h.frame()
		fp := &h.r.c.fp
		if len(fp.recordRanges) == 0 || fp.matchedRecords < boxes {
			t.Fatalf("fixture needs retained and dense changed records: ranges=%d matched=%d", len(fp.recordRanges), fp.matchedRecords)
		}
		store := &fp.ranges.store
		if len(store.byPosition) != 0 || cap(store.byPosition) < len(previous) {
			t.Fatalf("dense mixed match did not index %d previous records or retained its index after commit", len(previous))
		}
		reference := Context{fp: fpState{cur: fp.previousSnapshot(), prev: previous, prevOps: previousOps}}
		want, ok := reference.fingerprintDamage(nil, h.r.List().Ops, true)
		damage, _ := hints(h.r)
		if !ok || len(want) == 0 {
			t.Fatalf("reference damage is empty or unordered: %v", want)
		}
		for _, bounds := range want {
			if !covered(damage, bounds) {
				t.Fatalf("dense mixed match missed %v: %v", bounds, damage)
			}
		}
	}
}

func TestSparseDamageLeavesPreviousTreeUnindexed(t *testing.T) {
	change := NewSignal(uint8(0))
	stable := func(c *Context, _ struct{}) {
		for i := range 128 {
			n := c.add("stable-damage-probe", "")
			flexLayoutAbsolute(n, geom.R(float32(i%16*10), float32(i/16*10), 8, 8))
			n.paint = func(l *paint.List, r geom.Rect) { l.Fill(r, geom.Radii{}, color.NRGBA{G: 120, A: 255}) }
		}
	}
	h := newFPHost(t, func(c *Context) {
		Comp(c, stable, struct{}{})
		n := c.add("changed-damage-probe", "")
		flexLayoutAbsolute(n, geom.R(200, 120, 12, 12))
		n.paint = func(l *paint.List, r geom.Rect) { l.Fill(r, geom.Radii{}, color.NRGBA{R: change.Get(c), A: 255}) }
	}, geom.Size{W: 320, H: 220})
	t.Cleanup(h.r.Close)
	h.frame()
	change.Set(23)
	h.frame()
	if len(h.r.c.fp.recordRanges) == 0 {
		t.Fatal("fixture needs retained records")
	}
	if got := cap(h.r.c.fp.ranges.store.byPosition); got != 0 {
		t.Fatalf("sparse damage indexed %d old record slots", got)
	}
}

func TestMergeDamageContainsAndKeepsOverlaps(t *testing.T) {
	outer := geom.R(1.125, 2.75, 16.25, 14.5)
	inner := geom.R(2, 3, 3, 4)
	overlap := geom.R(15, 9, 12, 18)
	got := mergeDamage([]geom.Rect{inner, outer, outer, overlap}, geom.R(0, 0, 30, 30))
	if !slices.Equal(got, []geom.Rect{outer, overlap}) {
		t.Fatalf("mergeDamage = %v", got)
	}
}
