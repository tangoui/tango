package tango

import (
	"github.com/tangoui/tango/internal/corehook"
	"github.com/tangoui/tango/internal/platform"
)

// Window moves for self-drawn title bars (ui.TitleBar in uihost windows):
// the page asks through corehook.StartWindowMove instead of the WebView
// frame shim's "move" message.

func init() {
	corehook.IsOverlaySurface = func(surface any) bool {
		return surface.(*Surface).kind == KindOverlay
	}
	corehook.WatchAppearance = func(surface any, fn func()) {
		s := surface.(*Surface)
		s.ext.onAppearance = append(s.ext.onAppearance, fn)
	}
	corehook.StartWindowMove = func(surface any) {
		s, ok := surface.(*Surface)
		if !ok {
			return
		}
		s.do(func(ns platform.Surface) {
			if d, ok := ns.(platform.Dragger); ok {
				d.StartMove()
			}
		})
	}
	corehook.ResizeEdges = func(surface any) bool {
		s, ok := surface.(*Surface)
		return ok && !s.closed.Load() && s.ext.edges
	}
	corehook.StartWindowResize = func(surface any, edge string) {
		if s, ok := surface.(*Surface); ok {
			s.startResize(edge)
		}
	}
}
