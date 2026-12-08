package paint

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"math/rand"
	"testing"
)

func rampImage(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.SetRGBA(x, y, color.RGBA{uint8(x * 255 / max(1, w-1)), uint8(y * 255 / max(1, h-1)), 0, 255})
		}
	}
	return m
}

// Moved from ui (the image widget's former private copies).
func TestResizeBilinearIdentityAndReduction(t *testing.T) {
	g := rampImage(16, 8)
	if id := ResizeBilinear(g, 16, 8); !bytes.Equal(id.Pix, g.Pix) {
		t.Fatal("identity resize changed pixels")
	}
	sm := ResizeBilinear(rampImage(256, 256), 10, 10)
	prev := -1
	for x := 0; x < 10; x++ {
		v := int(sm.RGBAAt(x, 5).R)
		if v < prev {
			t.Fatalf("not monotonic at %d", x)
		}
		prev = v
	}
	if r := sm.RGBAAt(0, 0).R; r > 30 {
		t.Fatalf("left edge too bright: %d", r)
	}
	if r := sm.RGBAAt(9, 0).R; r < 225 {
		t.Fatalf("right edge too dark: %d", r)
	}
}

func TestResampleTallerMatchesBilinearPixels(t *testing.T) {
	src := image.NewRGBA(image.Rect(3, 5, 12, 11))
	for y := src.Rect.Min.Y; y < src.Rect.Max.Y; y++ {
		for x := src.Rect.Min.X; x < src.Rect.Max.X; x++ {
			a := uint8(60 + 7*x + 4*y)
			src.SetRGBA(x, y, color.RGBA{R: a / 2, G: uint8(3 * y), B: uint8(4 * x), A: a})
		}
	}
	src.SetRGBA(src.Rect.Min.X, src.Rect.Min.Y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	for _, crop := range [][4]float64{{0, 0, 9, 6}, {1.2, 2.3, 6.1, 2.4}, {-0.4, -0.1, 10, 7}} {
		const w, h = 18, 25
		got := Resample(src, crop[0], crop[1], crop[2], crop[3], w, h)
		axis := func(start, length float64, i, n, sourceSize int) (int, int, uint32) {
			p := start + (float64(i)+0.5)*(length/float64(n)) - 0.5
			p = math.Max(0, math.Min(p, float64(sourceSize-1)))
			lo := int(p)
			return lo, min(lo+1, sourceSize-1), uint32((p - float64(lo)) * 256)
		}
		for y := range h {
			y0, y1, wy := axis(crop[1], crop[3], y, h, src.Rect.Dy())
			for x := range w {
				x0, x1, wx := axis(crop[0], crop[2], x, w, src.Rect.Dx())
				a := src.PixOffset(x0+src.Rect.Min.X, y0+src.Rect.Min.Y)
				b := src.PixOffset(x1+src.Rect.Min.X, y0+src.Rect.Min.Y)
				c := src.PixOffset(x0+src.Rect.Min.X, y1+src.Rect.Min.Y)
				d := src.PixOffset(x1+src.Rect.Min.X, y1+src.Rect.Min.Y)
				for k := range 4 {
					top := uint32(src.Pix[a+k])*(256-wx) + uint32(src.Pix[b+k])*wx
					bottom := uint32(src.Pix[c+k])*(256-wx) + uint32(src.Pix[d+k])*wx
					want := uint8((top*(256-wy) + bottom*wy + 32768) >> 16)
					if actual := got.Pix[got.PixOffset(x, y)+k]; actual != want {
						t.Fatalf("crop %v pixel (%d,%d) channel %d = %d, want %d", crop, x, y, k, actual, want)
					}
				}
			}
		}
	}
}

func TestOrientBoundsAndFlip(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	src.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
	if r := Orient(src, 1, false, false); r.Bounds().Dx() != 2 || r.Bounds().Dy() != 3 || r.RGBAAt(1, 0).R != 255 {
		t.Fatalf("rotate 90: %v", r.Bounds())
	}
	if r := Orient(src, -1, false, false); r.RGBAAt(0, 2).R != 255 {
		t.Fatal("rotate -90 misplaced pixel")
	}
	if f := Orient(src, 0, true, false); f.RGBAAt(2, 0).R != 255 {
		t.Fatal("flipX misplaced pixel")
	}
	if f := Orient(src, 0, false, true); f.RGBAAt(0, 1).R != 255 {
		t.Fatal("flipY misplaced pixel")
	}
}

func TestResampleMatchesScalarPixels(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 45, 39))
	rng := rand.New(rand.NewSource(5))
	for y := range 39 {
		for x := range 45 {
			a := rng.Intn(256)
			src.SetRGBA(x, y, color.RGBA{R: uint8(rng.Intn(a + 1)), G: uint8(rng.Intn(a + 1)), B: uint8(rng.Intn(a + 1)), A: uint8(a)})
		}
	}
	// Keep the origin, odd dimensions, and a stride larger than the crop.
	crop := src.SubImage(image.Rect(0, 0, 41, 35)).(*image.RGBA)
	for _, tc := range []struct {
		name           string
		w, h           int
		sx, sy, sw, sh float64
	}{
		{"identity", 41, 35, 0, 0, 41, 35},
		{"one_axis", 60, 21, -0.4, 0.8, 42, 33},
		{"fractional", 26, 23, 2.75, 1.5, 34, 32},
		{"one_prefilter_pass", 16, 12, 1.75, -0.25, 38, 35},
		{"multiple_prefilter_passes", 3, 4, -1.25, 2.5, 41, 34},
		{"one_pixel", 1, 1, 0, 0, 41, 35},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Resample(crop, tc.sx, tc.sy, tc.sw, tc.sh, tc.w, tc.h)
			want := scalarResample(crop, tc.sx, tc.sy, tc.sw, tc.sh, tc.w, tc.h)
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Fatalf("RGBA pixels differ for %s", tc.name)
			}
		})
	}
}

func scalarResample(src *image.RGBA, sx, sy, sw, sh float64, w, h int) *image.RGBA {
	for sw/float64(w) > 2 && sh/float64(h) > 2 && src.Rect.Dx() > 1 && src.Rect.Dy() > 1 {
		dst := image.NewRGBA(image.Rect(0, 0, src.Rect.Dx()/2, src.Rect.Dy()/2))
		for y := range dst.Rect.Dy() {
			for x := range dst.Rect.Dx() {
				a := src.PixOffset(2*x, 2*y)
				b := src.PixOffset(2*x, 2*y+1)
				d := dst.PixOffset(x, y)
				for c := range 4 {
					sum := int(src.Pix[a+c]) + int(src.Pix[a+4+c]) + int(src.Pix[b+c]) + int(src.Pix[b+4+c])
					dst.Pix[d+c] = uint8((sum + 2) / 4)
				}
			}
		}
		src = dst
		sx, sy, sw, sh = sx/2, sy/2, sw/2, sh/2
	}
	axis := func(start, scale float64, pixel, length int) (int, int, int) {
		p := max(0, min(start+(float64(pixel)+0.5)*scale-0.5, float64(length-1)))
		i := int(p)
		return i, min(i+1, length-1), int(256 * (p - float64(i)))
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		y0, y1, wy := axis(sy, sh/float64(h), y, src.Rect.Dy())
		for x := range w {
			x0, x1, wx := axis(sx, sw/float64(w), x, src.Rect.Dx())
			a, b := src.PixOffset(x0, y0), src.PixOffset(x1, y0)
			c, d := src.PixOffset(x0, y1), src.PixOffset(x1, y1)
			o := dst.PixOffset(x, y)
			for i := range 4 {
				top := int(src.Pix[a+i])*(256-wx) + int(src.Pix[b+i])*wx
				bottom := int(src.Pix[c+i])*(256-wx) + int(src.Pix[d+i])*wx
				dst.Pix[o+i] = uint8((top*(256-wy) + bottom*wy + 32768) >> 16)
			}
		}
	}
	return dst
}
