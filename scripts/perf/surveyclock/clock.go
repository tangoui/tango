// Package surveyclock supplies the elapsed wall clock used by the round-two probes.
package surveyclock

import "time"

var now = time.Now

func Now() time.Time { return now() }

func Since(start time.Time) time.Duration { return now().Sub(start) }
