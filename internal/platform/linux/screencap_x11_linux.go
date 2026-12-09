//go:build linux && !android

package linux

import (
	"context"
	"fmt"
	"image"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tangoui/tango/internal/platform"
	"golang.org/x/sys/unix"
)

// The leading public fields of XImage, XShmSegmentInfo and XFixesCursorImage.
type captureXImage struct {
	width, height, xoffset, format int32
	data                           *byte
	byteOrder, bitmapUnit          int32
	bitmapBitOrder, bitmapPad      int32
	depth, stride, bitsPerPixel    int32
	red, green, blue               uintptr
}

type captureShmInfo struct {
	segment  uintptr
	id       int32
	addr     *byte
	readOnly int32
}

type captureCursor struct {
	x, y                      int16
	width, height, xhot, yhot uint16
	serial                    uintptr
	pixels                    *uintptr
}

var xCapture struct {
	once sync.Once
	err  error

	openDisplay func(*byte) ptr
	close       func(ptr) int32
	screen      func(ptr) int32
	root        func(ptr, int32) ptr
	visual      func(ptr, int32) ptr
	depth       func(ptr, int32) int32
	width       func(ptr, int32) int32
	height      func(ptr, int32) int32
	sync        func(ptr, int32) int32
	free        func(unsafe.Pointer) int32
	destroy     func(*captureXImage) int32
	initExt     func(ptr, string) *int32
	setError    func(ptr, int32, ptr) ptr
	shmQuery    func(ptr) int32
	shmCreate   func(ptr, ptr, uint32, int32, *byte, *captureShmInfo, uint32, uint32) *captureXImage
	shmAttach   func(ptr, *captureShmInfo) int32
	shmDetach   func(ptr, *captureShmInfo) int32
	shmGet      func(ptr, ptr, *captureXImage, int32, int32, uintptr) int32
	fixesQuery  func(ptr, *int32, *int32) int32
	cursor      func(ptr) *captureCursor
	errorCB     ptr
}

var xCaptureErrors sync.Map // dedicated Display* -> *bool, accessed on the capture thread

func bindXCapture() error {
	xCapture.once.Do(func() {
		x11, _, err := open("libX11.so.6")
		if err != nil {
			xCapture.err = fmt.Errorf("%w: %v", platform.ErrUnsupported, err)
			return
		}
		xext, _, err := open("libXext.so.6")
		if err != nil {
			xCapture.err = fmt.Errorf("%w: %v", platform.ErrUnsupported, err)
			return
		}
		var b binder
		b.req(&xCapture.openDisplay, "XOpenDisplay", x11)
		b.req(&xCapture.close, "XCloseDisplay", x11)
		b.req(&xCapture.screen, "XDefaultScreen", x11)
		b.req(&xCapture.root, "XRootWindow", x11)
		b.req(&xCapture.visual, "XDefaultVisual", x11)
		b.req(&xCapture.depth, "XDefaultDepth", x11)
		b.req(&xCapture.width, "XDisplayWidth", x11)
		b.req(&xCapture.height, "XDisplayHeight", x11)
		b.req(&xCapture.sync, "XSync", x11)
		b.req(&xCapture.free, "XFree", x11)
		b.req(&xCapture.destroy, "XDestroyImage", x11)
		b.req(&xCapture.initExt, "XInitExtension", x11)
		b.req(&xCapture.setError, "XESetError", x11)
		b.req(&xCapture.shmQuery, "XShmQueryExtension", xext)
		b.req(&xCapture.shmCreate, "XShmCreateImage", xext)
		b.req(&xCapture.shmAttach, "XShmAttach", xext)
		b.req(&xCapture.shmDetach, "XShmDetach", xext)
		b.req(&xCapture.shmGet, "XShmGetImage", xext)
		if len(b.missing) != 0 {
			xCapture.err = fmt.Errorf("%w: XShm symbols: %s", platform.ErrUnsupported, strings.Join(b.missing, ", "))
			return
		}
		if fixes, _, err := open("libXfixes.so.3"); err == nil {
			b.opt(&xCapture.fixesQuery, "XFixesQueryExtension", fixes)
			b.opt(&xCapture.cursor, "XFixesGetCursorImage", fixes)
		}
		// XESetError installs an error trap only on this X connection.
		// GDK retains its own Xlib error handling.
		xCapture.errorCB = purego.NewCallback(func(d, _, _ ptr, code *int32) int32 {
			if v, ok := xCaptureErrors.Load(d); ok {
				*v.(*bool) = true
			}
			*code = 0
			return 1
		})
	})
	return xCapture.err
}

func (b *backend) prepareXCapture(o platform.ScreenCaptureOptions) (platform.ScreenCapture, error) {
	if err := bindXCapture(); err != nil {
		return nil, err
	}
	d, err := platform.CaptureDisplay(b.Displays(), o.DisplayID)
	if err != nil {
		return nil, err
	}
	index, _, _ := strings.Cut(d.ID, ":")
	i, err := strconv.Atoi(index)
	if err != nil {
		return nil, platform.ErrDisplayChanged
	}
	m := ix.displayGetMonitor(ix.displayGetDefault(), int32(i))
	if m == 0 {
		return nil, platform.ErrDisplayChanged
	}
	var geo gdkRectangle
	ix.monitorGetGeometry(m, &geo)
	s := int(d.Scale)
	bounds := image.Rect(int(geo.X)*s, int(geo.Y)*s, int(geo.X+geo.Width)*s, int(geo.Y+geo.Height)*s)
	generation := b.captureGeneration.Load()
	return func(ctx context.Context, emit func(platform.ScreenFrame) error) error {
		return runXCapture(ctx, bounds, d.Scale, o, func() bool {
			return generation == b.captureGeneration.Load()
		}, emit)
	}, nil
}

func runXCapture(ctx context.Context, bounds image.Rectangle, scale float64, o platform.ScreenCaptureOptions, current func() bool, emit func(platform.ScreenFrame) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := xCapture.openDisplay(nil)
	if d == 0 {
		return platform.ErrPermissionDenied
	}
	defer xCapture.close(d)
	if xCapture.shmQuery(d) == 0 {
		return fmt.Errorf("%w: X server lacks MIT-SHM", platform.ErrUnsupported)
	}
	ext := xCapture.initExt(d, "MIT-SHM")
	if ext == nil {
		return platform.ErrUnsupported
	}
	var xerr bool
	xCaptureErrors.Store(d, &xerr)
	defer xCaptureErrors.Delete(d)
	xCapture.setError(d, *ext, xCapture.errorCB)
	if o.IncludeCursor {
		var event, errorBase int32
		if xCapture.cursor == nil || xCapture.fixesQuery == nil || xCapture.fixesQuery(d, &event, &errorBase) == 0 {
			return fmt.Errorf("%w: X cursor capture requires XFixes", platform.ErrUnsupported)
		}
	}

	screen := xCapture.screen(d)
	root := xCapture.root(d, screen)
	desktop := image.Rect(0, 0, int(xCapture.width(d, screen)), int(xCapture.height(d, screen)))
	if bounds.Empty() || !bounds.In(desktop) {
		return platform.ErrDisplayChanged
	}
	w, h := bounds.Dx(), bounds.Dy()
	info := &captureShmInfo{}
	var pin runtime.Pinner
	pin.Pin(info)
	defer pin.Unpin()
	ximg := xCapture.shmCreate(d, xCapture.visual(d, screen), uint32(xCapture.depth(d, screen)), 2, nil, info, uint32(w), uint32(h)) // ZPixmap
	if ximg == nil {
		return platform.ErrNotAvailable
	}
	defer func() {
		ximg.data = nil
		xCapture.destroy(ximg)
	}()
	stride := int(ximg.stride)
	if ximg.bitsPerPixel != 32 || ximg.byteOrder != 0 || stride/4 < w ||
		ximg.red != 0xff0000 || ximg.green != 0xff00 || ximg.blue != 0xff {
		return fmt.Errorf("%w: X11 visual is not BGRx", platform.ErrUnsupported)
	}
	shmid, err := unix.SysvShmGet(unix.IPC_PRIVATE, stride*h, unix.IPC_CREAT|0600)
	if err != nil {
		return fmt.Errorf("XShm allocation: %w", err)
	}
	removed := false
	defer func() {
		if !removed {
			unix.SysvShmCtl(shmid, unix.IPC_RMID, nil)
		}
	}()
	pixels, err := unix.SysvShmAttach(shmid, 0, 0)
	if err != nil {
		return fmt.Errorf("XShm map: %w", err)
	}
	defer unix.SysvShmDetach(pixels)
	info.id, info.addr = int32(shmid), &pixels[0]
	ximg.data = info.addr
	attached := xCapture.shmAttach(d, info)
	xCapture.sync(d, 0)
	if attached == 0 || xerr {
		return fmt.Errorf("%w: X server refused the MIT-SHM segment", platform.ErrUnsupported)
	}
	defer func() {
		xCapture.shmDetach(d, info)
		xCapture.sync(d, 0)
	}()
	_, err = unix.SysvShmCtl(shmid, unix.IPC_RMID, nil)
	removed = err == nil

	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-timer.C:
		}
		stamp := time.Now()
		if !current() || xCapture.shmGet(d, root, ximg, int32(bounds.Min.X), int32(bounds.Min.Y), ^uintptr(0)) == 0 || xerr {
			return platform.ErrDisplayChanged
		}
		if o.IncludeCursor {
			if cursor := xCapture.cursor(d); cursor != nil {
				compositeXCursor(pixels, stride, bounds, cursor)
				xCapture.free(unsafe.Pointer(cursor))
			}
		}
		if err := emit(platform.ScreenFrame{Pixels: pixels, Width: w, Height: h, Stride: stride, Scale: scale, Timestamp: stamp, Format: platform.ScreenBGRX}); err != nil {
			return err
		}
		timer.Reset(max(0, time.Until(stamp.Add(o.Interval))))
	}
}

func compositeXCursor(pixels []byte, stride int, bounds image.Rectangle, cursor *captureCursor) {
	x, y := int(cursor.x)-int(cursor.xhot), int(cursor.y)-int(cursor.yhot)
	w, h := int(cursor.width), int(cursor.height)
	if cursor.pixels == nil {
		return
	}
	source := unsafe.Slice(cursor.pixels, w*h)
	for py := max(y, bounds.Min.Y); py < min(y+h, bounds.Max.Y); py++ {
		for px := max(x, bounds.Min.X); px < min(x+w, bounds.Max.X); px++ {
			v := uint32(source[(py-y)*w+px-x])
			alpha := v >> 24
			i := (py-bounds.Min.Y)*stride + (px-bounds.Min.X)*4
			for c := range 3 {
				foreground := (v >> (8 * c)) & 255
				pixels[i+c] = byte(min(255, foreground+(uint32(pixels[i+c])*(255-alpha)+127)/255))
			}
		}
	}
}
