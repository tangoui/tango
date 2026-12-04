//go:build linux && !android

package linux

import (
	"testing"
	"time"

	"github.com/tangoui/tango/internal/platform"
)

func TestSurfaceSizeReadsBackResizeRequest(t *testing.T) {
	needGTK(t)
	var ns platform.Surface
	var err error
	onMain(func() {
		ns, err = gtkTest.b.NewSurface(9002, platform.SurfaceOptions{
			Title: "resize test", Width: 320, Height: 240, Resizable: true, Visible: true,
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { onMain(ns.Close) })

	s := ns.(*surface)
	// Xvfb without a window manager may map at the initial size without
	// sending ConfigureNotify. Verify the actual starting size directly.
	if !waitMain(5*time.Second, func() bool {
		w, h := s.nativeSize()
		return w == 320 && h == 240
	}) {
		t.Fatal("native window size did not reach 320x240")
	}

	var w, h int
	onMain(func() {
		s.SetSize(360, 260)
		s.SetSize(400, 300)
		w, h = s.Size()
	})
	if w != 400 || h != 300 {
		t.Errorf("Size after SetSize = %dx%d, want the latest request 400x300", w, h)
	}
	if !waitMain(5*time.Second, func() bool { return s.lastW == 400 && s.lastH == 300 }) {
		t.Fatal("resize request was never configured")
	}

	onMain(func() {
		s.SetSizeLimits(320, 240, 400, 300)
		s.SetSize(500, 350)
	})
	if !waitMain(5*time.Second, func() bool {
		w, h := s.Size()
		return w == 400 && h == 300
	}) {
		t.Fatal("Size did not return the actual dimensions after a constrained resize")
	}
}
