//go:build darwin && !ios

package darwin

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/tangoui/tango/internal/platform"
)

type captureCMTime struct {
	Value int64
	Scale int32
	Flags uint32
	Epoch int64
}

var scCapture struct {
	once sync.Once
	err  error

	preflight, request func() bool
	copyMode           func(uint32) uintptr
	modePixelWidth     func(uintptr) int
	modePixelHeight    func(uintptr) int
	releaseCF          func(uintptr)
	setInterval        func(id, objc.SEL, captureCMTime)
	imageBuffer        func(uintptr) uintptr
	lock, unlock       func(uintptr, uint64) int32
	pixelWidth         func(uintptr) int
	pixelHeight        func(uintptr) int
	bytesPerRow        func(uintptr) int
	baseAddress        func(uintptr) unsafe.Pointer
	retainPixel        func(uintptr) uintptr
	releasePixel       func(uintptr)
}

var scOutputs sync.Map // ObjC output/delegate id -> *scFrames

func bindScreenCapture() error {
	scCapture.once.Do(func() {
		var l linker
		sc := l.open(frameworksDir + "ScreenCaptureKit.framework/ScreenCaptureKit")
		if sc == 0 {
			scCapture.err = fmt.Errorf("%w: ScreenCaptureKit requires macOS 12.3 or later", platform.ErrUnsupported)
			return
		}
		cg := l.open(frameworksDir + "CoreGraphics.framework/CoreGraphics")
		cm := l.open(frameworksDir + "CoreMedia.framework/CoreMedia")
		cv := l.open(frameworksDir + "CoreVideo.framework/CoreVideo")
		l.bind(&scCapture.preflight, cg, "CGPreflightScreenCaptureAccess")
		l.bind(&scCapture.request, cg, "CGRequestScreenCaptureAccess")
		l.bind(&scCapture.copyMode, cg, "CGDisplayCopyDisplayMode")
		l.bind(&scCapture.modePixelWidth, cg, "CGDisplayModeGetPixelWidth")
		l.bind(&scCapture.modePixelHeight, cg, "CGDisplayModeGetPixelHeight")
		l.bind(&scCapture.releaseCF, libCF, "CFRelease")
		l.bind(&scCapture.imageBuffer, cm, "CMSampleBufferGetImageBuffer")
		l.bind(&scCapture.lock, cv, "CVPixelBufferLockBaseAddress")
		l.bind(&scCapture.unlock, cv, "CVPixelBufferUnlockBaseAddress")
		l.bind(&scCapture.pixelWidth, cv, "CVPixelBufferGetWidth")
		l.bind(&scCapture.pixelHeight, cv, "CVPixelBufferGetHeight")
		l.bind(&scCapture.bytesPerRow, cv, "CVPixelBufferGetBytesPerRow")
		l.bind(&scCapture.baseAddress, cv, "CVPixelBufferGetBaseAddress")
		l.bind(&scCapture.retainPixel, cv, "CVPixelBufferRetain")
		l.bind(&scCapture.releasePixel, cv, "CVPixelBufferRelease")
		if len(l.failures) > 0 {
			scCapture.err = fmt.Errorf("%w: ScreenCaptureKit bindings: %v", platform.ErrUnsupported, l.failures)
			return
		}
		purego.RegisterFunc(&scCapture.setInterval, msgSendAddr)
		classDef("TangoScreenCaptureOutput", "NSObject", []string{"SCStreamOutput", "SCStreamDelegate"}, []objc.MethodDef{
			method("stream:didOutputSampleBuffer:ofType:", scReceiveFrame),
			method("stream:didStopWithError:", scStreamStopped),
		})
	})
	return scCapture.err
}

func (*backend) CheckPermission(p platform.Permission, done func(platform.PermissionStatus, error)) {
	if p != platform.PermScreenRecording {
		done(platform.StatusNotDetermined, platform.ErrUnsupported)
		return
	}
	if err := bindScreenCapture(); err != nil {
		done(platform.StatusNotDetermined, err)
		return
	}
	if scCapture.preflight() {
		done(platform.StatusGranted, nil)
		return
	}
	// TCC preflight reports a boolean. It does not expose prior decisions.
	done(platform.StatusNotDetermined, nil)
}

func (b *backend) RequestPermission(p platform.Permission, done func(platform.PermissionStatus, error)) {
	b.CheckPermission(p, func(status platform.PermissionStatus, err error) {
		if err != nil || status == platform.StatusGranted {
			done(status, err)
			return
		}
		if scCapture.request() {
			done(platform.StatusGranted, nil)
			return
		}
		done(platform.StatusDenied, nil)
	})
}

func (b *backend) PrepareScreenCapture(o platform.ScreenCaptureOptions) (platform.ScreenCapture, error) {
	if err := bindScreenCapture(); err != nil {
		return nil, err
	}
	if !scCapture.preflight() {
		return nil, platform.ErrPermissionDenied
	}
	d, err := platform.CaptureDisplay(b.Displays(), o.DisplayID)
	if err != nil {
		return nil, err
	}
	number, err := strconv.ParseUint(d.ID, 10, 32)
	if err != nil {
		return nil, platform.ErrDisplayChanged
	}
	target := uint32(number)
	return func(ctx context.Context, emit func(platform.ScreenFrame) error) (err error) {
		withPool(func() { err = scRun(ctx, target, d, o, emit) })
		return err
	}, nil
}

type scSample struct {
	pixel uintptr
	stamp time.Time
}

type scFrames struct {
	mu     sync.Mutex
	closed bool
	latest scSample
	ready  chan struct{}
	failed chan error
}

func scReceiveFrame(self id, _ objc.SEL, _ id, sample uintptr, _ int) {
	v, ok := scOutputs.Load(self)
	if !ok {
		return
	}
	f := v.(*scFrames)
	pixel := scCapture.imageBuffer(sample)
	if pixel == 0 {
		return // idle, blank, or stopped frame
	}
	stamp := time.Now()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return
	}
	if f.latest.pixel != 0 {
		scCapture.releasePixel(f.latest.pixel)
	}
	f.latest = scSample{scCapture.retainPixel(pixel), stamp}
	select {
	case f.ready <- struct{}{}:
	default:
	}
}

func scStreamStopped(self id, _ objc.SEL, _ id, failure id) {
	if v, ok := scOutputs.Load(self); ok {
		select {
		case v.(*scFrames).failed <- scError(failure):
		default:
		}
	}
}

func (f *scFrames) take() scSample {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.latest
	f.latest = scSample{}
	return s
}

func (f *scFrames) close(output id) {
	scOutputs.Delete(output)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	if f.latest.pixel != 0 {
		scCapture.releasePixel(f.latest.pixel)
		f.latest = scSample{}
	}
}

func scError(failure id) error {
	code := sendInt(failure, "code")
	return fmt.Errorf("ScreenCaptureKit (%d): %s: %w", code,
		goString(send(failure, "localizedDescription")), scFailureKind(code))
}

func scFailureKind(code int) error {
	switch code {
	case -3801, -3803:
		return platform.ErrPermissionDenied
	case -3817:
		return platform.ErrCanceled
	case -3814, -3815, -3821:
		return platform.ErrDisplayChanged
	default:
		return platform.ErrNotAvailable
	}
}

func scMode(display uint32) (width, height int) {
	if m := scCapture.copyMode(display); m != 0 {
		width, height = scCapture.modePixelWidth(m), scCapture.modePixelHeight(m)
		scCapture.releaseCF(m)
	}
	return
}

func scFilter(ctx context.Context, display uint32, excludeOwn bool) (id, error) {
	type result struct {
		filter id
		err    error
	}
	// Unbuffered transfer lets the callback release the filter when canceled.
	ch := make(chan result)
	block := objc.NewBlock(func(_ objc.Block, content, failure id) {
		var r result
		if failure != 0 {
			r.err = scError(failure)
		} else {
			r.filter, r.err = scCreateFilter(content, display, excludeOwn)
		}
		select {
		case ch <- r:
		case <-ctx.Done():
			release(r.filter)
		}
	})
	defer block.Release()
	send(class("SCShareableContent"), "getShareableContentWithCompletionHandler:", uintptr(block))
	select {
	case r := <-ch:
		return r.filter, r.err
	case <-ctx.Done():
		return 0, context.Cause(ctx)
	}
}

func scCreateFilter(content id, display uint32, excludeOwn bool) (id, error) {
	for _, d := range arrayItems(send(content, "displays")) {
		if uint32(sendInt(d, "displayID")) != display {
			continue
		}
		empty := send(class("NSArray"), "array")
		filter := send(class("SCContentFilter"), "alloc")
		var excluded id
		if excludeOwn {
			for _, app := range arrayItems(send(content, "applications")) {
				if sendInt(app, "processID") == os.Getpid() {
					excluded = send(class("NSArray"), "arrayWithObject:", uintptr(app))
					break
				}
			}
		}
		if excluded != 0 {
			filter = send(filter, "initWithDisplay:excludingApplications:exceptingWindows:", uintptr(d), uintptr(excluded), uintptr(empty))
		} else {
			filter = send(filter, "initWithDisplay:excludingWindows:", uintptr(d), uintptr(empty))
		}
		if filter == 0 {
			return 0, platform.ErrNotAvailable
		}
		return filter, nil
	}
	return 0, platform.ErrDisplayChanged
}

func scCompletion(stream id, selector string) <-chan error {
	c := make(chan error, 1)
	block := objc.NewBlock(func(_ objc.Block, failure id) {
		var err error
		if failure != 0 {
			err = scError(failure)
		}
		c <- err
	})
	defer block.Release()
	send(stream, selector, uintptr(block))
	return c
}

func scRun(ctx context.Context, display uint32, d platform.Display, o platform.ScreenCaptureOptions, emit func(platform.ScreenFrame) error) error {
	width, height := scMode(display)
	if width == 0 || height == 0 {
		return platform.ErrDisplayChanged
	}
	filter, err := scFilter(ctx, display, o.ExcludeOwn)
	if err != nil {
		return err
	}
	defer release(filter)

	config := alloc("SCStreamConfiguration")
	defer release(config)
	send(config, "setWidth:", uintptr(width))
	send(config, "setHeight:", uintptr(height))
	send(config, "setPixelFormat:", 0x42475241) // kCVPixelFormatType_32BGRA
	send(config, "setQueueDepth:", 3)
	var cursor uintptr
	if o.IncludeCursor {
		cursor = 1
	}
	send(config, "setShowsCursor:", cursor)
	scCapture.setInterval(config, sel("setMinimumFrameInterval:"), captureCMTime{int64(o.Interval), 1_000_000_000, 1, 0})

	output := alloc("TangoScreenCaptureOutput")
	defer release(output)
	frames := &scFrames{ready: make(chan struct{}, 1), failed: make(chan error, 1)}
	scOutputs.Store(output, frames)
	defer frames.close(output)
	stream := send(send(class("SCStream"), "alloc"), "initWithFilter:configuration:delegate:", uintptr(filter), uintptr(config), uintptr(output))
	if stream == 0 {
		return platform.ErrNotAvailable
	}
	defer release(stream)
	var failure id
	if !sendBool(stream, "addStreamOutput:type:sampleHandlerQueue:error:", uintptr(output), 0, 0, uintptr(unsafe.Pointer(&failure))) {
		return scError(failure)
	}
	defer send(stream, "removeStreamOutput:type:error:", uintptr(output), 0, 0)

	started := scCompletion(stream, "startCaptureWithCompletionHandler:")
	select {
	case err := <-started:
		if err != nil {
			return err
		}
	case <-ctx.Done():
		// Queue a stop even if cancellation races the start completion.
		<-scCompletion(stream, "stopCaptureWithCompletionHandler:")
		return context.Cause(ctx)
	}
	defer func() { <-scCompletion(stream, "stopCaptureWithCompletionHandler:") }()

	check := time.NewTicker(500 * time.Millisecond)
	defer check.Stop()
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case err := <-frames.failed:
			if w, h := scMode(display); w != width || h != height {
				return platform.ErrDisplayChanged
			}
			return err
		case <-check.C:
			if w, h := scMode(display); w != width || h != height {
				return platform.ErrDisplayChanged
			}
		case <-frames.ready:
			s := frames.take()
			if s.pixel == 0 {
				continue
			}
			if err := scEmit(s, width, height, d.Scale, emit); err != nil {
				return err
			}
		}
	}
}

func scEmit(s scSample, width, height int, scale float64, emit func(platform.ScreenFrame) error) error {
	defer scCapture.releasePixel(s.pixel)
	if scCapture.lock(s.pixel, 1) != 0 { // kCVPixelBufferLock_ReadOnly
		return platform.ErrNotAvailable
	}
	defer scCapture.unlock(s.pixel, 1)
	if scCapture.pixelWidth(s.pixel) != width || scCapture.pixelHeight(s.pixel) != height {
		return platform.ErrDisplayChanged
	}
	stride := scCapture.bytesPerRow(s.pixel)
	base := scCapture.baseAddress(s.pixel)
	if base == nil || stride < width*4 {
		return platform.ErrNotAvailable
	}
	return emit(platform.ScreenFrame{
		Pixels: unsafe.Slice((*byte)(base), stride*height), Width: width, Height: height,
		Stride: stride, Scale: scale, Timestamp: s.stamp,
	})
}
