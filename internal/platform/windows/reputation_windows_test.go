//go:build windows && (amd64 || arm64)

package windows

import (
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/tangoui/tango/internal/platform"
)

type reputationTestHost struct {
	shortcutTestHost
	ready bool
}

func (h *reputationTestHost) OnSurfaceEvent(_ platform.SurfaceID, ev platform.SurfaceEvent) {
	if ev.Kind == platform.SurfaceLoaded {
		h.ready = true
	}
}

// TestReputationCheckingSetting creates a real WebView2 surface and reads
// IsReputationCheckingRequired back from its settings: on by default,
// off with AppOptions.DisableReputationChecking.
func TestReputationCheckingSetting(t *testing.T) {
	for _, disable := range []bool{false, true} {
		got, ok := webViewReputationChecking(t, disable)
		if !ok {
			t.Skip("the WebView2 runtime has no ICoreWebView2Settings8")
		}
		if want := !disable; got != want {
			t.Errorf("DisableReputationChecking %v: IsReputationCheckingRequired = %v, want %v", disable, got, want)
		}
	}
}

func webViewReputationChecking(t *testing.T, disable bool) (required, ok bool) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Not t.TempDir: WebView2's browser process keeps the folder for a few
	// seconds after the last WebView closes.
	dataDir, err := os.MkdirTemp("", "tango-reputation-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for deadline := time.Now().Add(20 * time.Second); os.RemoveAll(dataDir) != nil && time.Now().Before(deadline); {
			time.Sleep(200 * time.Millisecond)
		}
	})
	t.Setenv("WEBVIEW2_USER_DATA_FOLDER", dataDir)

	previousBackend := theBackend
	defer func() { theBackend = previousBackend }()
	b := New().(*Backend)
	h := &reputationTestHost{}
	if err := b.Init(h, platform.AppOptions{Name: "Reputation checking test", DisableReputationChecking: disable}); err != nil {
		t.Fatal(err)
	}
	defer procDestroyWindow.Call(b.appHwnd.Load())
	ns, err := b.NewSurface(1, platform.SurfaceOptions{Width: 200, Height: 120, URL: "about:blank"})
	if err != nil {
		if _, statErr := os.Stat(os.Getenv("ProgramFiles(x86)") + `\Microsoft\EdgeWebView\Application`); statErr != nil {
			t.Skipf("no WebView2 runtime: %v", err)
		}
		t.Fatal(err)
	}
	s := ns.(*surface)
	// terminate closes the surface, releases the shared environment and
	// waits briefly for the browser process, as when the app quits.
	defer b.terminate()
	for deadline := time.Now().Add(30 * time.Second); !h.ready; {
		if time.Now().After(deadline) {
			t.Fatalf("the WebView did not load (failed: %v)", s.failed)
		}
		b.Step(false)
		time.Sleep(time.Millisecond)
	}

	settings := comObject(s.webview, wvGetSettings)
	if settings == 0 {
		t.Fatal("ICoreWebView2::get_Settings returned nothing")
	}
	defer release(settings)
	s8 := queryInterface(settings, &iidICoreWebView2Settings8)
	if s8 == 0 {
		return false, false
	}
	defer release(s8)
	var value int32
	if hr := comCall(s8, set8GetIsReputationCheckingRequired, uintptr(unsafe.Pointer(&value))); failed(hr) {
		t.Fatalf("get_IsReputationCheckingRequired: HRESULT %#x", hr)
	}
	return value != 0, true
}
