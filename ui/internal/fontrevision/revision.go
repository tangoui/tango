// Package fontrevision publishes changes to text's font registry to UI layout caches.
package fontrevision

import "sync/atomic"

var version atomic.Uint64

// Current is the revision of the font registry.
func Current() uint64 { return version.Load() }

// Advance publishes a change to the font registry.
func Advance() { version.Add(1) }
