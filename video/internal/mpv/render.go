//go:build (darwin && !ios) || (linux && !android) || windows

package mpv

import (
	"time"
	"unsafe"
)

// mpv_render_param, terminated by a zero Type.
type renderParam struct {
	kind  int32
	value unsafe.Pointer
}

// The by-value query needs explicit padding so PureGo keeps the enum and
// pointer in separate eightbytes on amd64 System V.
type renderInfoParam struct {
	kind int32
	_    int32
	info *renderFrameInfo
}

const (
	renderAPIType  = 1
	renderGLInit   = 2
	renderGLFBO    = 3
	renderFlipY    = 4
	renderX11      = 8
	renderWayland  = 9
	renderNextInfo = 11
	renderBlock    = 12
	renderSkip     = 13
	renderNewFrame = 1
)

type glInitParams struct{ getProc, context uintptr }
type glFBOParams struct{ fbo, w, h, format int32 }
type renderFrameInfo struct {
	flags    uint64
	targetNS int64
}

func (a *library) frameTarget(handle, context uintptr) (time.Time, error) {
	var info renderFrameInfo
	if err := a.check("get next frame info", a.renderGetInfo(context, renderInfoParam{kind: renderNextInfo, info: &info})); err != nil {
		return time.Time{}, err
	}
	if info.targetNS <= 0 {
		return time.Time{}, nil
	}
	// NEXT_FRAME_INFO uses mpv's monotonic nanosecond clock.
	now := time.Now()
	return now.Add(time.Duration(info.targetNS - a.timeNS(handle))), nil
}

func nativeSymbolName(p *byte) string {
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}
