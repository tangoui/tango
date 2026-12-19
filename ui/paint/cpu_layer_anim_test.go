package paint

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func animationScene(kind LayerKind, id uint64, alpha, dx float32) *List {
	l := &List{Background: color.NRGBA{R: 100, G: 120, B: 140, A: 255}}
	view := geom.R(12, 16, 64, 42)
	layer := PushLayer{ID: id, Kind: kind, Viewport: view.Offset(dx, 0), Content: view, Offset: geom.Pt(dx, 0), Opacity: alpha}
	if kind == LayerTranslate {
		layer.Clear = white
	}
	l.PushLayer(layer)
	if kind == LayerTranslate {
		l.Fill(view, geom.Radii{}, white)
	}
	l.Fill(geom.R(14, 18, 40, 26), geom.Radii{}, color.NRGBA{R: 190, A: 100})
	l.Fill(geom.R(22, 20, 40, 35), geom.Radii{}, color.NRGBA{G: 170, A: 200})
	l.Add(Damage{})
	l.PopLayer()
	return l
}

func assertLayerAnimationPixels(t *testing.T, r, ref *CPU, l *List, dirty []image.Rectangle) {
	t.Helper()
	size := geom.Size{W: 140, H: 100}
	if _, err := r.RenderDamage(l, size, 1, dirty); err != nil {
		t.Fatal(err)
	}
	var flat List
	FlattenLayers(&flat, l, nil)
	if err := ref.Render(&flat, size, 1); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(r.Image().Pix, ref.Image().Pix) {
		t.Fatal("animation cached bitmap differs from expanded frame")
	}
}

func TestCPUOpacityLayerRecompositesWithoutReplay(t *testing.T) {
	r, ref := NewCPU(), NewCPU()
	for frame := range 10 {
		alpha := 1 - float32(frame)/10
		var dirty []image.Rectangle
		if frame > 0 {
			dirty = []image.Rectangle{image.Rect(12, 16, 76, 58)}
		}
		assertLayerAnimationPixels(t, r, ref, animationScene(LayerOpacity, 1, alpha, 0), dirty)
		if r.animationBytes == 0 {
			t.Fatal("animation bitmap was not retained")
		}
		if frame > 0 && r.animationReplayOps != 0 {
			t.Fatalf("frame %d replayed %d group commands", frame, r.animationReplayOps)
		}
	}
	changed := animationScene(LayerOpacity, 1, .1, 0)
	fill := changed.Ops[1].(FillRect)
	fill.Color = color.NRGBA{B: 210, A: 100}
	changed.Ops[1] = fill
	changed.Ops[len(changed.Ops)-2] = Damage{Rect: fill.Rect}
	assertLayerAnimationPixels(t, r, ref, changed, []image.Rectangle{image.Rect(12, 16, 76, 58)})
	if r.animationReplayOps == 0 {
		t.Fatal("changed group was not repainted")
	}
}

func TestCPUTranslateLayerCopies(t *testing.T) {
	r, ref := NewCPU(), NewCPU()
	for frame := range 12 {
		var dirty []image.Rectangle
		if frame > 0 {
			dirty = []image.Rectangle{image.Rect(12+(frame-1)*4, 16, 76+frame*4, 58)}
		}
		assertLayerAnimationPixels(t, r, ref, animationScene(LayerTranslate, 1, 1, float32(frame*4)), dirty)
		if r.animationBytes == 0 {
			t.Fatal("animation bitmap was not retained")
		}
		if frame > 0 && r.animationReplayOps != 0 {
			t.Fatalf("frame %d replayed %d translated commands", frame, r.animationReplayOps)
		}
	}
}

func TestCPULayerCacheBudget(t *testing.T) {
	r, ref := NewCPU(), NewCPU()
	r.animationBudget = 64 * 42 * 4
	for frame := range 8 {
		id := uint64(frame%2 + 1)
		assertLayerAnimationPixels(t, r, ref, animationScene(LayerOpacity, id, .5, 0), []image.Rectangle{image.Rect(12, 16, 76, 58)})
		if r.animationBytes > r.animationBudget {
			t.Fatalf("budget exceeded: %d > %d", r.animationBytes, r.animationBudget)
		}
	}
	if r.animationEvictions == 0 {
		t.Fatal("no cache entries evicted")
	}
}

func TestCPUAnimationDamageInInvisibleFrame(t *testing.T) {
	r, ref := NewCPU(), NewCPU()
	build := func(dx float32, first, second color.NRGBA, damage geom.Rect) *List {
		l := &List{Background: white}
		view := geom.R(0, 0, 64, 42)
		l.PushLayer(PushLayer{ID: 9, Kind: LayerTranslate, Viewport: view.Offset(dx, 0), Offset: geom.Pt(dx, 0), Opacity: 1, Clear: white})
		l.Fill(view, geom.Radii{}, white)
		l.Fill(geom.R(0, 0, 20, 20), geom.Radii{}, first)
		l.Fill(geom.R(40, 0, 20, 20), geom.Radii{}, second)
		l.Add(Damage{Rect: damage})
		l.PopLayer()
		return l
	}
	assertLayerAnimationPixels(t, r, ref, build(-30, red, red, geom.Rect{}), nil)
	assertLayerAnimationPixels(t, r, ref, build(-30, blu, red, geom.R(0, 0, 20, 20)), []image.Rectangle{})
	assertLayerAnimationPixels(t, r, ref, build(0, blu, blu, geom.R(40, 0, 20, 20)), []image.Rectangle{image.Rect(0, 0, 64, 42)})
}
