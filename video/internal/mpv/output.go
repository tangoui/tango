package mpv

import (
	"image"
	"time"

	"github.com/tangoui/tango/ui/paint"
)

// Output publishes frames to one view. Reset drops frames from the old
// timeline. The output owns the render context, which precedes client teardown.
type Output interface {
	Picture(size image.Point, now time.Time, renderer any) Picture
	Stats() OutputStats
	Reset()
	Close()
}

type Picture struct {
	Handle              uintptr
	Size                image.Point
	Generation          uint64
	SubmittedGeneration func() uint64
	Lease               *paint.ExternalTextureLease
	Release             func()
	Next                time.Time
}

type OutputConfig struct {
	Invalidate func()
	Ready      func(error)
	Software   bool
}

type OutputStats struct {
	Evicted, Skipped uint64
	Path             string
	Err              error
}

func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
