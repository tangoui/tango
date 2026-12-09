package platform

import (
	"context"
	"errors"
	"time"
)

// ErrDisplayChanged means the capture target disappeared or changed modes.
var ErrDisplayChanged = errors.New("tango: capture display changed")

type ScreenCaptureOptions struct {
	DisplayID     string
	Interval      time.Duration
	IncludeCursor bool
	ExcludeOwn    bool
}

type ScreenPixelFormat uint8

const (
	ScreenBGRA ScreenPixelFormat = iota
	ScreenBGRX
	ScreenRGBA
	ScreenRGBX
)

// ScreenFrame is native 32-bit data borrowed until the callback returns.
type ScreenFrame struct {
	Pixels        []byte
	Width, Height int
	Stride        int
	Scale         float64
	Timestamp     time.Time
	Format        ScreenPixelFormat
}

// ScreenCapture blocks until cancellation, failure or an emit error. It
// invokes emit serially and releases its native resources before returning.
type ScreenCapture func(context.Context, func(ScreenFrame) error) error

// ScreenCapturer resolves main-thread state and returns a capture function
// that runs once on a caller goroutine. Prepare owns no per-stream resources.
type ScreenCapturer interface {
	PrepareScreenCapture(ScreenCaptureOptions) (ScreenCapture, error)
}

// CaptureDisplay selects an exact ID or the primary display.
func CaptureDisplay(displays []Display, id string) (Display, error) {
	if id == "" && len(displays) > 0 {
		for _, d := range displays {
			if d.Primary {
				return d, nil
			}
		}
		return displays[0], nil
	}
	for _, d := range displays {
		if id == d.ID {
			return d, nil
		}
	}
	return Display{}, ErrDisplayChanged
}
