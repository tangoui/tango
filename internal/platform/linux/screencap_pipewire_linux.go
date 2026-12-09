//go:build linux && !android

package linux

import (
	"context"
	"encoding/binary"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tangoui/tango/internal/platform"
	"golang.org/x/sys/unix"
)

// PipeWire's public loop wraps the SPA loop control interface. These fields
// implement pw_loop_enter/iterate/leave, which are C header macros.
type capturePWLoop struct {
	system, loop uintptr
	control      *captureSPAInterface
}
type captureSPAInterface struct {
	name    uintptr
	version uint32
	methods *captureSPALoopMethods
	data    uintptr
}
type captureSPALoopMethods struct {
	version                               uint32
	getFD, addHook, enter, leave, iterate uintptr
}

// Leading fields in pw_stream_events, followed by the remaining callbacks.
// Version 0 needs only the members through drained.
type capturePWEvents struct {
	version                                                     uint32
	destroy, stateChanged, controlInfo, ioChanged, paramChanged uintptr
	addBuffer, removeBuffer, process, drained                   uintptr
}
type captureSPAChunk struct {
	offset, size  uint32
	stride, flags int32
}
type captureSPAData struct {
	kind, flags        uint32
	fd                 int64
	mapOffset, maxSize uint32
	data               unsafe.Pointer
	chunk              *captureSPAChunk
}
type captureSPABuffer struct {
	nMetas, nData uint32
	metas         uintptr
	data          *captureSPAData
}
type capturePWBuffer struct{ buffer *captureSPABuffer }

var pipeCapture struct {
	once           sync.Once
	err            error
	init           func(uintptr, uintptr)
	loopNew        func(uintptr) *capturePWLoop
	loopDestroy    func(*capturePWLoop)
	contextNew     func(*capturePWLoop, uintptr, uintptr) ptr
	contextDestroy func(ptr)
	connectFD      func(ptr, int32, uintptr, uintptr) ptr
	disconnect     func(ptr) int32
	streamNew      func(ptr, string, uintptr) ptr
	streamDestroy  func(ptr)
	addListener    func(ptr, *[6]uintptr, *capturePWEvents, uintptr)
	connect        func(ptr, int32, uint32, uint32, **byte, uint32) int32
	update         func(ptr, **byte, uint32) int32
	state          func(ptr, *ptr) int32
	dequeue        func(ptr) *capturePWBuffer
	queue          func(ptr, *capturePWBuffer) int32
	events         capturePWEvents
}

var (
	pwCaptureID atomic.Uintptr
	pwCaptures  sync.Map // id -> *pipeWireCapture, mutated on its loop only
)

func bindPipeWire() error {
	pipeCapture.once.Do(func() {
		lib, _, err := open("libpipewire-0.3.so.0")
		if err != nil {
			pipeCapture.err = fmt.Errorf("%w: %v", platform.ErrUnsupported, err)
			return
		}
		var b binder
		b.req(&pipeCapture.init, "pw_init", lib)
		b.req(&pipeCapture.loopNew, "pw_loop_new", lib)
		b.req(&pipeCapture.loopDestroy, "pw_loop_destroy", lib)
		b.req(&pipeCapture.contextNew, "pw_context_new", lib)
		b.req(&pipeCapture.contextDestroy, "pw_context_destroy", lib)
		b.req(&pipeCapture.connectFD, "pw_context_connect_fd", lib)
		b.req(&pipeCapture.disconnect, "pw_core_disconnect", lib)
		b.req(&pipeCapture.streamNew, "pw_stream_new", lib)
		b.req(&pipeCapture.streamDestroy, "pw_stream_destroy", lib)
		b.req(&pipeCapture.addListener, "pw_stream_add_listener", lib)
		b.req(&pipeCapture.connect, "pw_stream_connect", lib)
		b.req(&pipeCapture.update, "pw_stream_update_params", lib)
		b.req(&pipeCapture.state, "pw_stream_get_state", lib)
		b.req(&pipeCapture.dequeue, "pw_stream_dequeue_buffer", lib)
		b.req(&pipeCapture.queue, "pw_stream_queue_buffer", lib)
		if len(b.missing) != 0 {
			pipeCapture.err = fmt.Errorf("%w: PipeWire symbols: %s", platform.ErrUnsupported, strings.Join(b.missing, ", "))
			return
		}
		pipeCapture.init(0, 0)
		pipeCapture.events.paramChanged = purego.NewCallback(pipeWireFormatChanged)
	})
	return pipeCapture.err
}

const (
	spaID                = 3
	spaInt               = 4
	spaRectangle         = 10
	spaFraction          = 11
	spaObject            = 15
	spaChoice            = 19
	spaChoiceRange       = 1
	spaChoiceEnum        = 3
	spaObjectFormat      = 0x40003
	spaObjectBuffers     = 0x40004
	spaEnumFormat        = 3
	spaFormat            = 4
	spaBuffers           = 5
	spaMediaType         = 1
	spaMediaSubtype      = 2
	spaVideoFormat       = 0x20001
	spaVideoSize         = 0x20003
	spaVideoFrameRate    = 0x20004
	spaVideoMaxFrameRate = 0x20005
	spaVideoRGBx         = 7
	spaVideoBGRx         = 8
	spaVideoRGBA         = 11
	spaVideoBGRA         = 12
)

type capturePod []byte

func newCapturePod(typ, id uint32) capturePod {
	return capturePod(binary.NativeEndian.AppendUint32(nil, 0)).words(spaObject, typ, id)
}
func (p capturePod) words(values ...uint32) capturePod {
	for _, v := range values {
		p = binary.NativeEndian.AppendUint32(p, v)
	}
	return p
}
func (p capturePod) prop(key, kind uint32, values ...uint32) capturePod {
	p = p.words(key, 0, uint32(4*len(values)), kind).words(values...)
	if len(p)%8 != 0 {
		p = p.words(0)
	}
	return p
}
func (p capturePod) choice(key, choice, kind, elementWords uint32, values ...uint32) capturePod {
	p = p.words(key, 0, 16+uint32(4*len(values)), spaChoice, choice, 0, 4*elementWords, kind).words(values...)
	if len(p)%8 != 0 {
		p = p.words(0)
	}
	return p
}
func (p capturePod) finish() *byte {
	binary.NativeEndian.PutUint32(p, uint32(len(p)-8))
	return &p[0]
}

func pipeWireFormatPod(interval time.Duration) *byte {
	fps := uint32(min(1_000, max(1, (time.Second+interval-1)/interval)))
	return newCapturePod(spaObjectFormat, spaEnumFormat).
		prop(spaMediaType, spaID, 2).    // SPA_MEDIA_TYPE_video
		prop(spaMediaSubtype, spaID, 1). // SPA_MEDIA_SUBTYPE_raw
		choice(spaVideoFormat, spaChoiceEnum, spaID, 1, spaVideoBGRx, spaVideoBGRx, spaVideoBGRA, spaVideoRGBx, spaVideoRGBA).
		choice(spaVideoSize, spaChoiceRange, spaRectangle, 2, 1920, 1080, 1, 1, 32768, 32768).
		choice(spaVideoFrameRate, spaChoiceRange, spaFraction, 2, 0, 1, 0, 1, 1000, 1).
		choice(spaVideoMaxFrameRate, spaChoiceRange, spaFraction, 2, fps, 1, 0, 1, 1000, 1).
		finish()
}

type pipeWireCapture struct {
	stream        ptr
	width, height int
	format        platform.ScreenPixelFormat
	failure       error
}

func pipeWireFormatChanged(id uintptr, param uint32, pod *byte) {
	if param != spaFormat || pod == nil {
		return
	}
	value, ok := pwCaptures.Load(id)
	if !ok {
		return
	}
	c := value.(*pipeWireCapture)
	width, height, format, err := readPipeWireFormat(pod)
	if err != nil {
		c.failure = err
		return
	}
	if c.width != 0 && (width != c.width || height != c.height) {
		c.failure = platform.ErrDisplayChanged
		return
	}
	c.width, c.height, c.format = width, height, format

	// Only CPU-mappable SPA_DATA_MemPtr (1) and SPA_DATA_MemFd (2).
	// Advertising linear buffers lets the compositor copy out GPU surfaces.
	params := newCapturePod(spaObjectBuffers, spaBuffers).
		choice(1, spaChoiceRange, spaInt, 1, 8, 2, 16). // buffers
		prop(2, spaInt, 1).                             // blocks
		prop(6, spaInt, (1<<1)|(1<<2)).                 // dataType
		finish()
	if rc := pipeCapture.update(c.stream, &params, 1); rc < 0 {
		c.failure = fmt.Errorf("PipeWire buffer negotiation: %w", unix.Errno(-rc))
	}
}

func readPipeWireFormat(pod *byte) (width, height int, format platform.ScreenPixelFormat, err error) {
	header := unsafe.Slice(pod, 16)
	read := binary.NativeEndian.Uint32
	size := int(read(header))
	if size < 8 || size > 64*1024 || read(header[4:]) != spaObject || read(header[8:]) != spaObjectFormat {
		return 0, 0, 0, platform.ErrNotAvailable
	}
	data := unsafe.Slice(pod, size+8)[16:]
	var pixelFormat uint32
	for len(data) >= 16 {
		key, valueSize, kind := read(data), int(read(data[8:])), read(data[12:])
		length := (16 + valueSize + 7) &^ 7
		if length > len(data) || valueSize < 0 {
			break
		}
		v := data[16 : 16+valueSize]
		if kind == spaChoice && len(v) >= 16 {
			kind, v = read(v[12:]), v[16:]
		}
		switch {
		case key == spaVideoFormat && kind == spaID && len(v) >= 4:
			pixelFormat = read(v)
		case key == spaVideoSize && kind == spaRectangle && len(v) >= 8:
			width, height = int(read(v)), int(read(v[4:]))
		}
		data = data[length:]
	}
	if width <= 0 || height <= 0 || width > 32768 || height > 32768 {
		return 0, 0, 0, platform.ErrNotAvailable
	}
	switch pixelFormat {
	case spaVideoBGRA:
		format = platform.ScreenBGRA
	case spaVideoBGRx:
		format = platform.ScreenBGRX
	case spaVideoRGBA:
		format = platform.ScreenRGBA
	case spaVideoRGBx:
		format = platform.ScreenRGBX
	default:
		return 0, 0, 0, fmt.Errorf("%w: PipeWire raw format %d", platform.ErrUnsupported, pixelFormat)
	}
	return width, height, format, nil
}

func runPipeWire(ctx context.Context, fd int, node uint32, logicalWidth int, interval time.Duration, current func() bool, emit func(platform.ScreenFrame) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer func() {
		if fd >= 0 {
			unix.Close(fd)
		}
	}()
	loop := pipeCapture.loopNew(0)
	if loop == nil {
		return platform.ErrNotAvailable
	}
	defer pipeCapture.loopDestroy(loop)
	control := loop.control
	if control == nil || control.methods == nil {
		return platform.ErrUnsupported
	}
	purego.SyscallN(control.methods.enter, control.data)
	defer purego.SyscallN(control.methods.leave, control.data)
	pwc := pipeCapture.contextNew(loop, 0, 0)
	if pwc == 0 {
		return platform.ErrNotAvailable
	}
	defer pipeCapture.contextDestroy(pwc)
	core := pipeCapture.connectFD(pwc, int32(fd), 0, 0)
	fd = -1 // pw_context_connect_fd consumes it on success and failure.
	if core == 0 {
		return fmt.Errorf("%w: cannot connect to the portal PipeWire remote", platform.ErrNotAvailable)
	}
	defer pipeCapture.disconnect(core)
	stream := pipeCapture.streamNew(core, "Tango screen capture", 0)
	if stream == 0 {
		return platform.ErrNotAvailable
	}
	c := &pipeWireCapture{stream: stream}
	id := pwCaptureID.Add(1)
	pwCaptures.Store(id, c)
	defer pwCaptures.Delete(id)
	hook := new([6]uintptr) // spa_hook
	var pin runtime.Pinner
	pin.Pin(hook)
	defer pin.Unpin()
	defer pipeCapture.streamDestroy(stream)
	pipeCapture.addListener(stream, hook, &pipeCapture.events, id)
	param := pipeWireFormatPod(interval)
	const flags = 1 | 4 | 128                                                 // AUTOCONNECT | MAP_BUFFERS | DONT_RECONNECT
	if rc := pipeCapture.connect(stream, 0, node, flags, &param, 1); rc < 0 { // PW_DIRECTION_INPUT
		return fmt.Errorf("PipeWire stream connect: %w", unix.Errno(-rc))
	}

	var due time.Time
	start := time.Now()
	for {
		if err := context.Cause(ctx); err != nil {
			return err
		}
		if !current() {
			return platform.ErrDisplayChanged
		}
		// Keep servicing the SPA loop even when frame delivery is throttled.
		// The short timeout also bounds cancellation latency on a static desktop.
		iterate := 20 * time.Millisecond
		if remaining := time.Until(due); !due.IsZero() && remaining > 0 {
			iterate = min(iterate, remaining)
		}
		result, _, _ := purego.SyscallN(control.methods.iterate, control.data, uintptr((iterate+time.Millisecond-1)/time.Millisecond))
		if rc := int32(result); rc < 0 && rc != -int32(unix.EINTR) {
			return fmt.Errorf("PipeWire loop: %w", unix.Errno(-rc))
		}
		if c.failure != nil {
			return c.failure
		}
		var failure ptr
		switch pipeCapture.state(stream, &failure) {
		case -1: // PW_STREAM_STATE_ERROR
			if c.width > 0 {
				return fmt.Errorf("%w: PipeWire: %s", platform.ErrDisplayChanged, goStr(failure))
			}
			return fmt.Errorf("%w: PipeWire: %s", platform.ErrNotAvailable, goStr(failure))
		case 0: // PW_STREAM_STATE_UNCONNECTED
			if c.width > 0 {
				return platform.ErrDisplayChanged
			}
		}
		now := time.Now()
		if c.width == 0 && now.Sub(start) > 10*time.Second {
			return fmt.Errorf("%w: PipeWire format negotiation timed out", platform.ErrNotAvailable)
		}
		if c.width > 0 && !now.Before(due) {
			emitted, err := c.emitLatest(now, logicalWidth, emit)
			if err != nil {
				return err
			}
			if emitted {
				due = now.Add(interval)
			}
		}
	}
}

func (c *pipeWireCapture) emitLatest(stamp time.Time, logicalWidth int, emit func(platform.ScreenFrame) error) (bool, error) {
	var latest *capturePWBuffer
	for range 16 { // the maximum advertised pool size
		buffer := pipeCapture.dequeue(c.stream)
		if buffer == nil {
			break
		}
		if latest != nil {
			pipeCapture.queue(c.stream, latest)
		}
		latest = buffer
	}
	if latest == nil {
		return false, nil
	}
	defer pipeCapture.queue(c.stream, latest)
	buffer := latest.buffer
	if buffer == nil || buffer.nData != 1 || buffer.data == nil || buffer.data.chunk == nil {
		return false, nil
	}
	d := buffer.data
	chunk := d.chunk
	if chunk.size == 0 || chunk.flags&3 != 0 {
		return false, nil
	}
	if d.data == nil || d.maxSize == 0 || chunk.stride < int32(c.width*4) {
		return false, fmt.Errorf("%w: PipeWire buffer is not a mapped packed image", platform.ErrUnsupported)
	}
	offset, stride := int(chunk.offset%d.maxSize), int(chunk.stride)
	length := stride * c.height
	if length > int(d.maxSize)-offset || int(chunk.size) < length {
		return false, fmt.Errorf("%w: truncated PipeWire image", platform.ErrDisplayChanged)
	}
	pixels := unsafe.Slice((*byte)(unsafe.Add(d.data, offset)), length)
	scale := 1.0
	if logicalWidth > 0 {
		scale = float64(c.width) / float64(logicalWidth)
	}
	return true, emit(platform.ScreenFrame{
		Pixels: pixels, Width: c.width, Height: c.height, Stride: stride,
		Scale: scale, Timestamp: stamp, Format: c.format,
	})
}
