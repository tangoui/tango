package paint

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"math"
)

// ErrImageFormat is returned by DecodeImage for data that is neither PNG
// nor JPEG.
var ErrImageFormat = errors.New("paint: unsupported image format (want PNG or JPEG)")

// DecodeImage decodes a PNG or JPEG stream (sniffed from its signature)
// with the standard library decoders.
func DecodeImage(r io.Reader) (image.Image, error) {
	br := bufio.NewReader(r)
	head, _ := br.Peek(8)
	switch {
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		return png.Decode(br)
	case bytes.HasPrefix(head, []byte{0xff, 0xd8, 0xff}):
		return jpeg.Decode(br)
	}
	return nil, ErrImageFormat
}

// ToRGBA returns src as a premultiplied *image.RGBA anchored at 0,0. An
// *image.RGBA that already starts at the origin is returned as is (not
// copied); interpolating premultiplied values avoids dark alpha fringes.
func ToRGBA(src image.Image) *image.RGBA {
	b := src.Bounds()
	if m, ok := src.(*image.RGBA); ok && b.Min == (image.Point{}) {
		return m
	}
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

// ResizeBilinear scales src to w×h with bilinear interpolation. Large
// reductions first halve the source with a 2×2 box filter so that every
// source pixel contributes (no aliasing).
func ResizeBilinear(src image.Image, w, h int) *image.RGBA {
	s := ToRGBA(src)
	b := s.Bounds()
	return Resample(s, 0, 0, float64(b.Dx()), float64(b.Dy()), w, h)
}

// Resample maps the source rectangle (sx, sy, sw, sh), in pixels of src's
// bounds relative to its top-left corner, onto a new w×h image with
// bilinear filtering (pixel centres aligned, edges clamped, large
// reductions prefiltered like ResizeBilinear). It crops and scales in one
// pass, e.g. for "cover" image fitting.
func Resample(src image.Image, sx, sy, sw, sh float64, w, h int) *image.RGBA {
	s := ToRGBA(src)
	w, h = max(1, w), max(1, h)
	for sw/float64(w) > 2 && sh/float64(h) > 2 && s.Bounds().Dx() > 1 && s.Bounds().Dy() > 1 {
		s = halve(s)
		sx, sy, sw, sh = sx/2, sy/2, sw/2, sh/2
	}
	srcW, srcH := s.Bounds().Dx(), s.Bounds().Dy()
	d := image.NewRGBA(image.Rect(0, 0, w, h))
	kx, ky := sw/float64(w), sh/float64(h)
	xi := make([][2]int, w)
	xf := make([]uint32, w)
	for x := 0; x < w; x++ {
		fx := sx + (float64(x)+0.5)*kx - 0.5
		fx = math.Max(0, math.Min(fx, float64(srcW-1)))
		x0 := int(fx)
		xi[x] = [2]int{x0 * 4, min(x0+1, srcW-1) * 4}
		xf[x] = uint32((fx - float64(x0)) * 256)
	}
	if ky > 0 && ky < 1 {
		resampleTaller(d, s, sy, ky, xi, xf)
		return d
	}
	for y := 0; y < h; y++ {
		fy := sy + (float64(y)+0.5)*ky - 0.5
		fy = math.Max(0, math.Min(fy, float64(srcH-1)))
		y0 := int(fy)
		y1 := min(y0+1, srcH-1)
		wy := uint32((fy - float64(y0)) * 256)
		r0 := s.Pix[y0*s.Stride:]
		r1 := s.Pix[y1*s.Stride:]
		out := d.Pix[y*d.Stride:]
		for x := 0; x < w; x++ {
			a, b := xi[x][0], xi[x][1]
			wx := xf[x]
			for c := 0; c < 4; c++ {
				top := uint32(r0[a+c])*(256-wx) + uint32(r0[b+c])*wx
				bot := uint32(r1[a+c])*(256-wx) + uint32(r1[b+c])*wx
				out[x*4+c] = uint8((top*(256-wy) + bot*wy + 32768) >> 16)
			}
		}
	}
	return d
}

// resampleTaller shares the horizontal interpolation of each source row
// across the output rows that use it. Keep the unrounded values so the
// final rounding is identical to doing the two interpolations together.
func resampleTaller(dst, src *image.RGBA, sy, ky float64, xi [][2]int, xf []uint32) {
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	srcH := src.Bounds().Dy()
	// Two 8-bit channels fit in separate 32-bit lanes of one word. Even
	// after both interpolation passes and rounding, neither lane carries.
	rows := make([][2]uint64, 2*w)
	top, bottom := rows[:w], rows[w:]
	topY, bottomY := -1, -1
	horizontal := func(out [][2]uint64, y int) {
		s := src.Pix[y*src.Stride:]
		for x, pair := range xi {
			left := s[pair[0]:][:4]
			right := s[pair[1]:][:4]
			wx := uint64(xf[x])
			lrg := uint64(left[0]) | uint64(left[1])<<32
			rrg := uint64(right[0]) | uint64(right[1])<<32
			lba := uint64(left[2]) | uint64(left[3])<<32
			rba := uint64(right[2]) | uint64(right[3])<<32
			out[x] = [2]uint64{lrg*(256-wx) + rrg*wx, lba*(256-wx) + rba*wx}
		}
	}
	for y := range h {
		fy := sy + (float64(y)+0.5)*ky - 0.5
		fy = math.Max(0, math.Min(fy, float64(srcH-1)))
		y0 := int(fy)
		y1 := min(y0+1, srcH-1)
		wy := uint64((fy - float64(y0)) * 256)
		if y0 != topY {
			if y0 == bottomY {
				top, bottom = bottom, top
				bottomY = topY
			} else {
				horizontal(top, y0)
			}
			topY = y0
		}
		below := top
		if y1 != y0 {
			if y1 != bottomY {
				horizontal(bottom, y1)
				bottomY = y1
			}
			below = bottom
		}
		out := dst.Pix[y*dst.Stride:][:w*4]
		const round = 32768 | 32768<<32
		for x, a := range top {
			b := below[x]
			pixel := out[x*4:][:4]
			rg := a[0]*(256-wy) + b[0]*wy + round
			ba := a[1]*(256-wy) + b[1]*wy + round
			pixel[0], pixel[1] = uint8(rg>>16), uint8(rg>>48)
			pixel[2], pixel[3] = uint8(ba>>16), uint8(ba>>48)
		}
	}
}

// halve downsamples by two with a box filter. Resample calls it when
// both source dimensions are at least two.
func halve(s *image.RGBA) *image.RGBA {
	w, h := s.Rect.Dx()/2, s.Rect.Dy()/2
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		top := s.Pix[(2*y)*s.Stride:][:8*w]
		bottom := s.Pix[(2*y+1)*s.Stride:][:8*w]
		out := dst.Pix[y*dst.Stride:][:4*w]
		for x := range w {
			a := binary.LittleEndian.Uint64(top[x*8:])
			b := binary.LittleEndian.Uint64(bottom[x*8:])
			// Alternate channels occupy separate 16-bit lanes.
			const mask = 0x00ff00ff00ff00ff
			rb := (a & mask) + (b & mask)
			ga := ((a >> 8) & mask) + ((b >> 8) & mask)
			pixel := averagePixelPair(rb) | averagePixelPair(ga)<<8
			binary.LittleEndian.PutUint32(out[x*4:], pixel)
		}
	}
	return dst
}

func averagePixelPair(pairs uint64) uint32 {
	// Sum the two column pairs, round and divide each lane by four.
	const mask, round = 0x00ff00ff, 0x00020002
	return ((uint32(pairs) + uint32(pairs>>32) + round) >> 2) & mask
}

// Orient mirrors src (flipX horizontally, flipY vertically) and then
// rotates it by quarter turns clockwise (negative = counter-clockwise),
// losslessly. With nothing to do it returns ToRGBA(src).
func Orient(src image.Image, quarter int, flipX, flipY bool) *image.RGBA {
	s := ToRGBA(src)
	quarter = ((quarter % 4) + 4) % 4
	if quarter == 0 && !flipX && !flipY {
		return s
	}
	sw, sh := s.Bounds().Dx(), s.Bounds().Dy()
	dw, dh := sw, sh
	if quarter%2 == 1 {
		dw, dh = sh, sw
	}
	d := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			fx, fy := x, y
			if flipX {
				fx = sw - 1 - x
			}
			if flipY {
				fy = sh - 1 - y
			}
			var tx, ty int
			switch quarter {
			case 0:
				tx, ty = fx, fy
			case 1:
				tx, ty = sh-1-fy, fx
			case 2:
				tx, ty = sw-1-fx, sh-1-fy
			case 3:
				tx, ty = fy, sw-1-fx
			}
			copy(d.Pix[ty*d.Stride+tx*4:ty*d.Stride+tx*4+4], s.Pix[y*s.Stride+x*4:y*s.Stride+x*4+4])
		}
	}
	return d
}
