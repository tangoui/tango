package paint

import (
	"image"

	"github.com/tangoui/tango/ui/geom"
)

type imageFilterColumn struct {
	offsets [4]int
	weights [4]float32
}

type imageFilterScratch struct {
	columns []imageFilterColumn
	pixels  [][4]float32
}

// drawScaledImage reuses the horizontal Catmull-Rom pass across destination
// scanlines. The scratch holds four source scanlines of horizontal results,
// with no reuse between draws. An image that aliases the destination needs
// the scalar sampler, which sees the writes made by preceding pixels.
func (r *CPU) drawScaledImage(src *image.RGBA, dr geom.Rect, rad geom.Radii) bool {
	b := r.shadeBounds(dr)
	if b.Empty() {
		return true
	}
	width := b.Dx()
	if width < 16 || width > 4096 || b.Dy() < 4 || src.Rect.Dx() > 1<<24 || src.Rect.Dy() > 1<<24 ||
		imagePixelsOverlap(src, r.cur) {
		return false
	}
	s := r.scale
	drad := geom.Radii{TL: rad.TL * s, TR: rad.TR * s, BR: rad.BR * s, BL: rad.BL * s}
	scratch := &r.filter
	if cap(scratch.columns) < width {
		scratch.columns = make([]imageFilterColumn, width)
		scratch.pixels = make([][4]float32, 4*width)
	}
	columns := scratch.columns[:width]
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	for i := range columns {
		x := float32(b.Min.X+i) + 0.5
		x0, _, weights, _ := catmullRomGrid((x-dr.X)/dr.W, 0, float32(sw), 1)
		columns[i].weights = weights
		for tap := range 4 {
			columns[i].offsets[tap] = 4 * filterIndex(x0-1+float32(tap), sw)
		}
	}
	cachedY := [4]int{-1, -1, -1, -1}
	var rows [4][][4]float32
	for y := b.Min.Y; y < b.Max.Y; y++ {
		py := float32(y) + 0.5
		_, y0, _, weights := catmullRomGrid(0, (py-dr.Y)/dr.H, 1, float32(sh))
		for tap := range rows {
			sourceY := filterIndex(y0-1+float32(tap), sh)
			slot := sourceY % len(cachedY)
			row := scratch.pixels[slot*width : (slot+1)*width]
			if cachedY[slot] != sourceY {
				cachedY[slot] = sourceY
				sourceRow := src.Pix[sourceY*src.Stride : sourceY*src.Stride+4*sw]
				filterImageRow(row, sourceRow, columns)
			}
			rows[tap] = row
		}
		for i := range columns {
			x := b.Min.X + i
			px := float32(x) + 0.5
			cov := RRectCoverage(px, py, dr, drad)
			if cov > 0 && r.cmask != nil {
				cov = cov * float32(r.clipCov(x, y)) / 255
			}
			if cov <= 0 {
				continue
			}
			c := scale4(rows[0][i], weights[0])
			c = add4(c, scale4(rows[1][i], weights[1]))
			c = add4(c, scale4(rows[2][i], weights[2]))
			c = add4(c, scale4(rows[3][i], weights[3]))
			a := clampF(c[3], 0, 1)
			color := [4]float32{clampF(c[0], 0, a), clampF(c[1], 0, a), clampF(c[2], 0, a), a}
			blendPremulF(r.cur, x, y, color, cov)
		}
	}
	return true
}

func filterIndex(x float32, size int) int {
	return texelIndex(clampF(x, 0, float32(size)-1), size)
}

func filterImageRow(dst [][4]float32, src []byte, columns []imageFilterColumn) {
	for i, column := range columns {
		pos, w := column.offsets, column.weights
		c := scale4(filterTexel(src, pos[0]), w[0])
		c = add4(c, scale4(filterTexel(src, pos[1]), w[1]))
		c = add4(c, scale4(filterTexel(src, pos[2]), w[2]))
		dst[i] = add4(c, scale4(filterTexel(src, pos[3]), w[3]))
	}
}

func filterTexel(row []byte, offset int) [4]float32 {
	p := row[offset : offset+4 : offset+4]
	return [4]float32{float32(p[0]) / 255, float32(p[1]) / 255, float32(p[2]) / 255, float32(p[3]) / 255}
}
