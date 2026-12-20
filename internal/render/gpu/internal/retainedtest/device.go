package retainedtest

import (
	"image/color"
	"testing"

	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/internal/render/gpu/cpuexec"
	"github.com/tangoui/tango/internal/render/gpu/internal/gputest"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

type RetainedTestDevice interface {
	gpu.Device
	gpu.PixelReader
}

type budgetRetainedDevice struct {
	RetainedTestDevice
}

func (budgetRetainedDevice) MaxRetainedBytes() int64 { return 64 << 10 }

func RetainedLayers(t *testing.T, newDevice func(testing.TB) RetainedTestDevice) {
	t.Helper()
	clear := color.NRGBA{R: 127, G: 127, B: 127, A: 255}
	for _, scenario := range []string{"strip", "wrap", "opacity", "budget", "resize"} {
		t.Run(scenario, func(t *testing.T) {
			device := newDevice(t)
			r := gpu.NewRenderer(device)
			if !r.SupportsLayers() {
				t.Fatal("device has no retained-layer support")
			}
			if scenario == "budget" {
				r = gpu.NewRenderer(budgetRetainedDevice{device})
			}
			r.SetVerify(false)
			for frame := range 16 {
				size, scale := geom.Size{W: 180, H: 119}, float32(1)
				if scenario == "resize" && frame > 0 {
					size, scale = geom.Size{W: 185, H: 125}, 2
				}
				l := paint.List{Background: clear}
				offset := float32(37 * frame)
				if scenario == "opacity" {
					l.PushLayer(paint.PushLayer{ID: 1, Viewport: geom.R(0, 0, 52, 51), Opacity: 0.35 + 0.02*float32(frame)})
					l.Fill(geom.R(4, 6, 35, 21), geom.Radii{}, color.NRGBA{R: 240, A: 200})
					l.Fill(geom.R(21, 8, 26, 31), geom.Radii{}, color.NRGBA{B: 230, A: 160})
					l.PopLayer()
				} else {
					scroll := func(id uint64, x float32) {
						l.PushLayer(paint.PushLayer{ID: id, Viewport: geom.R(x, 0, 80, 97), Offset: geom.Pt(x, -offset), Opacity: 1, Clear: clear})
						for i := range 120 {
							l.Fill(geom.R(4, float32(8*i), 72, 5), geom.Radii{}, color.NRGBA{R: uint8(31 * i), G: uint8(111 * i), A: 127})
						}
						l.PopLayer()
					}
					scroll(1, 0)
					if scenario == "budget" {
						scroll(2, 90)
					}
				}

				if err := r.Render(&l, size, scale); err != nil {
					t.Fatal(err)
				}
				got, err := device.ReadPixels()
				if err != nil {
					t.Fatal(err)
				}
				var flat paint.List
				paint.FlattenLayers(&flat, &l, nil)
				oracle := cpuexec.NewDevice()
				if err := gpu.NewRenderer(oracle).Render(&flat, size, scale); err != nil {
					t.Fatal(err)
				}
				if diff := gputest.Compare(got, oracle.Target(), 1); diff.Over > 0 {
					t.Fatalf("frame %d: %d pixels over 1, max delta %d", frame, diff.Over, diff.MaxDiff)
				}
				if scenario == "budget" && r.ResourceStats().RetainedDemotions != 1 {
					t.Fatal("second layer exceeded the texture budget without being demoted")
				}
				if scenario != "wrap" && frame == 2 {
					break
				}
			}
		})
	}
}

type countedDevice struct {
	RetainedTestDevice
	gpu.Retainer
	calls, dirty, updated int
}

func (d *countedDevice) MaxRetainedBytes() int64 {
	return d.RetainedTestDevice.(gpu.RetainedLayerDevice).MaxRetainedBytes()
}

func (d *countedDevice) Execute(f *gpu.Frame) error {
	d.calls++
	if len(f.Dirty) == 0 {
		d.dirty += f.Size.X * f.Size.Y
	}
	for _, rect := range f.Dirty {
		d.dirty += rect.Dx() * rect.Dy()
	}
	for _, layer := range f.Retained {
		d.updated += layer.UpdatedPixels
	}
	return d.RetainedTestDevice.Execute(f)
}

// LayerDamage checks the same retained table viewport and target damage on
// each backend. The top-level damage hints are what Runner publishes.
func LayerDamage(t *testing.T, device RetainedTestDevice) {
	t.Helper()
	d := &countedDevice{RetainedTestDevice: device, Retainer: device.(gpu.Retainer)}
	r := gpu.NewRenderer(d)
	r.SetVerify(false)
	size := geom.Size{W: 288, H: 180}
	background := color.NRGBA{R: 120, G: 120, B: 120, A: 255}
	viewport := geom.R(16, 16, 96, 72)
	marker := geom.R(136, 12, 10, 9)
	for _, step := range []struct {
		name                   string
		y                      float32
		damage                 geom.Rect
		markerColor            uint8
		calls, pixels, updated int
	}{
		{"open", 0, geom.Rect{}, 0, 1, 288 * 180, 96 * 72},
		{"unchanged", 0, geom.Rect{}, 0, 0, 0, 0},
		{"outside viewport", 0, marker, 255, 1, 90, 0},
		{"scroll", 12, viewport, 255, 1, 96 * 72, 96 * 12},
		{"copy across fixed layer", 12, geom.Rect{}, 255, 1, 120 * 100, 0},
	} {
		t.Run(step.name, func(t *testing.T) {
			d.calls, d.dirty, d.updated = 0, 0, 0
			list := paint.List{Background: background}
			list.Add(paint.Damage{Rect: step.damage})
			if step.name == "copy across fixed layer" {
				list.Scroll(geom.R(0, 0, 120, 100), geom.Pt(5, 0))
			}
			list.PushLayer(paint.PushLayer{ID: 1, Viewport: viewport,
				Offset: geom.Pt(16, 16-step.y), Opacity: 1, Clear: background})
			for row := range 15 {
				list.Fill(geom.R(0, float32(row*12), 96, 10), geom.Radii{},
					color.NRGBA{R: uint8(15 * row), A: 255})
			}
			list.Add(paint.Damage{}) // Layer-local marker, separate from outer hints.
			list.PopLayer()
			list.Fill(marker, geom.Radii{}, color.NRGBA{B: step.markerColor, A: 255})
			if err := r.Render(&list, size, 1); err != nil {
				t.Fatal(err)
			}
			if d.calls != step.calls || d.dirty != step.pixels || d.updated != step.updated {
				t.Errorf("Execute=%d, target pixels=%d, updated layer pixels=%d, want %d/%d/%d",
					d.calls, d.dirty, d.updated, step.calls, step.pixels, step.updated)
			}
			got, err := device.ReadPixels()
			if err != nil {
				t.Fatal(err)
			}
			var flat paint.List
			paint.FlattenLayers(&flat, &list, nil)
			ref := cpuexec.NewDevice()
			if err := gpu.NewRenderer(ref).Render(&flat, size, 1); err != nil {
				t.Fatal(err)
			}
			if diff := gputest.Compare(got, ref.Target(), 1); diff.Over != 0 {
				t.Errorf("%d pixels differ from full redraw, max delta %d", diff.Over, diff.MaxDiff)
			}
		})
	}
}
