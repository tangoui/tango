package paint

import (
	"image"
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/paintstate"
)

func TestCPUWindowFrameReplacement(t *testing.T) {
	r := NewCPU()
	size := geom.Size{W: 3, H: 2}
	red := color.NRGBA{R: 255, A: 255}
	l := &List{Background: red}
	pixels := image.NewRGBA(image.Rect(0, 0, 6, 4))
	target := func(bounds image.Rectangle) *image.RGBA {
		if bounds != pixels.Bounds() {
			t.Fatalf("target bounds %v, want %v", bounds, pixels.Bounds())
		}
		return pixels
	}
	if !paintstate.UseCPUFrame(r, target, size, 2) {
		t.Fatal("initial window target must invalidate retained pixels")
	}
	if err := r.Render(l, size, 2); err != nil {
		t.Fatal(err)
	}
	if r.Image() != pixels || pixels.RGBAAt(5, 3) != (color.RGBA{R: 255, A: 255}) {
		t.Fatal("render did not fill the borrowed window target")
	}
	if paintstate.UseCPUFrame(r, target, size, 2) {
		t.Fatal("same target invalidated the frame")
	}
	pixels = image.NewRGBA(pixels.Bounds())
	if !paintstate.UseCPUFrame(r, target, size, 2) {
		t.Fatal("same-size replacement must invalidate retained pixels")
	}
	if !paintstate.UseCPUFrame(r, nil, size, 2) || r.Image() != nil {
		t.Fatal("leaving the native path did not drop the borrowed frame")
	}
	if err := r.Render(l, size, 2); err != nil {
		t.Fatal(err)
	}
	if r.Image() == nil || r.Image() == pixels {
		t.Fatal("render did not fall back to a Go image")
	}
}
