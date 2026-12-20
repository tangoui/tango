package main

import (
	"testing"

	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/internal/render/gpu/cpuexec"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/paint"
)

type retainedDamageDevice struct {
	*cpuexec.Device
	submissions, pixels int
}

func (d *retainedDamageDevice) Execute(frame *gpu.Frame) error {
	d.submissions++
	if len(frame.Dirty) == 0 {
		d.pixels += frame.Size.X * frame.Size.Y
	}
	for _, rect := range frame.Dirty {
		d.pixels += rect.Dx() * rect.Dy()
	}
	return d.Device.Execute(frame)
}

func TestGalleryTableWrapRetainsTarget(t *testing.T) {
	page, ok := gallery.Find("TableWrap")
	if !ok {
		t.Fatal("TableWrap absent from gallery")
	}
	dash, ov = newDash(), newOverlayState()
	device := &retainedDamageDevice{Device: cpuexec.NewDevice()}
	renderer := gpu.NewRenderer(device)
	renderer.SetVerify(false)
	runner := ui.NewRunner(page.Render, ui.RunnerOptions{Renderer: renderer, NoAnimations: true})
	t.Cleanup(runner.Close)
	runner.Attach(&hintWin{size: geom.Size{W: 1440, H: 900}})
	for range 3 {
		if err := runner.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	layers := 0
	for _, op := range runner.List().Ops {
		if _, ok := op.(paint.PushLayer); ok {
			layers++
		}
	}
	if layers == 0 {
		t.Fatal("TableWrap did not exercise a retained layer")
	}
	device.submissions, device.pixels = 0, 0
	for i := range 4 {
		runner.HandleEvent(input.Scroll{Pos: geom.Pt(720, 450), DY: 120})
		if err := runner.Frame(); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			t.Logf("first wheel frame submitted %d pixels", device.pixels)
		}
	}
	t.Logf("%d Execute calls, %d top-level damage pixels", device.submissions, device.pixels)
	if device.submissions > 1 || device.pixels > 100_000 {
		t.Fatalf("wheel frames submitted %d calls and %d pixels, want at most one update under 100,000 pixels", device.submissions, device.pixels)
	}
}
