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
