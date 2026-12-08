package ui

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/internal/render/gpu/cpuexec"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/paint"
)

type perfVerifyRenderer struct {
	*gpu.Renderer
	t     *testing.T
	frame int
	step  string
}

func (r *perfVerifyRenderer) Render(l *paint.List, size geom.Size, scale float32) error {
	r.frame++
	if err := r.Renderer.Render(l, size, scale); err != nil {
		r.t.Fatalf("%s, frame %d: %v", r.step, r.frame, err)
	}
	return nil
}

func TestPerfInteractDamageVerified(t *testing.T) {
	if testing.Short() {
		t.Skip("rasterizes interaction frames on the CPU")
	}
	frames, partial := 0, 0
	for _, fx := range perfLive() {
		t.Run(fx.Name, func(t *testing.T) {
			d := newPerfDriver(perfPage(fx.Build), false)
			d.w.scale = 1 // keep the logical viewport, reduce CPU raster cost
			dev := cpuexec.NewDevice()
			dev.SampledOnly = true
			ren := &perfVerifyRenderer{Renderer: gpu.NewRenderer(dev), t: t, step: "mount"}
			ren.SetVerify(true)
			ren.SetVerifyStrict(true)
			d.r.renderer = ren
			d.Settle()
			if fx.Interact != nil {
				run := &perfRun{D: d}
				for i := range 4 {
					ren.step = fmt.Sprintf("Interact(%d)", i)
					d.Advance(16 * time.Millisecond)
					perfStep(run, fx.Interact, i)
				}
			}
			stats := dev.Stats()
			if failures, last := ren.VerifyFailures(); failures != 0 {
				t.Fatalf("%d verify failures: %v", failures, last)
			}
			if fx.Name == "Button" && stats.Partial == 0 {
				t.Error("Button interaction did not exercise a partial GPU frame")
			}
			frames += ren.frame
			partial += stats.Partial
			t.Logf("%d frames, %d partial draws", ren.frame, stats.Partial)
		})
	}
	t.Logf("%d frames, %d partial draws, across %d fixtures", frames, partial, len(perfLive()))
}

func TestButtonHoverTransitionVerified(t *testing.T) {
	var id ID
	h := newFPHost(t, func(c *Context) {
		id = Button(c, "Apply").Primary().ID()
	}, geom.Size{W: 320, H: 200})
	h.r.c.noAnim = false
	clock := time.Unix(1000, 0)
	h.r.clock = func() time.Time { return clock }
	h.frame()
	box, ok := h.r.c.RectOf(id)
	if !ok {
		t.Fatal("button rect missing")
	}
	h.r.HandleEvent(input.Pointer{Kind: input.Move, Pos: box.Center()})
	h.frame()
	moving, redraws := 0, 0
	for h.r.Animating() && moving < 30 {
		clock = clock.Add(16 * time.Millisecond)
		if h.frame() {
			redraws++
		}
		if h.r.lastDirty == nil {
			t.Fatalf("hover animation frame %d forced a full redraw", moving+1)
		}
		moving++
	}
	if redraws < 2 || h.r.Animating() {
		t.Fatalf("hover transition did not settle after partial draws (%d of %d)", redraws, moving)
	}
	t.Logf("%d animation frames with inferred damage, %d partial draws", moving, redraws)
}

func TestFloatButtonShadowDamageVerified(t *testing.T) {
	var id ID
	h := newFPHost(t, func(c *Context) {
		id = FloatButton(c).Primary().Tooltip("Help with floating actions").ID()
	}, geom.Size{W: 440, H: 300})
	h.frame()
	button, _ := h.r.c.RectOf(id)
	move := func(p geom.Point) {
		h.r.HandleEvent(input.Pointer{Kind: input.Move, Pos: p})
		h.frame()
	}
	move(button.Center())
	if len(h.r.c.overlays) != 2 {
		t.Fatal("tooltip did not open")
	}
	move(button.Center())
	if dirty := h.r.lastDirty; dirty == nil || len(dirty) != 0 {
		t.Fatalf("unchanged tooltip requested redraw: %v", dirty)
	}
	move(geom.Pt(5, 5))
	if len(h.r.c.overlays) != 1 || h.r.lastDirty == nil {
		t.Fatal("tooltip did not close with a partial redraw")
	}
	outside := image.Rect(410, 280, 440, 300)
	for _, r := range h.r.lastDirty {
		if r.Overlaps(outside) {
			t.Fatalf("tooltip close redrew unchanged shadow away from the button: %v", h.r.lastDirty)
		}
	}
}

func TestUntrackedTimeDamageVerified(t *testing.T) {
	deadline := time.Unix(1005, 0)
	for _, scene := range []struct {
		name string
		page func(*Context)
	}{
		{"Skeleton", func(c *Context) { Skeleton(c).Active().Show() }},
		{"Spin", func(c *Context) { Spin(c) }},
		{"Countdown", func(c *Context) { Countdown(c, "Ends in", deadline) }},
		{"Progress", func(c *Context) { Progress(c, 40).Indeterminate() }},
	} {
		t.Run(scene.name, func(t *testing.T) {
			h := newFPHost(t, scene.page, geom.Size{W: 320, H: 200})
			h.r.c.noAnim = false
			h.frame()
			if wake := h.r.NextWake(); wake.After(h.now) {
				h.now = wake
			} else if h.r.Animating() {
				h.now = h.now.Add(100 * time.Millisecond)
			} else {
				t.Fatal("expected a timer or animation")
			}
			h.r.Invalidate()
			if h.frame() || h.r.lastDirty != nil {
				t.Fatal("time-driven drawing without declared damage must redraw in full")
			}
		})
	}
}
