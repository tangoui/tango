//go:build darwin && !ios

package mpv

import (
	"fmt"
	"image"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/tangoui/tango/ui/paint"
)

const (
	glTextureRectangle = 0x84f5
	glRGBA             = 0x1908
	glBGRA             = 0x80e1
	glUInt8888Rev      = 0x8367
	glFramebuffer      = 0x8d40
	glColorAttachment0 = 0x8ce0
	glComplete         = 0x8cd5
	pixelBGRA          = 0x42475241
)

var gl struct {
	once sync.Once
	err  error
	lib  uintptr

	choose          func(*int32, *uintptr, *int32) int32
	destroyFormat   func(uintptr) int32
	create          func(uintptr, uintptr, *uintptr) int32
	setCurrent      func(uintptr) int32
	destroy         func(uintptr) int32
	bindSurface     func(uintptr, uint32, uint32, int32, int32, uint32, uint32, uintptr, uint32) int32
	genTexture      func(int32, *uint32)
	delTexture      func(int32, *uint32)
	bindTexture     func(uint32, uint32)
	genFramebuffer  func(int32, *uint32)
	delFramebuffer  func(int32, *uint32)
	bindFramebuffer func(uint32, uint32)
	attach          func(uint32, uint32, uint32, uint32, int32)
	check           func(uint32) uint32
	flush           func()
	fence           func(uint32, uint32) uintptr
	pollFence       func(uintptr, uint32, uint64) uint32
	deleteFence     func(uintptr)
	genQueries      func(int32, *uint32)
	deleteQueries   func(int32, *uint32)
	beginQuery      func(uint32, uint32)
	endQuery        func(uint32)
	queryResult     func(uint32, uint32, *uint64)
	queryAvailable  func(uint32, uint32, *uint32)

	createSurface func(uintptr) uintptr
	keys          [4]uintptr
}

func loadGL() error {
	gl.once.Do(func() {
		gl.err = bindGL()
	})
	return gl.err
}

func bindGL() error {
	var err error
	gl.lib, err = purego.Dlopen("/System/Library/Frameworks/OpenGL.framework/OpenGL", purego.RTLD_LOCAL|purego.RTLD_NOW)
	if err != nil {
		return err
	}
	if err := bindLibrary(gl.lib, []nativeSymbol{
		{"CGLChoosePixelFormat", &gl.choose},
		{"CGLDestroyPixelFormat", &gl.destroyFormat},
		{"CGLCreateContext", &gl.create},
		{"CGLSetCurrentContext", &gl.setCurrent},
		{"CGLDestroyContext", &gl.destroy},
		{"CGLTexImageIOSurface2D", &gl.bindSurface},
		{"glGenTextures", &gl.genTexture},
		{"glDeleteTextures", &gl.delTexture},
		{"glBindTexture", &gl.bindTexture},
		{"glGenFramebuffers", &gl.genFramebuffer},
		{"glDeleteFramebuffers", &gl.delFramebuffer},
		{"glBindFramebuffer", &gl.bindFramebuffer},
		{"glFramebufferTexture2D", &gl.attach},
		{"glCheckFramebufferStatus", &gl.check},
		{"glFlush", &gl.flush},
		{"glFenceSync", &gl.fence},
		{"glClientWaitSync", &gl.pollFence},
		{"glDeleteSync", &gl.deleteFence},
		{"glGenQueries", &gl.genQueries},
		{"glDeleteQueries", &gl.deleteQueries},
		{"glBeginQuery", &gl.beginQuery},
		{"glEndQuery", &gl.endQuery},
		{"glGetQueryObjectui64v", &gl.queryResult},
		{"glGetQueryObjectuiv", &gl.queryAvailable},
	}); err != nil {
		return err
	}
	lib, err := purego.Dlopen("/System/Library/Frameworks/IOSurface.framework/IOSurface", purego.RTLD_LOCAL|purego.RTLD_NOW)
	if err != nil {
		return err
	}
	if err := bindLibrary(lib, []nativeSymbol{
		{"IOSurfaceCreate", &gl.createSurface},
	}); err != nil {
		return err
	}
	for i, name := range []string{"kIOSurfaceWidth", "kIOSurfaceHeight", "kIOSurfaceBytesPerElement", "kIOSurfacePixelFormat"} {
		addr, err := purego.Dlsym(lib, name)
		if err != nil {
			return err
		}
		// Dlsym points to the exported variable, whose value is the CFString.
		gl.keys[i] = *(*uintptr)(*(*unsafe.Pointer)(unsafe.Pointer(&addr)))
	}
	return nil
}

func newGLContext() (uintptr, error) {
	const (
		accelerated = 73
		offline     = 96
		profile     = 99
		core32      = 0x3200
	)
	attrs := [...]int32{profile, core32, accelerated, offline, 0}
	var format, context uintptr
	var count int32
	if status := gl.choose(&attrs[0], &format, &count); status != 0 || format == 0 {
		return 0, fmt.Errorf("CGLChoosePixelFormat: %d (%d formats)", status, count)
	}
	defer gl.destroyFormat(format)
	if status := gl.create(format, 0, &context); status != 0 || context == 0 {
		return 0, fmt.Errorf("CGLCreateContext: %d", status)
	}
	if status := gl.setCurrent(context); status != 0 {
		gl.destroy(context)
		return 0, fmt.Errorf("CGLSetCurrentContext: %d", status)
	}
	return context, nil
}

type glSurface struct {
	id      uintptr
	texture uint32
	fbo     uint32
	readers int     // protected by Renderer.mu
	ready   bool    // protected by Renderer.mu
	fence   uintptr // owned by the GL thread
	size    image.Point
	lease   paint.ExternalTextureLease
}

func newGLSurface(ctx uintptr, w, h int) (glSurface, error) {
	sel := objc.RegisterName
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	number := objc.ID(objc.GetClass("NSNumber"))
	props := objc.ID(objc.GetClass("NSMutableDictionary")).Send(sel("dictionaryWithCapacity:"), uintptr(4))
	for i, value := range [4]uint32{uint32(w), uint32(h), 4, pixelBGRA} {
		props.Send(sel("setObject:forKey:"), number.Send(sel("numberWithUnsignedInt:"), value), gl.keys[i])
	}
	surface := glSurface{id: gl.createSurface(uintptr(props)), size: image.Pt(w, h)}
	if surface.id == 0 {
		return surface, fmt.Errorf("IOSurfaceCreate: %dx%d", w, h)
	}
	gl.genTexture(1, &surface.texture)
	gl.bindTexture(glTextureRectangle, surface.texture)
	status := gl.bindSurface(ctx, glTextureRectangle, glRGBA, int32(w), int32(h), glBGRA, glUInt8888Rev, surface.id, 0)
	gl.bindTexture(glTextureRectangle, 0)
	if status != 0 {
		surface.deleteGL()
		surface.release()
		return glSurface{}, fmt.Errorf("CGLTexImageIOSurface2D: %d", status)
	}
	gl.genFramebuffer(1, &surface.fbo)
	gl.bindFramebuffer(glFramebuffer, surface.fbo)
	gl.attach(glFramebuffer, glColorAttachment0, glTextureRectangle, surface.texture, 0)
	complete := gl.check(glFramebuffer)
	gl.bindFramebuffer(glFramebuffer, 0)
	if complete != glComplete {
		surface.deleteGL()
		surface.release()
		return glSurface{}, fmt.Errorf("glCheckFramebufferStatus: %#x", complete)
	}
	return surface, nil
}

func (s *glSurface) deleteGL() {
	s.deleteFence()
	if s.fbo != 0 {
		gl.delFramebuffer(1, &s.fbo)
	}
	if s.texture != 0 {
		gl.delTexture(1, &s.texture)
	}
}

func (s *glSurface) deleteFence() {
	if s.fence != 0 {
		gl.deleteFence(s.fence)
		s.fence = 0
	}
}

func (s *glSurface) release() {
	if s.id != 0 {
		objc.ID(s.id).Send(objc.RegisterName("release"))
	}
}
