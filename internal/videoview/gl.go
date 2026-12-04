package videoview

import (
	"image"
	"sync"
	"sync/atomic"
	"unsafe"
)

// GLContext describes the device's current GL context. The native
// display (when available) is borrowed for the lifetime of the session.
type GLContext struct {
	Proc                       func(string) uintptr
	Renderer                   string
	X11Display, WaylandDisplay unsafe.Pointer
}

// GLTarget is a device-owned RGBA8 framebuffer. Row zero is the
// top of the image, as for other textures sampled by Tango.
type GLTarget struct {
	FBO  uint32
	Size image.Point
}

// GLSession runs on the device's GL thread with its context current.
// Draw maintains the target's contents. A new or resized target starts black.
// Close releases the source's GL
// resources before the device destroys the context. Methods may not call back
// into the device.
type GLSession interface {
	Draw(target GLTarget, resized bool) error
	Close()
}

type GLFactory func(GLContext) (GLSession, error)

var glSources sync.Map
var nextExternal atomic.Uintptr

// RegisterGL returns a handle for paint.ExternalTexture. A source
// belongs to one device at a time. Unregister after closing that device and
// before destroying any underlying player.
func RegisterGL(open func(GLContext) (GLSession, error)) (uintptr, func()) {
	handle := nextExternal.Add(1)
	glSources.Store(handle, GLFactory(open))
	return handle, func() { glSources.Delete(handle) }
}

func GLSource(handle uintptr) GLFactory {
	if value, ok := glSources.Load(handle); ok {
		return value.(GLFactory)
	}
	return nil
}
