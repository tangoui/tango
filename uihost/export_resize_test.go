package uihost

import (
	"testing"
	"time"
)

// SetResizeWait widens the resize wait for one test. Coarse Windows timers
// (about 15.6 ms) plus the race detector can otherwise outlast one refresh.
func SetResizeWait(t testing.TB, d time.Duration) {
	old := resizeWait
	resizeWait = d
	t.Cleanup(func() { resizeWait = old })
}
