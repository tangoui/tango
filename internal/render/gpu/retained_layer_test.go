package gpu_test

import (
	"image"
	"image/color"
	"testing"

	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/internal/render/gpu/cpuexec"
	"github.com/tangoui/tango/internal/render/gpu/internal/retainedtest"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

func retainedScene(y float32, clear color.NRGBA) *paint.List {
	view := geom.R(0, 0, 80, 97)
	l := &paint.List{Background: clear}
	l.PushLayer(paint.PushLayer{
		ID: 1, Viewport: view, Offset: geom.Pt(0, -y), Opacity: 1,
		Content: geom.R(0, 0, 80, 1500), Clear: clear,
	})
	for i := range 160 {
		l.Fill(geom.R(4, float32(8*i), 72, 5), geom.Radii{},
			color.NRGBA{R: uint8(31 * i), G: uint8(111 * i), B: 123, A: 127})
	}
	l.PopLayer()
	return l
}

func compareRetainedFrame(t *testing.T, renderer *gpu.Renderer, device *cpuexec.Device, l *paint.List, size geom.Size, scale float32) {
	t.Helper()
	var flat paint.List
	paint.FlattenLayers(&flat, l, nil)
	ref := cpuexec.NewDevice()
	if err := gpu.NewRenderer(ref).Render(&flat, size, scale); err != nil {
		t.Fatal(err)
	}
	if err := renderer.Render(l, size, scale); err != nil {
		t.Fatal(err)
	}
	a, b := device.Target(), ref.Target()
	if a.Bounds() != b.Bounds() {
		t.Fatalf("retained target bounds %v, want %v", a.Bounds(), b.Bounds())
	}
	for i, want := range b.Pix {
		got := a.Pix[i]
		if int(got)-int(want) > 1 || int(want)-int(got) > 1 {
			pixel := image.Pt(i/4%b.Rect.Dx(), i/4/b.Rect.Dx())
			t.Fatalf("pixel %v channel %d: retained=%d, full=%d", pixel, i%4, got, want)
		}
	}
}

func TestRetainedLayerScrollDrawsOnlyStrip(t *testing.T) {
	device := cpuexec.NewDevice()
	r := gpu.NewRenderer(device)
	r.SetVerify(false)
	if !r.SupportsLayers() {
		t.Fatal("cpuexec does not support retained layers")
	}
	size := geom.Size{W: 96, H: 115}
	clear := color.NRGBA{R: 127, G: 127, B: 127, A: 255}
	compareRetainedFrame(t, r, device, retainedScene(0, clear), size, 1)
	compareRetainedFrame(t, r, device, retainedScene(37, clear), size, 1)
	if got := device.Last().Retained[0].UpdatedPixels; got != 80*37 {
		t.Fatalf("retained update touched %d pixels, want %d", got, 80*37)
	}
}

func TestRetainedLayerWrapsAround(t *testing.T) {
	device := cpuexec.NewDevice()
	r := gpu.NewRenderer(device)
	r.SetVerify(false)
	size := geom.Size{W: 96, H: 115}
	clear := color.NRGBA{R: 127, G: 127, B: 127, A: 255}
	for i := range 16 {
		compareRetainedFrame(t, r, device, retainedScene(float32(37*i), clear), size, 1)
	}
	if len(device.Last().Retained) != 1 {
		t.Fatalf("wrap did not retain the scroll layer")
	}
}

func TestRetainedLayerOpacityComposite(t *testing.T) {
	device := cpuexec.NewDevice()
	r := gpu.NewRenderer(device)
	r.SetVerify(false)
	size := geom.Size{W: 60, H: 60}
	l := &paint.List{Background: color.NRGBA{G: 81, A: 255}}
	for _, alpha := range []float32{0.35, 0.25, 0.45} {
		l.Reset()
		view := geom.R(3, 5, 42, 44)
		l.PushLayer(paint.PushLayer{ID: 12, Viewport: view, Opacity: alpha, Content: view})
		l.Fill(geom.R(4, 6, 42, 12), geom.Radii{}, color.NRGBA{R: 255, A: 200})
		l.Fill(geom.R(18, 9, 20, 14), geom.Radii{}, color.NRGBA{B: 255, A: 180})
		l.PopLayer()
		compareRetainedFrame(t, r, device, l, size, 1)
	}
	if len(device.Last().Retained) != 1 || device.Last().Retained[0].UpdatedPixels != 0 {
		t.Fatal("opacity-only changes must reuse the texture")
	}
}

func TestRetainedLayerResizeAndScaleRebuild(t *testing.T) {
	device := cpuexec.NewDevice()
	r := gpu.NewRenderer(device)
	r.SetVerify(false)
	clear := color.NRGBA{R: 127, G: 127, B: 127, A: 255}
	compareRetainedFrame(t, r, device, retainedScene(0, clear), geom.Size{W: 96, H: 115}, 1)
	compareRetainedFrame(t, r, device, retainedScene(37, clear), geom.Size{W: 100, H: 120}, 2)
	if got := device.Last().Retained[0].UpdatedPixels; got != 80*97*4 {
		t.Fatalf("rescale touched %d pixels, want %d", got, 80*97*4)
	}
}

type limitedRetainedDevice struct {
	*cpuexec.Device
}

func (limitedRetainedDevice) MaxRetainedBytes() int64 { return 64 << 10 }

func TestRetainedLayerBudgetDemotes(t *testing.T) {
	device := limitedRetainedDevice{cpuexec.NewDevice()}
	r := gpu.NewRenderer(device)
	r.SetVerify(false)
	size := geom.Size{W: 180, H: 130}
	bg := color.NRGBA{R: 127, G: 127, B: 127, A: 255}
	l := retainedScene(8, bg)
	second := retainedScene(24, bg)
	op := second.Ops[0].(paint.PushLayer)
	op.ID = 2
	op.Viewport = op.Viewport.Offset(90, 0)
	op.Offset.X += 90
	second.Ops[0] = op
	l.Ops = append(l.Ops, second.Ops...)
	compareRetainedFrame(t, r, device.Device, l, size, 1)
	if got := r.ResourceStats().RetainedDemotions; got != 1 {
		t.Fatalf("demotions = %d; want 1", got)
	}
	if got := len(device.Last().Retained); got != 1 {
		t.Fatalf("retained layers = %d; want 1", got)
	}
}

func TestRetainedLayerVerifyDetectsMissingDamage(t *testing.T) {
	device := cpuexec.NewDevice()
	r := gpu.NewRenderer(device)
	r.SetVerify(true)
	size := geom.Size{W: 96, H: 115}
	clear := color.NRGBA{R: 127, G: 127, B: 127, A: 255}
	l := retainedScene(0, clear)
	l.Ops = append(l.Ops[:len(l.Ops)-1], paint.Damage{}, paint.PopLayer{})
	if err := r.Render(l, size, 1); err != nil {
		t.Fatal(err)
	}
	if err := r.Render(l, size, 1); err != nil {
		t.Fatal(err)
	}
	l.Ops[1] = paint.FillRect{Rect: geom.R(4, 0, 72, 5), Color: color.NRGBA{R: 255, A: 255}}
	if err := r.Render(l, size, 1); err == nil {
		t.Fatal("retained verification accepted a stale texture")
	}
	if err := r.Render(l, size, 1); err != nil {
		t.Fatalf("the failed verification must rebuild the retained texture: %v", err)
	}
}

func TestRetainedLayerOpacityRoundedToOpaqueUsesDirectBlending(t *testing.T) {
	device := cpuexec.NewDevice()
	r := gpu.NewRenderer(device)
	r.SetVerify(false)
	size := geom.Size{W: 64, H: 64}
	rect := geom.R(0, 0, 16, 16)
	l := &paint.List{Background: color.NRGBA{R: 127, G: 127, B: 127, A: 255}}
	l.PushLayer(paint.PushLayer{ID: 12, Viewport: rect, Opacity: 0.9995, Content: rect})
	for range 16 {
		l.Fill(rect, geom.Radii{}, color.NRGBA{A: 1})
	}
	l.PopLayer()
	compareRetainedFrame(t, r, device, l, size, 1)
}

func TestRetainedLayerBudgetPrefersPreviouslyComposited(t *testing.T) {
	device := limitedRetainedDevice{cpuexec.NewDevice()}
	r := gpu.NewRenderer(device)
	r.SetVerify(false)
	size := geom.Size{W: 180, H: 130}
	bg := color.NRGBA{R: 127, G: 127, B: 127, A: 255}
	right := retainedScene(0, bg)
	layer := right.Ops[0].(paint.PushLayer)
	layer.ID = 2
	layer.Viewport = layer.Viewport.Offset(90, 0)
	layer.Offset.X += 90
	right.Ops[0] = layer
	compareRetainedFrame(t, r, device.Device, right, size, 1)
	both := retainedScene(0, bg)
	both.Ops = append(both.Ops, right.Ops...)
	compareRetainedFrame(t, r, device.Device, both, size, 1)
	if got := device.Last().Retained; len(got) != 1 || got[0].ID != 2 || got[0].UpdatedPixels != 0 {
		t.Fatalf("resident layer should keep its texture; retained=%+v", got)
	}
}

func TestRetainedLayerDamage(t *testing.T) {
	retainedtest.LayerDamage(t, cpuexec.NewDevice())
}
