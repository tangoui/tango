package paint

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func patternedImage(w, h int) *image.RGBA {
	// Use a subimage with a nonzero origin and stride wider than the image.
	src := image.NewRGBA(image.Rect(4, 7, w+12, h+12))
	for y := src.Rect.Min.Y; y < src.Rect.Max.Y; y++ {
		for x := src.Rect.Min.X; x < src.Rect.Max.X; x++ {
			src.SetRGBA(x, y, color.RGBA{R: uint8(x * 41), G: uint8(y * 73), B: uint8(x * y), A: 255})
		}
	}
	return src.SubImage(image.Rect(6, 8, w+6, h+8)).(*image.RGBA)
}

func TestCPUImageCopyMatchesSampling(t *testing.T) {
	bg := color.NRGBA{R: 30, G: 60, B: 200, A: 183}
	for _, tc := range []struct {
		name        string
		clip        geom.Radii
		rad         geom.Radii
		m           geom.Affine
		rect        geom.Rect
		transparent bool
	}{
		{name: "aligned", m: geom.Identity(), rect: geom.R(3, 2, 12, 8)},
		{name: "transparent", m: geom.Identity(), rect: geom.R(3, 2, 12, 8), transparent: true},
		{name: "rounded image", m: geom.Identity(), rect: geom.R(3, 2, 12, 8), rad: geom.Rad(3)},
		{name: "rounded clip", m: geom.Identity(), rect: geom.R(3, 2, 12, 8), clip: geom.Rad(4)},
		{name: "fractional", m: geom.Identity(), rect: geom.R(3.25, 2, 12, 8)},
		{name: "uniform device alignment", m: geom.Scale(2, 2), rect: geom.R(1.5, 1, 6, 4)},
		{name: "integer upscale", m: geom.Scale(2, 2), rect: geom.R(1.5, 1, 12, 8)},
		{name: "rotated", m: geom.Translate(4, 2).Mul(geom.Rotate(0.29)), rect: geom.R(0, 0, 12, 8)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := patternedImage(12, 8)
			if tc.transparent {
				src.Rect = src.Rect.Sub(src.Rect.Min)
			}
			size := geom.Size{W: 32, H: 26}
			clip := PushClip{Rect: geom.R(5, 3, 12, 11), Radii: tc.clip}
			op := Image{Img: src, Rect: tc.rect, Radii: tc.rad}
			l := &List{Background: bg, Ops: []Op{clip, PushTransform{tc.m}, op, Pop{}, Pop{}}}
			cpu := NewCPU()
			// Reuse the image pointer and change one visible pixel between
			// renders. Direct RGBA sampling sees caller edits immediately.
			for frame := range 2 {
				if tc.transparent && frame == 1 {
					src.SetRGBA(src.Rect.Min.X+4, src.Rect.Min.Y+3, color.RGBA{R: 55, B: 35, A: 73})
				}
				if err := cpu.Render(l, size, 1); err != nil {
					t.Fatal(err)
				}
				ref := NewCPU()
				_ = ref.Render(&List{Background: bg}, size, 1)
				ref.exec(clip)
				ref.exec(PushTransform{tc.m})
				switch {
				case !tc.m.AxisAligned():
					ref.imageTransformed(op)
				default:
					g := tc.m.Bounds(tc.rect)
					radii := tc.rad
					ref.shadeRect(g, radii, func(p geom.Point, _, _ int) [4]float32 {
						if ImageAligned(g, src.Rect.Size()) {
							return ImageTexelF(src, p.X-g.X, p.Y-g.Y)
						}
						return SampleCatmullRomF(src, (p.X-g.X)/g.W, (p.Y-g.Y)/g.H)
					})
				}
				if !slices.Equal(cpu.Image().Pix, ref.Image().Pix) {
					t.Fatalf("frame %d differs from sampling", frame)
				}
			}
		})
	}
}

func BenchmarkCPUImageAlignedOpaque(b *testing.B) {
	src := patternedImage(1000, 800)
	l := &List{Ops: []Op{Image{Img: src, Rect: geom.R(20, 32, 1000, 800)}}}
	r := NewCPU()
	size := geom.Size{W: 1400, H: 900}
	if err := r.Render(l, size, 1); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = r.Render(l, size, 1)
	}
}

func TestCPUAlignedImageAliasingTarget(t *testing.T) {
	r := NewCPU()
	size := geom.Size{W: 12, H: 4}
	if err := r.Render(&List{}, size, 1); err != nil {
		t.Fatal(err)
	}
	src := r.Image().SubImage(image.Rect(0, 0, 8, 1)).(*image.RGBA)
	l := &List{}
	first := color.NRGBA{R: 160, A: 255}
	l.Fill(geom.R(0, 0, 1, 1), geom.Radii{}, first)
	l.Fill(geom.R(1, 0, 7, 1), geom.Radii{}, color.NRGBA{G: 225, A: 255})
	l.DrawImage(src, geom.R(1, 0, 8, 1), geom.Radii{})
	if err := r.Render(l, size, 1); err != nil {
		t.Fatal(err)
	}
	for x := 1; x <= 8; x++ {
		if got, want := r.Image().RGBAAt(x, 0), (color.RGBA{R: 160, A: 255}); got != want {
			t.Fatalf("pixel %d = %v, want %v from the preceding source pixel", x, got, want)
		}
	}
}
