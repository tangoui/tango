//go:build windows && (amd64 || arm64)

package mpv

import (
	"errors"
	"image"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/tangoui/tango/internal/videoview"
	"golang.org/x/sys/windows"
)

const (
	renderSWSize    = 17
	renderSWFormat  = 18
	renderSWStride  = 19
	renderSWPixels  = 20
	renderD3D11Init = 21
	renderD3D11FBO  = 22
)

type windowsFrame struct {
	size       image.Point
	texture    videoview.D3D11Texture
	pixels     []byte
	stride     int
	readers    int
	generation uint64
}

type windowsOutput struct {
	client *client
	cfg    OutputConfig

	mu              sync.Mutex
	size            image.Point
	frames          frameQueue[*windowsFrame]
	slots           [4]windowsFrame
	epoch           uint64
	err             error
	path            string
	skipped         uint64
	active          int
	stopped, closed bool
	handle          uintptr
	unregister      func()

	updates, resize, stop, done chan struct{}
}

func NewOutput(p Client, cfg OutputConfig) (Output, error) {
	client, ok := p.(*client)
	if !ok {
		return nil, errors.New("mpv: render output requires a native player")
	}
	return &windowsOutput{
		client: client, cfg: cfg, frames: frameQueue[*windowsFrame]{limit: 2},
		updates: make(chan struct{}, 1), resize: make(chan struct{}, 1),
		stop: make(chan struct{}),
	}, nil
}

func readyWindowsFrame(*windowsFrame) bool { return true }

func (r *windowsOutput) Picture(size image.Point, now time.Time, renderer any) Picture {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.err != nil {
		return Picture{}
	}
	if r.done == nil {
		var device videoview.D3D11Device
		if host, ok := renderer.(interface{ VideoDevice() videoview.D3D11Device }); ok {
			device = host.VideoDevice()
		}
		if device == nil {
			r.err = errors.New("mpv: video requires a D3D11 window")
			r.cfg.Ready(r.err)
			return Picture{}
		}
		r.done = make(chan struct{})
		go r.run(device)
	}
	if r.size != size {
		r.size = size
		signal(r.resize)
	}
	frame := r.frames.take(now, readyWindowsFrame)
	next := r.frames.nextReady(now, readyWindowsFrame)
	if frame.value == nil {
		return Picture{Next: next}
	}
	f := frame.value
	handle := r.handle
	if f.texture != nil {
		handle = f.texture.TextureHandle()
	}
	return Picture{
		Handle: handle, Size: f.size, Generation: frame.seq,
		Release: r.lease(f), Next: next,
	}
}

func (r *windowsOutput) acquirePixels(generation uint64) (videoview.ExternalBGRA, func(), bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.slots {
		if f := &r.slots[i]; f.generation == generation && f.readers > 0 {
			return videoview.ExternalBGRA{Size: f.size, Stride: f.stride, Pix: f.pixels}, r.lease(f), true
		}
	}
	return videoview.ExternalBGRA{}, nil, false
}

// lease requires mu. The UI owns its read through Execute and the software
// upload takes a second read while it copies the bitmap to the D3D texture.
func (r *windowsOutput) lease(f *windowsFrame) func() {
	f.readers++
	r.active++
	return func() {
		r.mu.Lock()
		f.readers--
		r.active--
		free := r.releaseSlots()
		r.mu.Unlock()
		freeVideoTextures(free)
	}
}

func (r *windowsOutput) Reset() {
	r.mu.Lock()
	r.epoch++
	r.frames.discardPending()
	r.frames.current = queuedFrame[*windowsFrame]{}
	r.mu.Unlock()
}

func (r *windowsOutput) Stats() OutputStats {
	r.mu.Lock()
	defer r.mu.Unlock()
	return OutputStats{Evicted: r.frames.evicted, Skipped: r.skipped, Path: r.path, Err: r.err}
}

func (r *windowsOutput) Close() {
	r.mu.Lock()
	done := r.done
	if !r.closed {
		r.closed = true
		close(r.stop)
	}
	r.mu.Unlock()
	if done != nil {
		<-done
	}
}

// Wait for the last UI or upload reader before freeing frame storage.
func (r *windowsOutput) releaseSlots() (free [4]videoview.D3D11Texture) {
	if !r.stopped || r.active != 0 {
		return
	}
	if r.unregister != nil {
		r.unregister()
		r.unregister = nil
	}
	for i := range r.slots {
		frame := &r.slots[i]
		free[i] = frame.texture
		frame.releasePixels()
		*frame = windowsFrame{}
	}
	return free
}

func freeVideoTextures(textures [4]videoview.D3D11Texture) {
	for _, texture := range textures {
		if texture != nil {
			texture.Close()
		}
	}
}

var windowsOutputs sync.Map
var nextWindowsOutput atomic.Uintptr
var wakeWindowsOutput = sync.OnceValue(func() uintptr {
	return syscall.NewCallbackCDecl(func(id uintptr) uintptr {
		if out, found := windowsOutputs.Load(id); found {
			signal(out.(*windowsOutput).updates)
		}
		return 0
	})
})

func (r *windowsOutput) run(device videoview.D3D11Device) {
	defer close(r.done)
	defer func() {
		r.mu.Lock()
		r.frames.discardPending()
		r.frames.current = queuedFrame[*windowsFrame]{}
		r.stopped = true
		free := r.releaseSlots()
		r.mu.Unlock()
		freeVideoTextures(free)
	}()

	api := r.client.api
	context, native, err := r.createContext(device)
	if err != nil {
		r.setError(err)
		r.cfg.Ready(err)
		return
	}
	r.mu.Lock()
	if native {
		r.path = "d3d11"
	} else {
		r.path = "software-bgra"
		r.handle, r.unregister = videoview.RegisterExternalBGRA(r.acquirePixels)
	}
	r.mu.Unlock()

	id := nextWindowsOutput.Add(1)
	windowsOutputs.Store(id, r)
	api.renderUpdateCB(context, wakeWindowsOutput(), id)
	defer func() {
		api.renderUpdateCB(context, 0, 0)
		windowsOutputs.Delete(id)
		if !native || device.VideoContext(func(uintptr) error {
			api.renderFree(context)
			return nil
		}) != nil {
			api.renderFree(context)
		}
	}()
	r.cfg.Ready(nil)

	var previousSize image.Point
	var hadFrame bool
	for {
		select {
		case <-r.stop:
			return
		case <-r.resize:
		case <-r.updates:
		}

		r.mu.Lock()
		size, epoch := r.size, r.epoch
		r.mu.Unlock()
		update := api.renderUpdate(context)&renderNewFrame != 0
		if !update && !(hadFrame && size != previousSize) {
			continue
		}
		if size.X > 8192 || size.Y > 8192 {
			r.setError(errors.New("mpv: D3D11 video target exceeds 8192 pixels per side"))
			return
		}
		if size != previousSize {
			r.mu.Lock()
			r.frames.discardPending()
			r.mu.Unlock()
		}
		f := r.writable(size)
		if f == nil {
			if update {
				skip := int32(1)
				var block int32
				params := [...]renderParam{{renderSkip, unsafe.Pointer(&skip)}, {renderBlock, unsafe.Pointer(&block)}, {}}
				if err := api.check("skip D3D11 frame", api.render(context, &params[0])); err != nil {
					r.setError(err)
					return
				}
				r.mu.Lock()
				r.skipped++
				r.mu.Unlock()
			}
			continue
		}
		target, err := api.frameTarget(r.client.handle, context)
		if err == nil {
			if native {
				err = r.drawD3D11(device, context, f, size)
			} else {
				err = r.drawSoftware(context, f, size)
			}
		}
		if err != nil {
			r.setError(err)
			return
		}

		r.mu.Lock()
		if epoch == r.epoch && r.frames.push(f, target) {
			f.generation = r.frames.generation
		}
		r.mu.Unlock()
		hadFrame, previousSize = true, size
		r.cfg.Invalidate()
	}
}

func (r *windowsOutput) writable(size image.Point) *windowsFrame {
	r.mu.Lock()
	defer r.mu.Unlock()
	if size.X <= 0 || size.Y <= 0 || r.frames.full() {
		return nil
	}
	for i := range r.slots {
		f := &r.slots[i]
		if f.readers == 0 && !r.frames.holds(f) {
			return f
		}
	}
	return nil
}

func (r *windowsOutput) createContext(device videoview.D3D11Device) (uintptr, bool, error) {
	api, handle := r.client.api, r.client.handle
	var context uintptr
	var nativeErr error
	if !r.cfg.Software {
		// libmpv otherwise preloads all compatible interops, including a
		// separate D3D9Ex device that this D3D11 output never selects by
		// default. Older DLLs may not support selecting the interop.
		_ = r.client.Command("set", "gpu-hwdec-interop", "d3d11va")
		nativeErr = device.VideoContext(func(d3d uintptr) error {
			name := [...]byte{'d', '3', 'd', '1', '1', 0}
			params := [...]renderParam{{renderAPIType, unsafe.Pointer(&name[0])}, {renderD3D11Init, unsafe.Pointer(&d3d)}, {}}
			return api.check("create native D3D11 render context", api.renderCreate(&context, handle, &params[0]))
		})
		if nativeErr == nil {
			if err := r.client.Command("set", "hwdec", "d3d11va"); err == nil {
				return context, true, nil
			} else {
				nativeErr = err
				if device.VideoContext(func(uintptr) error {
					api.renderFree(context)
					return nil
				}) != nil {
					api.renderFree(context)
				}
				context = 0
			}
		}
	}
	name := [...]byte{'s', 'w', 0}
	params := [...]renderParam{{renderAPIType, unsafe.Pointer(&name[0])}, {}}
	if err := api.check("create software render context", api.renderCreate(&context, handle, &params[0])); err != nil {
		return 0, false, errors.Join(nativeErr, err)
	}
	if err := r.client.Command("set", "hwdec", "d3d11va-copy"); err != nil {
		api.renderFree(context)
		return 0, false, errors.Join(nativeErr, err)
	}
	return context, false, nil
}

func (r *windowsOutput) setError(err error) {
	r.mu.Lock()
	r.err = err
	r.mu.Unlock()
	r.cfg.Invalidate()
}

func (r *windowsOutput) drawD3D11(device videoview.D3D11Device, context uintptr, frame *windowsFrame, size image.Point) error {
	if frame.texture == nil || frame.size != size {
		fresh, err := device.NewVideoTexture(size)
		if err != nil {
			return err
		}
		if frame.texture != nil {
			frame.texture.Close()
		}
		frame.texture, frame.size = fresh, size
	}
	return frame.texture.Render(func(texture uintptr) error {
		var block int32
		params := [...]renderParam{{renderD3D11FBO, unsafe.Pointer(&texture)}, {renderBlock, unsafe.Pointer(&block)}, {}}
		return r.client.api.check("render D3D11 frame", r.client.api.render(context, &params[0]))
	})
}

func (r *windowsOutput) drawSoftware(context uintptr, frame *windowsFrame, size image.Point) error {
	if frame.size != size {
		if err := frame.resizePixels(size); err != nil {
			return err
		}
	}
	dimensions := [...]int32{int32(size.X), int32(size.Y)}
	format := [...]byte{'b', 'g', 'r', '0', 0}
	stride := uintptr(frame.stride)
	var block int32
	params := [...]renderParam{
		{renderSWSize, unsafe.Pointer(&dimensions[0])},
		{renderSWFormat, unsafe.Pointer(&format[0])},
		{renderSWStride, unsafe.Pointer(&stride)},
		{renderSWPixels, unsafe.Pointer(&frame.pixels[0])},
		{renderBlock, unsafe.Pointer(&block)},
		{},
	}
	if err := r.client.api.check("render software frame", r.client.api.render(context, &params[0])); err != nil {
		return err
	}
	// BGR0's alpha byte is unspecified. Tango's compositor expects premultiplied BGRA.
	words := unsafe.Slice((*uint64)(unsafe.Pointer(&frame.pixels[0])), len(frame.pixels)/8)
	for i := range words {
		words[i] |= 0xff000000ff000000
	}
	return nil
}

// The page-aligned BGRA buffers have the same lifetime as their frame slots
// and live outside the Go heap so they do not grow the GC heap goal.
func (f *windowsFrame) resizePixels(size image.Point) error {
	const alignment = 64
	stride := (size.X*4 + alignment - 1) &^ (alignment - 1)
	length := stride * size.Y
	addr, err := windows.VirtualAlloc(0, uintptr(length), windows.MEM_RESERVE|windows.MEM_COMMIT, windows.PAGE_READWRITE)
	if err != nil {
		return err
	}
	// VirtualAlloc returns a Windows-owned address, outside the Go heap.
	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&addr))
	f.releasePixels()
	f.size, f.stride, f.pixels = size, stride, unsafe.Slice((*byte)(ptr), length)
	return nil
}

func (f *windowsFrame) releasePixels() {
	if len(f.pixels) != 0 {
		_ = windows.VirtualFree(uintptr(unsafe.Pointer(&f.pixels[0])), 0, windows.MEM_RELEASE)
		f.pixels = nil
	}
}
