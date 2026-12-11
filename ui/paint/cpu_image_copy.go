package paint

import (
	"image"
	"unsafe"

	"github.com/tangoui/tango/ui/geom"
)

// copyOpaqueImage handles whole device pixels mapped one-to-one to source
// texels. Check only the sampled portion of the source and check it every
// time: a caller can edit the pixels of an RGBA in place.
func (r *CPU) copyOpaqueImage(src *image.RGBA, dr geom.Rect) bool {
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
	for y := range b.Dy() {
		i := si + y*src.Stride
		row := src.Pix[i : i+width]
		for x := 3; x < len(row); x += 4 {
			if row[x] != 255 {
				return false
			}
		}
	}
	di := dst.PixOffset(b.Min.X, b.Min.Y)
	for range b.Dy() {
		copy(dst.Pix[di:di+width], src.Pix[si:si+width])
		di += dst.Stride
		si += src.Stride
	}
	return true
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
