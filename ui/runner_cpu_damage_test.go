package ui

import (
	"image"
	"image/color"
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

func TestRunnerCPUReplaysDamagePixelForPixel(t *testing.T) {
	value := NewSignal[string]("hello")
	var id ID
	open := false
	page := func(c *Context) {
		id = Input(c, value).ID()
		c.Damage(smallDamage)
		if open {
			Overlay(c, OverlayOptions{AnchorRect: geom.R(140, 130, 90, 49)}, func() {
				Div(c, layout.Size(90, 49)).Paint(func(l *paint.List, r geom.Rect) {
					l.Shadows(r, geom.Rad(6), []paint.Shadow{{X: 15, Y: 8, Blur: 18, Spread: 18, Color: color.NRGBA{B: 100, A: 170}}})
					l.Fill(r, geom.Rad(6), color.NRGBA{R: 137, G: 157, A: 210})
				})
			})
		}
	}
	w := newWin()
	rig := newDamageRig(t, page, w, RunnerOptions{NoAnimations: true})
	ref := paint.NewCPU()
	check := func(step string) {
		t.Helper()
		rig.frame(t)
		r := rig.r
		if err := ref.Render(r.List(), r.renderSize, r.renderScale); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(r.cpu.Image().Pix, ref.Image().Pix) {
			t.Fatalf("%s differs from full render, dirty = %v", step, r.lastDirty)
		}
	}
	check("first frame")
	rig.r.Context().SetFocus(id)
	check("focus")
	rig.r.HandleEvent(input.KeyEvent{Key: input.KeyEnd, Down: true})
	check("end")
	rig.r.HandleEvent(input.Composition{Text: "ni", Cursor: 2})
	check("IME preedit")
	rig.r.HandleEvent(input.TextInput{Text: "你"})
	check("IME commit")
	rig.now = rig.r.c.wakeAt
	check("caret blink")
	open = true
	check("overlay open")
	open = false
	check("overlay closed")
	w.size = geom.Size{W: 420, H: 320}
	check("resize")
	w.scale = 1.25
	check("scale")
	newTheme := *theme.AntDesign()
	newTheme.BgLayout = color.NRGBA{R: 30, A: 255}
	rig.r.SetTheme(&newTheme)
	check("theme")
}

func BenchmarkRunnerCPUDamagedFrame(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 1040, 700))
	for i := 3; i < len(src.Pix); i += 4 {
		src.Pix[i] = 255
	}
	mark := color.NRGBA{R: 180, A: 180}
	r := NewRunner(func(c *Context) {
		Div(c, layout.Size(1040, 700)).Paint(func(l *paint.List, box geom.Rect) {
			l.DrawImage(src, box, geom.Radii{})
		})
		Div(c, layout.Size(32, 24)).Paint(func(l *paint.List, box geom.Rect) {
			l.Fill(box, geom.Rad(3), mark)
			c.Damage(box)
		})
	}, RunnerOptions{NoAnimations: true, Clock: func() time.Time { return time.Unix(1000, 0) }})
	r.Attach(&damageWin{size: geom.Size{W: 1200, H: 900}, scale: 1})
	if err := r.Frame(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		mark.R++
		if err := r.Frame(); err != nil {
			b.Fatal(err)
		}
	}
}

func TestRunnerCPUReplaysScrollDestination(t *testing.T) {
	var box *Box
	var offset, delta float32
	page := func(c *Context) {
		box = Custom(c, func(_, _ float32) geom.Size { return geom.Size{W: 180, H: 120} },
			func(l *paint.List, rect geom.Rect) {
				l.Clip(rect, geom.Rad(5))
				for i := range 15 {
					y := rect.Y + float32(13*i) + offset
					l.Fill(geom.R(rect.X+3, y, rect.W-7, 10), geom.Rad(3),
						color.NRGBA{G: uint8(20 + 11*i), A: 191})
				}
				l.Pop()
				if delta != 0 {
					box.ScrollShift(rect, geom.Point{Y: delta})
				}
			})
	}
	host := &damagePresenterWin{damageWin: damageWin{size: geom.Size{W: 480, H: 320}, scale: 1}}
	rig := newDamageRig(t, page, host, RunnerOptions{NoAnimations: true})
	rig.frame(t)
	ref := paint.NewCPU()
	for _, delta = range []float32{-15, -24, 13} {
		offset += delta
		rig.frame(t)
		r := rig.r
		if _, shifts := hints(r); len(shifts) != 1 {
			t.Fatalf("shift %v emitted %d scroll regions", delta, len(shifts))
		}
		if refErr := ref.Render(r.List(), r.renderSize, r.renderScale); refErr != nil {
			t.Fatal(refErr)
		}
		if !slices.Equal(r.cpu.Image().Pix, ref.Image().Pix) {
			t.Fatalf("scroll by %v differs from full replay", delta)
		}
	}
	if host.partial != 3 {
		t.Fatalf("partial presentations = %d, want 3", host.partial)
	}
}
