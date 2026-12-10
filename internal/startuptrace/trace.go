// Package startuptrace emits wall-clock startup spans when
// TANGO_STARTUP_TRACE=1. The end timestamp can be compared with the OS
// process creation time. Durations use Go's monotonic clock.
package startuptrace

import (
	"fmt"
	"os"
	"time"
)

// Enabled is fixed at process startup. Keep the disabled path free of clock
// reads, formatting, allocations and logging.
var Enabled = os.Getenv("TANGO_STARTUP_TRACE") == "1"

func Start() time.Time {
	if Enabled {
		return time.Now()
	}
	return time.Time{}
}

func End(start time.Time, stage string) {
	if Enabled {
		EndAt(start, time.Now(), stage, "")
	}
}

func EndAt(start, end time.Time, stage, detail string) {
	fmt.Fprintf(os.Stderr, "tango-startup stage=%s elapsed_ns=%d end_unix_ns=%d%s\n",
		stage, end.Sub(start).Nanoseconds(), end.UnixNano(), detail)
}
