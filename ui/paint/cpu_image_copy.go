package paint

import (
	"image"
	"unsafe"

	"github.com/tangoui/tango/ui/geom"
)

// drawAlignedImage handles whole device pixels mapped one-to-one to source
// texels, with full pixel coverage. Read the source every time because the
// caller can edit the pixels of an RGBA in place.
func (r *CPU) drawAlignedImage(src *image.RGBA, dr geom.Rect) bool {
	// At large float32 coordinates the sampling path may lose the half
	// pixel in a center coordinate or round at the coverage edges.
	const limit = 1 << 20
	if dr.X < -limit || dr.Y < -limit || dr.Right() > limit || dr.Bottom() > limit {
		return false
	}
	at := image.Pt(int(dr.X), int(dr.Y))
	bounds := image.Rectangle{Min: at, Max: at.Add(src.Rect.Size())}
	dst := r.cur
	if imagePixelsOverlap(src, dst) {
		return false // sampling observes the preceding writes to the target
	}
	b := bounds.Intersect(r.clip).Intersect(dst.Rect)
	if b.Empty() {
		return true
	}
	sp := b.Min.Sub(at).Add(src.Rect.Min)
	si := src.PixOffset(sp.X, sp.Y)
	width := b.Dx() * 4
	di := dst.PixOffset(b.Min.X, b.Min.Y)
	for range b.Dy() {
		srcRow := src.Pix[si : si+width]
		dstRow := dst.Pix[di : di+width]
		x := 0
		for x < width && srcRow[x+3] == 255 {
			x += 4
		}
		copy(dstRow[:x], srcRow[:x])
		blendAlignedRow(dstRow[x:], srcRow[x:])
		di += dst.Stride
		si += src.Stride
	}
	return true
}

// With full coverage, rounding the float source-over expression to RGBA8
// is equivalent to rounding dst*(255-alpha)/255 and adding the clamped
// source byte. The denominator is odd, so the exact value is at least
// 1/510 away from a half-integer, beyond float32's error here.
func blendAlignedRow(dst, src []byte) {
	for i := 0; i < len(src); i += 4 {
		s, d := src[i:i+4:i+4], dst[i:i+4:i+4]
		alpha := s[3]
		if alpha == 0 {
			continue
		}
		if alpha == 255 {
			copy(d, s)
			continue
		}
		inv := 255 - uint32(alpha)
		for k := range 4 {
			d[k] = min(alpha, s[k]) + uint8((uint32(d[k])*inv+127)/255)
		}
	}
}

// imagePixelsOverlap also catches distinct subimages that share storage.
func imagePixelsOverlap(a, b *image.RGBA) bool {
	if len(a.Pix) == 0 || len(b.Pix) == 0 {
		return false
	}
	startA := uintptr(unsafe.Pointer(unsafe.SliceData(a.Pix)))
	startB := uintptr(unsafe.Pointer(unsafe.SliceData(b.Pix)))
	return startA < startB+uintptr(len(b.Pix)) && startB < startA+uintptr(len(a.Pix))
}
