// Package screencap captures a desktop display as a single BGRA image or
// a stream of frames. Experimental. Use package permission with permission.ScreenRecording
// to check or request access and package screen to list displays.
package screencap

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/internal/corehook"
	"github.com/tangoui/tango/internal/platform"
	"github.com/tangoui/tango/sys/internal/capcall"
)

var (
	ErrUnsupported      = platform.ErrUnsupported
	ErrPermissionDenied = platform.ErrPermissionDenied
	ErrDisplayChanged   = platform.ErrDisplayChanged
	ErrInvalidOptions   = errors.New("tango: invalid screen capture options")
)

// Options selects the source and the appearance of its frames.
type Options struct {
	// DisplayID comes from screen.All. Empty selects the primary display,
	// or lets the compositor's picker choose a display on Wayland.
	DisplayID string
	// Region is relative to the selected display's top-left, in logical
	// pixels. It is clipped to the display. The zero rectangle means full.
	Region image.Rectangle
	// MaxFPS caps frame delivery. Zero defaults to 30.
	MaxFPS int
	// IncludeCursor captures the system pointer when true.
	IncludeCursor bool
	// ExcludeOwnWindows excludes windows belonging to the current process.
	// A backend that cannot honor this option returns ErrUnsupported.
	ExcludeOwnWindows bool
}

// Frame is a top-down BGRA8 image. Width, Height and Stride are in
// physical pixels and bytes respectively. Scale is physical pixels per
// logical pixel. Timestamp includes a monotonic clock reading.
type Frame struct {
	BGRA          []byte
	Width, Height int
	Stride        int
	Scale         float64
	Timestamp     time.Time
}

// Snapshot captures one frame. The caller owns the returned buffer. Call
// from a goroutine while the app is running.
func Snapshot(ctx context.Context, a *tango.App, opts Options) (Frame, error) {
	var frame Frame
	err := Record(ctx, a, opts, func(f Frame) error {
		frame = f
		return errSnapshot
	})
	if errors.Is(err, errSnapshot) {
		return frame, nil
	}
	return Frame{}, err
}

var errSnapshot = errors.New("tango: snapshot complete")

// Record captures frames until ctx is canceled, emit returns an error, or
// the source fails. It returns after releasing native resources. Call from
// a goroutine while the app is running. The callback runs serially on the
// capture goroutine. Copy BGRA if its pixels must outlive the callback.
func Record(ctx context.Context, a *tango.App, opts Options, emit func(Frame) error) error {
	p, err := capcall.Backend[platform.ScreenCapturer](a)
	if err != nil {
		return err
	}
	o, err := normalize(opts)
	if err != nil {
		return err
	}
	if emit == nil {
		return fmt.Errorf("%w: nil frame callback", ErrInvalidOptions)
	}
	if err := context.Cause(ctx); err != nil {
		return err
	}
	run, err := capcall.Sync(a, func() (platform.ScreenCapture, error) {
		return p.PrepareScreenCapture(o)
	})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go func() {
		select {
		case <-corehook.AppDone(a):
			cancel(tango.ErrNotRunning)
		case <-ctx.Done():
		}
	}()
	var frame Frame
	return run(ctx, func(src platform.ScreenFrame) error {
		if err := context.Cause(ctx); err != nil {
			return err
		}
		if err := frame.copyFrom(src, opts.Region); err != nil {
			return err
		}
		return emit(frame)
	})
}

func normalize(opts Options) (platform.ScreenCaptureOptions, error) {
	if opts.Region != (image.Rectangle{}) && opts.Region.Empty() {
		return platform.ScreenCaptureOptions{}, fmt.Errorf("%w: empty region", ErrInvalidOptions)
	}
	fps := opts.MaxFPS
	if fps == 0 {
		fps = 30
	}
	if fps < 0 || fps > int(time.Second) {
		return platform.ScreenCaptureOptions{}, fmt.Errorf("%w: invalid frame rate %d", ErrInvalidOptions, fps)
	}
	return platform.ScreenCaptureOptions{
		DisplayID: opts.DisplayID, Interval: time.Second / time.Duration(fps),
		IncludeCursor: opts.IncludeCursor, ExcludeOwn: opts.ExcludeOwnWindows,
	}, nil
}

func (f *Frame) copyFrom(src platform.ScreenFrame, region image.Rectangle) error {
	if src.Width <= 0 || src.Height <= 0 || src.Stride <= 0 || src.Width > src.Stride/4 ||
		src.Width*4 > len(src.Pixels) || src.Height-1 > (len(src.Pixels)-src.Width*4)/src.Stride ||
		src.Format > platform.ScreenRGBX || !(src.Scale > 0) || math.IsInf(src.Scale, 0) {
		return ErrDisplayChanged
	}
	px := image.Rect(0, 0, src.Width, src.Height)
	if region != (image.Rectangle{}) {
		edge := func(x, limit int) int {
			return int(max(0, min(math.Round(float64(x)*src.Scale), float64(limit))))
		}
		px.Min = image.Pt(edge(region.Min.X, src.Width), edge(region.Min.Y, src.Height))
		px.Max = image.Pt(edge(region.Max.X, src.Width), edge(region.Max.Y, src.Height))
		if px.Empty() {
			return fmt.Errorf("%w: region does not intersect display", ErrInvalidOptions)
		}
	}
	f.Width, f.Height, f.Stride = px.Dx(), px.Dy(), px.Dx()*4
	f.Scale, f.Timestamp = src.Scale, src.Timestamp
	size := f.Stride * f.Height
	if cap(f.BGRA) < size {
		f.BGRA = make([]byte, size)
	}
	f.BGRA = f.BGRA[:size]
	if f.Stride == src.Stride && src.Format == platform.ScreenBGRA {
		copy(f.BGRA, src.Pixels[px.Min.Y*src.Stride:])
		return nil
	}
	for y := range f.Height {
		offset := (px.Min.Y+y)*src.Stride + px.Min.X*4
		out := f.BGRA[y*f.Stride : (y+1)*f.Stride]
		in := src.Pixels[offset : offset+f.Stride]
		switch src.Format {
		case platform.ScreenBGRA:
			copy(out, in)
		case platform.ScreenBGRX:
			copy(out, in)
			for i := 3; i < len(out); i += 4 {
				out[i] = 255
			}
		case platform.ScreenRGBA, platform.ScreenRGBX:
			for i := 0; i < len(out); i += 4 {
				out[i], out[i+1], out[i+2], out[i+3] = in[i+2], in[i+1], in[i], in[i+3]
				if src.Format == platform.ScreenRGBX {
					out[i+3] = 255
				}
			}
		}
	}
	return nil
}
