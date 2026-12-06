package windowvideotest

import (
	"image"
	"image/color"
	"testing"

	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

type videoSession struct{ close func() }

func (s videoSession) Close() { s.close() }

// WindowVideo compares a native upload with the same frame drawn by paint.CPU.
// Lose simulates removal after the renderer has cached the latest generation.
func WindowVideo(t *testing.T, device gpu.Device, upload func(paint.WindowVideoContext, paint.WindowVideoTarget, *image.RGBA) error,
	read func() (*image.RGBA, error), lose func(), closeDevice func()) {
	t.Helper()
	var opened, drawn, closed, released int
	var ctx paint.WindowVideoContext
	source := &paint.WindowVideoSource{Open: func(c paint.WindowVideoContext) (paint.WindowVideoSession, error) {
		opened++
		ctx = c
		return videoSession{func() { closed++ }}, nil
	}}
	r := gpu.NewRenderer(device)
	r.SetVerify(false)
	for i, size := range []image.Point{image.Pt(16, 12), image.Pt(16, 12), image.Pt(20, 14)} {
		img := image.NewRGBA(image.Rectangle{Max: size})
		for y := range size.Y {
			for x := range size.X {
				c := color.RGBA{R: 196, A: 255}
				if y >= size.Y/2 {
					c = color.RGBA{G: 124, A: 255}
				}
				img.SetRGBA(x, y, c)
			}
		}
		v := &paint.WindowVideoFrame{Source: source, Draw: func(_ paint.WindowVideoSession, target paint.WindowVideoTarget) error {
			drawn++
			return upload(ctx, target, img)
		}, Acquire: func() func() { return func() { released++ } }, CPU: func(string) *image.RGBA { return img }}
		var list paint.List
		list.Fill(geom.R(0, 0, 28, 24), geom.Radii{}, color.NRGBA{B: 100, A: 255})
		list.Clip(geom.R(4, 4, 16, 14), geom.Radii{})
		list.External(paint.ExternalTexture{Video: v, W: size.X, H: size.Y, Gen: 1, Rect: geom.R(2, 2, float32(size.X), float32(size.Y))})
		list.Pop()
		list.Fill(geom.R(6, 6, 8, 8), geom.Radii{}, color.NRGBA{B: 220, A: 127})
		canvas := geom.Size{W: 28, H: 24}
		if err := r.Render(&list, canvas, 1); err != nil {
			t.Fatal(err)
		}
		got, err := read()
		if err != nil {
			t.Fatal(err)
		}
		cpu := paint.NewCPU()
		if err := cpu.Render(&list, canvas, 1); err != nil {
			t.Fatal(err)
		}
		for p, x := range got.Pix {
			y := cpu.Image().Pix[p]
			if max(x, y)-min(x, y) > 1 {
				t.Fatalf("frame %d byte %d got=%d want=%d", i, p, x, y)
			}
		}
	}
	if opened != 2 || drawn != 2 || closed != 1 || released != 2 {
		t.Fatalf("opened=%d drawn=%d closed=%d released=%d", opened, drawn, closed, released)
	}
	lose()
	closeDevice()
	if closed != 2 {
		t.Fatalf("closed=%d after device loss", closed)
	}
}
