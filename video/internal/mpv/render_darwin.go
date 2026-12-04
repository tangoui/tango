//go:build darwin && !ios

package mpv

import (
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var renderCallbacks = sync.OnceValues(func() (uintptr, uintptr) {
	proc := purego.NewCallback(func(_ uintptr, name *byte) uintptr {
		p, _ := purego.Dlsym(gl.lib, nativeSymbolName(name))
		return p
	})
	update := purego.NewCallback(func(id uintptr) {
		if r, ok := renderers.Load(id); ok {
			signal(r.(*Renderer).updates)
		}
	})
	return proc, update
})

var renderers sync.Map
var rendererID atomic.Uintptr

type Renderer struct {
	skipped  atomic.Uint64
	api      *library
	onUpdate func()

	mu         sync.Mutex
	size       image.Point
	epoch      uint64
	frames     frameQueue[*glSurface]
	err        error
	changes    chan struct{}
	advanced   chan struct{}
	updates    chan struct{}
	stop, done chan struct{}
	closeOnce  sync.Once
}

func NewOutput(p Client, cfg OutputConfig) (Output, error) {
	client, ok := p.(*client)
	if !ok {
		return nil, errors.New("mpv: render output requires a native player")
	}
	if err := loadGL(); err != nil {
		return nil, err
	}
	handle := client.handle
	if handle == 0 {
		return nil, errors.New("mpv: player closed")
	}
	r := &Renderer{
		api: client.api, onUpdate: cfg.Invalidate,
		changes: make(chan struct{}, 1), advanced: make(chan struct{}, 1), updates: make(chan struct{}, 1),
		stop: make(chan struct{}), done: make(chan struct{}),
	}
	ready := make(chan error, 1)
	go r.run(handle, ready)
	if err := <-ready; err != nil {
		<-r.done
		return nil, err
	}
	cfg.Ready(nil)
	return r, nil
}

func (r *Renderer) Picture(size image.Point, _ time.Time, _ any) Picture {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.size != size {
		r.size = size
		signal(r.changes)
	}
	previous := r.frames.current.seq
	frame := r.frames.take(time.Now(), surfaceReady)
	if frame.seq == 0 {
		return Picture{}
	}
	if previous != frame.seq && r.frames.count > 0 {
		signal(r.advanced)
	}
	surface := frame.value
	return Picture{
		Handle: surface.id, Size: surface.size, Generation: frame.seq,
		Lease: &surface.lease, Release: r.retainSurface(surface),
	}
}

func surfaceReady(s *glSurface) bool { return s.ready }

// retainSurface requires r.mu.
func (r *Renderer) retainSurface(s *glSurface) func() {
	s.readers++
	surface := objc.ID(s.id)
	surface.Send(objc.RegisterName("retain"))
	return sync.OnceFunc(func() {
		r.mu.Lock()
		s.readers--
		r.mu.Unlock()
		surface.Send(objc.RegisterName("release"))
	})
}

func (r *Renderer) Stats() OutputStats {
	r.mu.Lock()
	defer r.mu.Unlock()
	return OutputStats{Evicted: r.frames.evicted, Skipped: r.skipped.Load(), Err: r.err, Path: "opengl-iosurface"}
}

func (r *Renderer) Reset() {
	r.mu.Lock()
	r.epoch++
	r.frames.discardPending()
	r.frames.current = queuedFrame[*glSurface]{}
	r.mu.Unlock()
}

func (r *Renderer) Close() {
	r.closeOnce.Do(func() { close(r.stop) })
	<-r.done
}

func (r *Renderer) notify() {
	if r.onUpdate != nil {
		r.onUpdate()
	}
}

func (r *Renderer) failure(err error) {
	r.mu.Lock()
	r.err = err
	r.mu.Unlock()
	r.notify()
}

func (r *Renderer) run(handle uintptr, ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(r.done)

	ctx, err := newGLContext()
	if err != nil {
		ready <- err
		return
	}
	// Pending frames, current, and room for older Metal leases.
	var buffers [pendingFrameLimit + 3]*glSurface
	var previous *glSurface
	defer func() {
		r.mu.Lock()
		r.frames.current = queuedFrame[*glSurface]{}
		r.frames.discardPending()
		r.mu.Unlock()
		for _, s := range buffers {
			if s != nil {
				s.deleteGL()
			}
		}

		gl.setCurrent(0)
		gl.destroy(ctx)

		for _, s := range buffers {
			if s != nil {
				s.release()
			}
		}
		if previous != nil {
			previous.release()
		}

	}()

	proc, update := renderCallbacks()
	context, err := r.createRenderContext(handle, proc)
	if err != nil {
		ready <- err
		return
	}
	id := rendererID.Add(1)
	renderers.Store(id, r)
	r.api.renderUpdateCB(context, update, id)
	defer func() {
		r.api.renderUpdateCB(context, 0, 0)
		renderers.Delete(id)
		r.api.renderFree(context)
	}()
	ready <- nil

	var size image.Point
	var hadFrame bool
	poll := time.NewTimer(time.Hour)
	poll.Stop()
	defer poll.Stop()
	var fenceTick <-chan time.Time
	present := time.NewTimer(time.Hour)
	present.Stop()
	defer present.Stop()
	var presentTick <-chan time.Time
	schedule := func() {
		r.mu.Lock()
		now := time.Now()
		next := r.frames.nextReady(now, surfaceReady)
		r.mu.Unlock()
		present.Stop()
		presentTick = nil
		if !next.IsZero() {
			if next.After(now) {
				present.Reset(next.Sub(now))
				presentTick = present.C
			} else {
				r.notify()
			}
		}
	}
	for {
		select {
		case <-r.stop:
			return
		case <-presentTick:
			presentTick = nil
			r.notify()
			continue
		case <-r.advanced:
			schedule()
			continue
		case <-fenceTick:
			more, ready, err := r.pollFences(buffers[:])
			if err != nil {
				r.failure(err)
				return
			}
			if ready {
				schedule()
			}
			if more {
				poll.Reset(time.Millisecond)
			} else {
				fenceTick = nil
			}
			continue
		case <-r.changes:
		case <-r.updates:
		}

		r.mu.Lock()
		want, epoch := r.size, r.epoch
		if previous != nil && r.frames.current.value != previous {
			previous.release()
			previous = nil
		}
		r.mu.Unlock()
		resized := want != size
		if resized {
			r.mu.Lock()
			if r.frames.current.seq == 0 {
				r.frames.takeLatest(surfaceReady)
			}
			current := r.frames.current.value
			r.frames.discardPending()
			r.mu.Unlock()
			for i, s := range buffers {
				if s == nil {
					continue
				}
				s.deleteGL()
				if s == current {
					// Keep the last pixels visible until a replacement is ready.
					previous = s
				} else {
					s.release()
				}
				buffers[i] = nil
			}
			size = want
		}

		update := r.api.renderUpdate(context)&renderNewFrame != 0
		if !update && !(resized && hadFrame) {
			continue
		}
		var s *glSurface
		if size.X > 0 && size.Y > 0 {
			s, err = r.beginWrite(ctx, size, buffers[:])
			if err != nil {
				r.failure(err)
				return
			}
		}
		if s == nil {
			// mpv expects the queued frame to be consumed even without a target.
			if update {
				if size.X > 0 && size.Y > 0 {
					r.skipped.Add(1)
				}
				skip := int32(1)
				var block int32
				params := [...]renderParam{{renderSkip, unsafe.Pointer(&skip)}, {renderBlock, unsafe.Pointer(&block)}, {}}
				if err := r.api.check("skip render", r.api.render(context, &params[0])); err != nil {
					r.failure(err)
					return
				}
			}
			continue
		}
		target, err := r.api.frameTarget(handle, context)
		if err == nil {
			err = r.renderFrame(context, s)
		}
		r.mu.Lock()
		if err == nil && epoch == r.epoch {
			r.frames.push(s, target)
		}
		r.mu.Unlock()
		if err != nil {
			r.failure(err)
			return
		}
		hadFrame = true
		if fenceTick == nil {
			poll.Reset(time.Millisecond)
			fenceTick = poll.C
		}
	}
}

func (r *Renderer) beginWrite(ctx uintptr, size image.Point, buffers []*glSurface) (*glSurface, error) {
	r.mu.Lock()
	if r.frames.full() {
		r.mu.Unlock()
		return nil, nil
	}
	empty := -1
	for i, s := range buffers {
		if s == nil {
			empty = i
		} else if s.fence == 0 && s.readers == 0 && !r.frames.holds(s) {
			s.ready = false
			r.mu.Unlock()
			return s, nil
		}
	}
	r.mu.Unlock()
	if empty < 0 {
		return nil, nil
	}
	s, err := newGLSurface(ctx, size.X, size.Y)
	if err != nil {
		return nil, err
	}
	s.lease.Acquire = func() func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.retainSurface(&s)
	}
	buffers[empty] = &s
	return &s, nil
}

// pollFences runs on the CGL context's owning thread. A zero-timeout
// client wait observes readiness without blocking either renderer.
func (r *Renderer) pollFences(buffers []*glSurface) (more, ready bool, err error) {
	for _, s := range buffers {
		if s == nil || s.fence == 0 {
			continue
		}
		signaled, err := pollGLFence(gl.pollFence, s.fence)
		if err != nil {
			return false, false, err
		}
		if !signaled {
			more = true
			continue
		}
		s.deleteFence()
		r.mu.Lock()
		s.ready = true
		ready = ready || r.frames.holds(s)
		r.mu.Unlock()
	}
	return more, ready, nil
}

func (r *Renderer) createRenderContext(handle, proc uintptr) (uintptr, error) {
	var ctx uintptr
	apiName := [...]byte{'o', 'p', 'e', 'n', 'g', 'l', 0}
	init := glInitParams{getProc: proc, context: gl.lib}
	params := [...]renderParam{
		{renderAPIType, unsafe.Pointer(&apiName[0])},
		{renderGLInit, unsafe.Pointer(&init)},
		{},
	}
	status := r.api.renderCreate(&ctx, handle, &params[0])
	return ctx, r.api.check("create render context", status)
}

func (r *Renderer) renderFrame(context uintptr, s *glSurface) error {
	fbo := glFBOParams{fbo: int32(s.fbo), w: int32(s.size.X), h: int32(s.size.Y)}
	var flip, block int32
	// The presenter enforces the target. Waiting here would stall fence
	// polling for every surface, including frames rendered earlier.
	params := [...]renderParam{
		{renderGLFBO, unsafe.Pointer(&fbo)}, {renderFlipY, unsafe.Pointer(&flip)},
		{renderBlock, unsafe.Pointer(&block)}, {},
	}
	status := r.api.render(context, &params[0])
	if err := r.api.check("render", status); err != nil {
		return err
	}
	s.fence = gl.fence(glSyncGPUCommandsComplete, 0)
	if s.fence == 0 {
		return fmt.Errorf("glFenceSync: could not fence IOSurface %x", s.id)
	}
	// GPU-to-GPU interop does not use IOSurfaceLock, which brackets CPU
	// pixel access. The fence makes GL writes visible before Metal reads.
	gl.flush()
	return nil
}
