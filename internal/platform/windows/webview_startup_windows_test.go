//go:build windows && (amd64 || arm64)

package windows

import (
	"errors"
	"runtime"
	"syscall"
	"testing"

	"github.com/tangoui/tango/internal/platform"
)

type webViewStartupTestHost struct {
	shortcutTestHost
	closed []platform.SurfaceID
}

func (h *webViewStartupTestHost) OnSurfaceEvent(id platform.SurfaceID, ev platform.SurfaceEvent) {
	if ev.Kind == platform.SurfaceClosed {
		h.closed = append(h.closed, id)
	}
}

func TestDismissWebViewStartupFailureClosesSurfaceWithoutQuitting(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Stub the modal OS call only. A successful call with no button ID
	// exercises the same dismissal path as closing the dialog.
	previousDialog := taskDialogAddr
	dialog := syscall.NewCallback(func(_, _, _, _ uintptr) uintptr { return 0 })
	taskDialogAddr = func() uintptr { return dialog }
	defer func() { taskDialogAddr = previousDialog }()

	previousBackend := theBackend
	defer func() { theBackend = previousBackend }()
	b := New().(*Backend)
	h := &webViewStartupTestHost{}
	if err := b.Init(h, platform.AppOptions{Name: "WebView startup test"}); err != nil {
		t.Fatal(err)
	}
	defer procDestroyWindow.Call(b.appHwnd.Load())
	s, err := b.newWindow(1, platform.SurfaceOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.finishSurface()

	s.webViewStartupFailed(errors.New("test WebView2 startup error"))
	b.drainDeferred()
	if !b.Step(false) {
		t.Error("dismissing the dialog quit the backend before the host could decide")
	}
	if len(h.closed) != 1 || h.closed[0] != 1 {
		t.Errorf("closed surfaces = %v, want [1]", h.closed)
	}
}
