//go:build darwin && !ios && arm64

package main

import (
	"image"
	"runtime"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/internal/render/quartz"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
)

type quartzGalleryWindow struct {
	hintWin
	present func(image.Point, float32) error
}

func (w *quartzGalleryWindow) Scale() float32 { return 2 }
func (w *quartzGalleryWindow) Present(*image.RGBA) error {
	return w.present(image.Pt(2880, 1800), w.Scale())
}

func TestQuartzPureTranslationGallery(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lib, err := purego.Dlopen("/System/Library/Frameworks/QuartzCore.framework/QuartzCore", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(lib)
	for _, p := range gallery.Pages() {
		if p.Name != "Carousel" && p.Name != "TableBasic" {
			continue
		}
		t.Run(p.Name, func(t *testing.T) {
			root := objc.ID(objc.GetClass("CALayer")).Send(objc.RegisterName("new"))
			if root == 0 {
				t.Fatal("no CALayer")
			}
			defer root.Send(objc.RegisterName("release"))
			renderer, present, err := quartz.NewPresenter(uintptr(root))
			if err != nil {
				t.Fatal(err)
			}
			defer renderer.(interface{ Close() error }).Close()
			metrics := renderer.(interface{ FrameMetrics() (time.Duration, bool) })
			dash, ov = newDash(), newOverlayState()
			now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
			r := ui.NewRunner(func(c *ui.Context) { p.Render(c) }, ui.RunnerOptions{Renderer: renderer, NoAnimations: true, Clock: func() time.Time { return now }})
			defer r.Close()
			r.Attach(&quartzGalleryWindow{hintWin{size: geom.Size{W: 1440, H: 900}}, present})
			for range 3 {
				if err := r.Frame(); err != nil {
					t.Fatal(err)
				}
				metrics.FrameMetrics()
			}
			full := 0
			for i := range 40 {
				dy := float32(120)
				if i >= 20 {
					dy = -dy
				}
				r.HandleEvent(input.Scroll{Pos: geom.Pt(720, 450), DY: dy})
				if err := r.Frame(); err != nil {
					t.Fatal(err)
				}
				if _, fallback := metrics.FrameMetrics(); fallback {
					full++
				}
			}
			if full != 0 {
				t.Fatalf("%d of 40 frames used a full-window bitmap", full)
			}
		})
	}
}
