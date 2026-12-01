//go:build windows && (amd64 || arm64)

package windows

import (
	"errors"
	"log"
	"time"
	"unsafe"

	win "golang.org/x/sys/windows"

	"github.com/tangoui/tango/internal/platform"
	"github.com/tangoui/tango/internal/platform/rolenames"
)

func webViewHRESULT(err error) uint32 {
	var result comError
	if errors.As(err, &result) {
		return result.hr
	}
	return 0
}

func (s *surface) webViewStartupFailed(err error) {
	if s.closed || s.b.terminated {
		return
	}
	hr := webViewHRESULT(err)
	if delay := webViewRetryDelay(hr, s.webRetries); delay > 0 {
		if s.webRetries == 0 {
			log.Printf("tango: surface %d: %v; retrying", s.id, err)
			s.webRetryDeadline = time.Now().Add(5 * time.Second)
		}
		if delay = min(delay, time.Until(s.webRetryDeadline)); delay > 0 {
			s.webRetries++
			time.AfterFunc(delay, func() { s.b.runDeferred(s.restartWebView) })
			return
		}
	}
	if s.embed != nil {
		s.fail(err)
		return
	}
	log.Printf("tango: surface %d: %v", s.id, err)
	s.b.runDeferred(func() {
		if s.closed || s.b.terminated {
			return
		}
		message := rolenames.Text("win.webviewStartError")
		if webViewStartupBusy(hr) {
			message = rolenames.Format("win.webviewBusy", s.b.opts.Name)
		}
		opts := platform.MessageOptions{
			Kind: platform.MessageError, Title: rolenames.Text("win.webviewStartTitle"),
			Message: message,
		}
		labels := []string{rolenames.Text("win.retry"), rolenames.Text("win.close")}
		index, shown, dialogErr := s.b.taskDialog(s.hwnd, opts, labels)
		if !shown {
			const mbRetryCancel, idRetry = 0x00000005, 4
			index, dialogErr = -1, nil
			if messageBox(s.hwnd, u16(message), u16(opts.Title), mbIconError|mbRetryCancel) == idRetry {
				index = 0
			}
		}
		if s.closed || s.b.terminated {
			return
		}
		if dialogErr == nil && index == 0 {
			s.webRetries = 0
			s.restartWebView()
			return
		}
		s.fail(err)
		// Let the host apply its normal quit-on-last-close policy.
		s.Close()
	})
}

func (s *surface) restartWebView() {
	b := s.b
	if s.closed || b.terminated {
		return
	}
	if b.env == 0 {
		if b.envErr != nil {
			b.envErr, b.envStarted = nil, false
		}
		if err := b.startEnvironment(); err != nil {
			s.webViewStartupFailed(err)
			return
		}
	}
	b.whenEnvironment(s.createWebView)
}

func (b *Backend) trackWebViewBrowser(webview uintptr) {
	var pid uint32
	if hr := comCall(webview, wvGetBrowserProcessID, uintptr(unsafe.Pointer(&pid))); failed(hr) || pid == 0 {
		return
	}
	for oldPID, handle := range b.webBrowsers {
		if result, _ := win.WaitForSingleObject(handle, 0); result == win.WAIT_OBJECT_0 {
			_ = win.CloseHandle(handle)
			delete(b.webBrowsers, oldPID)
		}
	}
	if _, tracked := b.webBrowsers[pid]; tracked {
		return
	}
	if handle, err := win.OpenProcess(win.SYNCHRONIZE, false, pid); err == nil {
		if b.webBrowsers == nil {
			b.webBrowsers = make(map[uint32]win.Handle)
		}
		b.webBrowsers[pid] = handle
	}
}

// Release all controllers and the shared environment before reporting
// Terminating, when the single-instance endpoint is closed. A browser shared
// with another host may outlive us, so the wait has one overall deadline.
func (b *Backend) closeWebViews() {
	for _, s := range b.surfaces {
		s.Close()
	}
	release(b.env)
	b.env, b.envWaiters = 0, nil
	deadline := time.Now().Add(2 * time.Second)
	for _, handle := range b.webBrowsers {
		if remaining := time.Until(deadline); remaining > 0 {
			_, _ = win.WaitForSingleObject(handle, uint32(remaining.Milliseconds()))
		}
		_ = win.CloseHandle(handle)
	}
	b.webBrowsers = nil
}
