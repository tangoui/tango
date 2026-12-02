package tango

import (
	"github.com/tangoui/tango/internal/corehook"
	"github.com/tangoui/tango/internal/platform"
)

// EmbedWebView creates a child WebView on the main thread. The view starts
// hidden until PlaceEmbeddedWebView gives it a nonempty viewport. Direct
// embedding through a dev-host proxy returns ErrUnsupported.
func (s *Surface) EmbedWebView(opts SurfaceOptions) (*Surface, error) {
	if _, proxy := s.ns.(corehook.ProxyWebViewParent); proxy {
		return nil, ErrUnsupported
	}
	view, _, err := s.embedWebView(opts, "")
	return view, err
}

// PlaceEmbeddedWebView places a direct child WebView in logical client
// coordinates, using an empty rectangle to hide it. Call on the main thread.
func (s *Surface) PlaceEmbeddedWebView(x, y, width, height float64) error {
	if !s.app.isMain() {
		return errEmbedNotMain
	}
	if s.closed.Load() {
		return ErrSurfaceClosed
	}
	view, ok := s.ns.(platform.EmbeddedWebView)
	if !ok || s.embedIn.Load() == nil || s.embedCanvas != nil || s.proxyEmbed {
		return ErrUnsupported
	}
	rect := platform.RectF{X: x, Y: y, W: width, H: height}
	placement := platform.WebPlacement{Frame: rect, Clip: rect}
	view.SetPlacement(placement)
	s.commitWebPlacement(placement)
	return nil
}

// ReparentWebView moves a directly embedded WebView to another native
// window in the same app. The view, document, and bridge keep their identity.
// Closing the new parent destroys the moved view. Child windows the view
// previously opened remain associated with its old parent.
// Placement remains relative to the new parent's content area. Call on the
// main thread. Attached canvases and dev-host proxy views are unsupported.
func (s *Surface) ReparentWebView(parent *Surface) error {
	if !s.app.isMain() {
		return errEmbedNotMain
	}
	if s.closed.Load() || (parent != nil && parent.closed.Load()) {
		return ErrSurfaceClosed
	}
	owner := s.embedIn.Load()
	if parent == nil || parent.app != s.app || parent.embedIn.Load() != nil ||
		owner == nil || s.embedCanvas != nil || s.proxyEmbed {
		return ErrUnsupported
	}
	if owner == parent {
		return nil
	}
	native, ok := s.ns.(platform.WebViewReparenter)
	if !ok {
		return ErrUnsupported
	}
	if err := native.ReparentWebView(parent.id); err != nil {
		return err
	}
	s.embedIn.Store(parent)
	s.web.layoutID++
	return nil
}
