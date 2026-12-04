//go:build linux && !android

package mpv

import (
	"errors"
	"image"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tangoui/tango/internal/videoview"
)

type linuxOutput struct {
	client     *client
	cfg        OutputConfig
	handle     uintptr
	unregister func()
	closed     atomic.Bool
	changed    atomic.Uint64
	sequence   atomic.Uint64
	epoch      atomic.Uint64
	failure    atomic.Pointer[error]
}

func NewOutput(p Client, cfg OutputConfig) (Output, error) {
	client, ok := p.(*client)
	if !ok {
		return nil, errors.New("mpv: render output requires a native player")
	}
	r := &linuxOutput{client: client, cfg: cfg}
	r.handle, r.unregister = videoview.RegisterGL(r.open)
	return r, nil
}

func (r *linuxOutput) Picture(size image.Point, _ time.Time, renderer any) Picture {
	if r.closed.Load() || r.failure.Load() != nil {
		return Picture{}
	}
	gpu, ok := renderer.(interface{ VideoGL() bool })
	if !ok || !gpu.VideoGL() {
		r.fail(errors.New("mpv: video requires a GtkGLArea OpenGL renderer"))
		return Picture{}
	}
	return Picture{Handle: r.handle, Size: size, Generation: r.changed.Load(), SubmittedGeneration: r.sequence.Load}
}

func (r *linuxOutput) Reset() {
	r.epoch.Add(1)
	r.changed.Add(1)
}

func (r *linuxOutput) Stats() OutputStats {
	stats := OutputStats{Path: "opengl-gtk"}
	if failure := r.failure.Load(); failure != nil {
		stats.Err = *failure
	}
	return stats
}

func (r *linuxOutput) fail(err error) {
	if r.failure.CompareAndSwap(nil, &err) {
		r.cfg.Ready(err)
		r.cfg.Invalidate()
	}
}

func (r *linuxOutput) Close() {
	if r.closed.CompareAndSwap(false, true) {
		r.unregister()
		r.cfg.Invalidate()
	}
}

var linuxSessions sync.Map
var nextLinuxSession atomic.Uintptr
var linuxCallbacks = sync.OnceValues(func() (uintptr, uintptr) {
	proc := purego.NewCallback(func(id uintptr, name *byte) uintptr {
		if s, ok := linuxSessions.Load(id); ok {
			return s.(*linuxSession).proc(nativeSymbolName(name))
		}
		return 0
	})
	update := purego.NewCallback(func(id uintptr) {
		if s, ok := linuxSessions.Load(id); ok {
			r := s.(*linuxSession).output
			r.changed.Add(1)
			r.cfg.Invalidate()
		}
	})
	return proc, update
})

var eglLibrary = sync.OnceValue(func() uintptr {
	h, _ := purego.Dlopen("libEGL.so.1", purego.RTLD_NOW|purego.RTLD_LOCAL)
	return h
})

type linuxSession struct {
	output      *linuxOutput
	id, context uintptr
	proc        func(string) uintptr
	epoch       uint64
	hadFrame    bool
	timing      time.Time
	pending     bool
	wake        *time.Timer
}

func softwareRenderer(name string) bool {
	name = strings.ToLower(name)
	for _, marker := range []string{"llvmpipe", "softpipe", "swrast", "software rasterizer", "swiftshader"} {
		if strings.Contains(name, marker) {
			return true
		}
	}
	return false
}

func (r *linuxOutput) open(display videoview.GLContext) (videoview.GLSession, error) {
	if !r.client.retain() {
		return &linuxSession{}, nil
	}
	api, handle := r.client.api, r.client.handle
	s := &linuxSession{output: r, id: nextLinuxSession.Add(1), proc: func(name string) uintptr {
		if strings.HasPrefix(name, "egl") {
			if lib := eglLibrary(); lib != 0 {
				if addr, err := purego.Dlsym(lib, name); err == nil {
					return addr
				}
			}
		}
		return display.Proc(name)
	}}
	// libmpv reads this option when it creates the GL backend.
	if softwareRenderer(display.Renderer) {
		if err := r.client.Command("set", "gpu-dumb-mode", "yes"); err != nil {
			r.client.release()
			r.fail(err)
			return &linuxSession{}, nil
		}
	}
	linuxSessions.Store(s.id, s)
	proc, update := linuxCallbacks()
	name := [...]byte{'o', 'p', 'e', 'n', 'g', 'l', 0}
	init := glInitParams{getProc: proc, context: s.id}
	params := []renderParam{{renderAPIType, unsafe.Pointer(&name[0])}, {renderGLInit, unsafe.Pointer(&init)}}
	if display.X11Display != nil {
		params = append(params, renderParam{renderX11, display.X11Display})
	}
	if display.WaylandDisplay != nil {
		params = append(params, renderParam{renderWayland, display.WaylandDisplay})
	}
	params = append(params, renderParam{})
	status := api.renderCreate(&s.context, handle, &params[0])
	runtime.KeepAlive(params)
	if err := api.check("create OpenGL render context", status); err != nil {
		linuxSessions.Delete(s.id)
		r.client.release()
		r.fail(err)
		return &linuxSession{}, nil
	}
	api.renderUpdateCB(s.context, update, s.id)
	r.cfg.Ready(nil)
	return s, nil
}

func (s *linuxSession) Draw(target videoview.GLTarget, resized bool) error {
	if s.context == 0 || s.output.closed.Load() {
		return nil
	}
	r := s.output
	api := r.client.api
	epoch := r.epoch.Load()
	if epoch != s.epoch {
		s.hadFrame, s.pending, s.epoch = false, false, epoch
	}
	if api.renderUpdate(s.context)&renderNewFrame != 0 {
		s.pending = true
		var err error
		s.timing, err = api.frameTarget(r.client.handle, s.context)
		if err != nil {
			r.fail(err)
			return nil
		}
	}
	if !s.pending && !(resized && s.hadFrame) {
		return nil
	}
	if delay := time.Until(s.timing); s.pending && delay > 0 {
		if s.wake != nil {
			s.wake.Stop()
		}
		s.wake = time.AfterFunc(delay, func() {
			r.changed.Add(1)
			r.cfg.Invalidate()
		})
		return nil
	}
	fbo := glFBOParams{fbo: int32(target.FBO), w: int32(target.Size.X), h: int32(target.Size.Y), format: 0x8058}
	// Tango samples row zero as the top. GTK's final blit swaps the rows.
	var flip, block int32
	params := [...]renderParam{
		{renderGLFBO, unsafe.Pointer(&fbo)},
		{renderFlipY, unsafe.Pointer(&flip)},
		{renderBlock, unsafe.Pointer(&block)},
		{},
	}
	if err := api.check("render OpenGL frame", api.render(s.context, &params[0])); err != nil {
		r.fail(err)
		return nil
	}
	if s.pending {
		r.sequence.Add(1)
	}
	s.hadFrame, s.pending = true, false
	return nil
}

func (s *linuxSession) Close() {
	if s.context == 0 {
		return
	}
	if s.wake != nil {
		s.wake.Stop()
	}
	client := s.output.client
	client.api.renderUpdateCB(s.context, 0, 0)
	linuxSessions.Delete(s.id)
	client.api.renderFree(s.context)
	client.release()
}
