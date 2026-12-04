//go:build windows && (amd64 || arm64)

package mpv

import (
	"image"
	"testing"
	"unsafe"
)

func TestWindowsSoftwareFrameRetainsPixelsUntilLastReader(t *testing.T) {
	var output windowsOutput
	frame := &output.slots[0]
	if err := frame.resizePixels(image.Pt(17, 9)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(frame.releasePixels)
	if len(frame.pixels) != 9*128 || frame.stride != 128 || uintptr(unsafe.Pointer(&frame.pixels[0]))%64 != 0 {
		t.Fatalf("misaligned software frame: length=%d stride=%d", len(frame.pixels), frame.stride)
	}
	frame.pixels[0] = 0x45

	output.mu.Lock()
	release := output.lease(frame)
	output.stopped = true
	output.releaseSlots()
	output.mu.Unlock()
	if len(frame.pixels) == 0 || frame.pixels[0] != 0x45 {
		t.Fatal("released the software buffer while it still had a reader")
	}
	release()
	if frame.pixels != nil {
		t.Fatal("closing output retained the software buffer after its last reader")
	}
}
