package paint

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func TestCPUImageSamplingMatchesScalar(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	src := patternedImage(128, 75)
	for y := src.Rect.Min.Y; y < src.Rect.Max.Y; y++ {
		for x := src.Rect.Min.X; x < src.Rect.Max.X; x++ {
			// Include malformed premultiplied pixels and the endpoints of
			// the alpha range, all of which are accepted by the sampler.
			v := rng.Uint32()
			src.SetRGBA(x, y, color.RGBA{R: byte(v), G: byte(v >> 8), B: byte(v >> 16), A: byte(v >> 24)})
		}
	}
	size := geom.Size{W: 260, H: 162}
	for _, scale := range []float32{1, 1.25, 2} {
		for _, clip := range []geom.Radii{{}, geom.Rad(9)} {
			for i, dr := range []geom.Rect{
				geom.R(9, 4, 128, 75),
				geom.R(20.25, -3.5, 169.75, 92.4),
				geom.R(-16.75, 9.75, 215.125, 110.625),
				geom.R(32.5, 50.25, 50.25, 34),
			} {
				g := geom.R(dr.X/scale, dr.Y/scale, dr.W/scale, dr.H/scale)
				dr = geom.R(g.X*scale, g.Y*scale, g.W*scale, g.H*scale)
				op := Image{Img: src, Rect: g}
				if i%2 == 1 {
					op.Radii = geom.Radii{TL: 9, BR: 4}
				}
				background := &List{Background: color.NRGBA{R: 98, G: 178, B: 94, A: 193}}
				got, want := NewCPU(), NewCPU()
				_ = got.Render(background, size, scale)
				_ = want.Render(background, size, scale)
				scissor := PushClip{Rect: geom.R(3.6, 7.7, 155.5, 82.5), Radii: clip}
				got.exec(scissor)
				want.exec(scissor)
				got.image(op)
				w, h := ImageReduction(src.Bounds(), dr.W, dr.H)
				prepared := PrepareImage(src, w, h)
				want.shadeRect(g, op.Radii, func(p geom.Point, _, _ int) [4]float32 {
					if ImageAligned(dr, prepared.Rect.Size()) {
						return ImageTexelF(prepared, p.X-dr.X, p.Y-dr.Y)
					}
					return SampleCatmullRomF(prepared, (p.X-dr.X)/dr.W, (p.Y-dr.Y)/dr.H)
				})
				if !slices.Equal(got.img.Pix, want.img.Pix) {
					for j := range got.img.Pix {
						if got.img.Pix[j] != want.img.Pix[j] {
							x, y := (j%got.img.Stride)/4, j/got.img.Stride
							t.Fatalf("scale %v, clip %+v, image %d pixel (%d,%d) got %v want %v",
								scale, clip, i, x, y, got.img.RGBAAt(x, y), want.img.RGBAAt(x, y))
						}
					}
				}
			}
		}
	}
}

func TestCPUSolidStrokeMatchesScalar(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	size := geom.Size{W: 120, H: 96}
	for _, scale := range []float32{1, 1.25, 2} {
		for i := range 80 {
			rect := geom.R(rng.Float32()*32-12, rng.Float32()*22-12, 9+rng.Float32()*98, 7+rng.Float32()*85)
			rad := geom.Radii{TL: rng.Float32() * 18, TR: rng.Float32() * 5, BR: rng.Float32() * 25}
			if i%3 == 0 {
				rad = geom.Radii{}
			}
			width := float32(i%7+1) / 3
			ink := color.NRGBA{R: 93, G: 228, B: 179, A: 120}
			if i%2 == 0 {
				ink.A = 255
			}
			l := &List{}
			got, want := NewCPU(), NewCPU()
			_ = got.Render(l, size, scale)
			_ = want.Render(l, size, scale)
			clip := PushClip{Rect: geom.R(8.4, 5, 108, 87)}
			if i%5 == 0 {
				clip.Radii = geom.Rad(13)
			}
			got.exec(clip)
			want.exec(clip)
			got.fillRRect(rect, rad, ink)
			dr := geom.R(rect.X*scale, rect.Y*scale, rect.W*scale, rect.H*scale)
			drad := geom.Radii{TL: rad.TL * scale, TR: rad.TR * scale, BR: rad.BR * scale, BL: rad.BL * scale}
			bounds := image.Rect(int(math.Floor(float64(dr.X))), int(math.Floor(float64(dr.Y))),
				int(math.Ceil(float64(dr.Right()))), int(math.Ceil(float64(dr.Bottom())))).Intersect(want.clip).Intersect(want.cur.Rect)
			for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
				for x := bounds.Min.X; x < bounds.Max.X; x++ {
					cov := float64(RRectCoverage(float32(x)+0.5, float32(y)+0.5, dr, drad))
					cov *= float64(want.clipCov(x, y)) / 255
					blendCov(want.cur, x, y, ink, cov)
				}
			}
			if !slices.Equal(got.img.Pix, want.img.Pix) {
				t.Fatalf("scale %v, rounded fill %d differs from scalar coverage", scale, i)
			}
			got.strokeRect(StrokeRect{Rect: rect, Radii: rad, Width: width, Color: ink})
			for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
				for x := bounds.Min.X; x < bounds.Max.X; x++ {
					cov := float64(StrokeCoverage(float32(x)+0.5, float32(y)+0.5, dr, drad, width*scale, nil, 0))
					cov *= float64(want.clipCov(x, y)) / 255
					blendCov(want.cur, x, y, ink, cov)
				}
			}
			if !slices.Equal(got.img.Pix, want.img.Pix) {
				t.Fatalf("scale %v, stroke %d differs from scalar coverage", scale, i)
			}
		}
	}
}
