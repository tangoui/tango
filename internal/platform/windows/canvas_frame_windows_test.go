//go:build windows && (amd64 || arm64)

package windows

import (
	"image"
	"image/color"
	"runtime"
	"testing"
)

func TestCanvasSoftwareFrameBitBlt(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	source := &canvas{inPaint: true}
	destination := &canvas{}
	defer source.destroy()
	defer destination.destroy()
	bounds := image.Rect(0, 0, 2, 2)
	acquire := source.SoftwareFrameTarget()
	frame := acquire(bounds)
	if frame == nil || acquire(bounds) != frame {
		t.Fatal("canvas did not retain its writable DIB")
	}
	if err := destination.ensureDIB(2, 2, false); err != nil {
		t.Fatal(err)
	}
	frame.SetRGBA(0, 0, color.RGBA{R: 0x21, G: 0x52, B: 0x93, A: 255})
	frame.SetRGBA(1, 1, color.RGBA{R: 0x61, G: 0x6a, B: 0xca, A: 255})
	if err := source.Present(frame); err != nil {
		t.Fatal(err)
	}
	source.blit(destination.memDC)
	canvasGdiFlush.Call()
	pixel := canvasGDI32.NewProc("GetPixel")
	if got, _, _ := pixel.Call(destination.memDC, 0, 0); got != 0x935221 {
		t.Fatalf("BitBlt color = %#x, want %#x", got, 0x935221)
	}
	frame = acquire(bounds)
	frame.SetRGBA(1, 1, color.RGBA{R: 0xc8, G: 0x74, B: 0x31, A: 255})
	dirty := image.Rect(1, 1, 2, 2)
	if err := source.PresentDamage(frame, []image.Rectangle{dirty}); err != nil {
		t.Fatal(err)
	}
	if !source.dmg.partial {
		t.Fatal("direct DIB damage lost the partial present path")
	}
	source.blitDamage(destination.memDC, rect{})
	canvasGdiFlush.Call()
	if got, _, _ := pixel.Call(destination.memDC, 1, 1); got != 0x3174c8 {
		t.Fatalf("dirty BitBlt color = %#x, want %#x", got, 0x3174c8)
	}
	source.transparent = true
	if acquire(bounds) != nil {
		t.Fatal("transparent canvas borrowed an opaque DIB")
	}
}
