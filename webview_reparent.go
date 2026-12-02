package tango

import "github.com/tangoui/tango/internal/platform"

// ReparentWebView moves a directly embedded WebView to another native
// window in the same app. The view, document, and bridge keep their identity.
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
