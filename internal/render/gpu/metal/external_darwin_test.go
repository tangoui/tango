//go:build darwin

package metal

import (
	"image"
	"image/color"
	"runtime"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

var externalColor = color.RGBA{G: 128, B: 255, A: 255}

func externalSurface(t *testing.T) (uintptr, func(color.RGBA)) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer autoreleasePool()()
	lib, err := purego.Dlopen("/System/Library/Frameworks/IOSurface.framework/IOSurface", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		t.Fatal(err)
	}
	var create func(id) uintptr
	var lock, unlock func(uintptr, uint32, *uint32) int32
	var base func(uintptr) unsafe.Pointer
	var stride func(uintptr) uintptr
	purego.RegisterLibFunc(&create, lib, "IOSurfaceCreate")
	purego.RegisterLibFunc(&lock, lib, "IOSurfaceLock")
	purego.RegisterLibFunc(&unlock, lib, "IOSurfaceUnlock")
	purego.RegisterLibFunc(&base, lib, "IOSurfaceGetBaseAddress")
	purego.RegisterLibFunc(&stride, lib, "IOSurfaceGetBytesPerRow")

	dict := class("NSMutableDictionary").Send(sel("dictionaryWithCapacity:"), uintptr(4))
	for i, name := range []string{"kIOSurfaceWidth", "kIOSurfaceHeight", "kIOSurfaceBytesPerElement", "kIOSurfacePixelFormat"} {
		addr, err := purego.Dlsym(lib, name)
		if err != nil {
			t.Fatal(err)
		}
		key := *(*uintptr)(*(*unsafe.Pointer)(unsafe.Pointer(&addr)))
		value := [4]uint32{64, 64, 4, 0x42475241}[i]
		dict.Send(sel("setObject:forKey:"), class("NSNumber").Send(sel("numberWithUnsignedInt:"), value), key)
	}
	surface := create(dict)
	if surface == 0 {
		t.Fatal("IOSurfaceCreate failed")
	}
	t.Cleanup(func() {
		release(id(surface))
		_ = purego.Dlclose(lib)
	})
	fill := func(c color.RGBA) {
		if status := lock(surface, 0, nil); status != 0 {
			t.Fatalf("IOSurfaceLock: %d", status)
		}
		ptr := base(surface)
		rowBytes := stride(surface)
		for y := range 64 {
			row := unsafe.Slice((*[4]byte)(unsafe.Add(ptr, uintptr(y)*rowBytes)), 64)
			for x := range row {
				row[x] = [4]byte{c.B, c.G, c.R, c.A}
			}
		}
		if status := unlock(surface, 0, nil); status != 0 {
			t.Fatalf("IOSurfaceUnlock: %d", status)
		}
	}
	fill(externalColor)
	return surface, fill
}

func drawExternal(t *testing.T, r *gpu.Renderer, tex paint.ExternalTexture) {
	t.Helper()
	l := &paint.List{Background: color.NRGBA{A: 255}}
	l.External(tex)
	if err := r.Render(l, geom.Size{W: 128, H: 128}, 1); err != nil {
		t.Fatal(err)
	}
}

func externalCenter(t *testing.T, d *Device, want color.RGBA) {
	t.Helper()
	got := readPixels(t, d).RGBAAt(32, 32)
	for i, v := range [4]byte{got.R, got.G, got.B, got.A} {
		diff := int(v) - int([4]byte{want.R, want.G, want.B, want.A}[i])
		if diff < -1 || diff > 1 {
			t.Fatalf("center=%v, want %v", got, want)
		}
	}
}

func TestMetalExternalTextureSamplesIOSurface(t *testing.T) {
	surface, _ := externalSurface(t)
	d := newDevice(t)
	drawExternal(t, gpu.NewRenderer(d), paint.ExternalTexture{Handle: surface, W: 64, H: 64, Rect: geom.R(0, 0, 64, 64)})
	externalCenter(t, d, externalColor)
}

func TestMetalExternalTextureGenRedraws(t *testing.T) {
	surface, fill := externalSurface(t)
	d := newDevice(t)
	r := gpu.NewRenderer(d)
	tex := paint.ExternalTexture{Handle: surface, W: 64, H: 64, Rect: geom.R(0, 0, 64, 64), Gen: 1}
	drawExternal(t, r, tex)
	externalCenter(t, d, externalColor)
	want := color.RGBA{R: 255, A: 255}
	fill(want)
	tex.Gen++
	drawExternal(t, r, tex)
	externalCenter(t, d, want)
}

func TestMetalExternalTextureRoundedClip(t *testing.T) {
	surface, _ := externalSurface(t)
	d := newDevice(t)
	drawExternal(t, gpu.NewRenderer(d), paint.ExternalTexture{Handle: surface, W: 64, H: 64, Rect: geom.R(0, 0, 64, 64), Radii: geom.Rad(16)})
	externalCenter(t, d, externalColor)
	if got := readPixels(t, d).RGBAAt(0, 0); got != (color.RGBA{A: 255}) {
		t.Fatalf("corner=%v", got)
	}
}

func TestMetalExternalTextureNilHandleDrawsNothing(t *testing.T) {
	d := newDevice(t)
	drawExternal(t, gpu.NewRenderer(d), paint.ExternalTexture{W: 64, H: 64, Rect: geom.R(0, 0, 64, 64), Fallback: color.NRGBA{R: 255, A: 255}})
	externalCenter(t, d, color.RGBA{A: 255})
}

func TestPresenterSkipsUnchangedExternalTexture(t *testing.T) {
	surface, _ := externalSurface(t)
	size := image.Pt(128, 128)
	p := startPresenter(t, newTestLayer(t, size))
	r := p.r.(*presenterRenderer)
	r.SetVerify(false)
	texture := paint.ExternalTexture{
		Handle: surface, W: 64, H: 64, Gen: 1, Rect: geom.R(0, 0, 64, 64),
		Lease: &paint.ExternalTextureLease{Acquire: func() func() { return func() {} }},
	}
	draw := func() {
		t.Helper()
		drawExternal(t, r.Renderer, texture)
		if err := p.present(size, 1); err != nil {
			t.Fatal(err)
		}
	}
	draw()
	if p.presented != 1 || p.dev.commits != 1 {
		t.Fatalf("first frame: drawables=%d command buffers=%d, want one of each", p.presented, p.dev.commits)
	}
	for range 8 {
		draw()
	}
	if p.presented != 1 || p.dev.commits != 1 {
		t.Fatalf("unchanged texture: drawables=%d command buffers=%d, want one of each", p.presented, p.dev.commits)
	}
	texture.Gen++
	draw()
	if p.presented != 2 || p.dev.commits != 2 {
		t.Fatalf("updated texture: drawables=%d command buffers=%d, want two of each", p.presented, p.dev.commits)
	}
}
