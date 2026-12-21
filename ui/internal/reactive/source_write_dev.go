//go:build tango_dev

package reactive

import "sync/atomic"

var sourceWrites atomic.Uint64

func recordSourceWrite() { sourceWrites.Add(1) }

// SourceWriteCount reports the number of published source versions for
// development diagnostics, including writes to sources without readers.
func SourceWriteCount() uint64 { return sourceWrites.Load() }
