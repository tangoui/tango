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
		previous := slices.Clone(h.r.c.fp.prev)
		previousOps := slices.Clone(h.r.paintBuffer.work)
		colors[i].Set(uint8(frame + 71))
		if !h.frame() {
			t.Fatalf("frame %d did not exercise the partial renderer", frame)
		}
		damage, shift := hints(h.r)
		reference := Context{fp: fpState{
			cur:  slices.Clone(h.r.c.fp.prev),
			prev: previous, prevOps: previousOps,
		}}
		want, ok := reference.fingerprintDamage(nil, h.r.paintBuffer.work, true)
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
