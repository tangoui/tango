//go:build darwin && !ios

package uihost

// InvalidateVideo lets the macOS canvas recognize a video-only request.
// Threaded windows use their existing frame clock.
func (w *window) InvalidateVideo() {
	if w.startup == nil {
		if cv, ok := w.cv.(interface{ InvalidateVideo() }); ok {
			cv.InvalidateVideo()
			return
		}
	}
	w.Invalidate()
}
