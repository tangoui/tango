package paint

import (
	"image"
	"image/draw"
	"math"

	"github.com/tangoui/tango/ui/geom"
)

func (s TextShadow) visible() bool {
	return s.Color.A != 0 && !math.IsNaN(float64(s.X+s.Y)) && !math.IsInf(float64(s.X+s.Y), 0)
}

func (o Text) shadowSilhouette() *Path {
	path := NewPath()
	for _, g := range o.Glyphs {
		if g.Src == nil {
			continue
		}
		outline := g.Src.GlyphPath(g.ID, g.Size)
		if outline == nil || len(outline.Segs) == 0 {
			continue
		}
		if g.Skew != 0 {
			outline = outline.Skewed(g.Skew)
		}
		outline = outline.Transform(geom.Translate(o.Origin.X+g.X, o.Origin.Y+g.Y))
		path.Segs = append(path.Segs, outline.Segs...)
	}
	return path
}

func shadowReach(blur, scale float32) int {
	if BlurSigma(blur/2, scale) == 0 {
		return 1
	}
	return int(math.Ceil(float64(BackdropBlurReach(blur/2, scale)*scale))) + 1
}

// ShadowBounds returns the device-pixel extent of the glyph shadows after m.
func (o Text) ShadowBounds(m geom.Affine, scale float32) image.Rectangle {
	path := o.shadowSilhouette()
	if len(path.Segs) == 0 {
		return image.Rectangle{}
	}
	bounds := path.Bounds()
	var result image.Rectangle
	for _, shadow := range o.Shadows {
		if !shadow.visible() {
			continue
		}
		moved := m.Mul(geom.Translate(shadow.X, shadow.Y)).Bounds(bounds)
		if !finiteRect(moved) || moved.Empty() {
			continue
		}
		px := geom.R(moved.X*scale, moved.Y*scale, moved.W*scale, moved.H*scale)
		result = result.Union(blurOut(px).Inset(-shadowReach(shadow.Blur, m.MaxScale()*scale)))
	}
	return result
}

func (r *CPU) drawTextShadows(o Text) {
	path := o.shadowSilhouette()
	if len(path.Segs) == 0 {
		return
	}
	scale := r.m.MaxScale() * r.scale
	clip := r.clip
	for i := len(o.Shadows) - 1; i >= 0; i-- {
		shadow := o.Shadows[i]
		if !shadow.visible() {
			continue
		}
		moved := path.Transform(r.m.Mul(geom.Translate(shadow.X, shadow.Y)))
		if !finiteRect(moved.Bounds()) {
			continue
		}
		ink := r.devBounds(moved)
		reach := shadowReach(shadow.Blur, scale)
		dst := ink.Inset(-reach).Intersect(clip)
		if dst.Intersect(r.cur.Rect).Empty() {
			continue
		}
		mask, at := r.coverage(moved, dst.Inset(-reach))
		sigma := BlurSigma(shadow.Blur/2, scale)
		if sigma > 0 {
			mask = blurTextMask(mask, at, dst, sigma, reach)
			at = dst.Min
		} else {
			dst = dst.Intersect(mask.Rect.Add(at))
		}
		if dst.Empty() {
			continue
		}
		dst = dst.Intersect(r.cur.Rect)
		offset := dst.Min.Sub(at)
		if r.cmask != nil && !r.clipOpaque(dst) {
			mask = r.clipMask(mask, at, dst)
			offset = image.Point{}
		}
		draw.DrawMask(r.cur, dst, image.NewUniform(shadow.Color), image.Point{}, mask, offset, draw.Over)
	}
}

func blurTextMask(mask *image.Alpha, at image.Point, dst image.Rectangle, sigma float32, reach int) *image.Alpha {
	source := image.NewRGBA(mask.Rect.Add(at))
	draw.Draw(source, source.Rect, mask, image.Point{}, draw.Src)
	dev := geom.R(float32(dst.Min.X), float32(dst.Min.Y), float32(dst.Dx()), float32(dst.Dy()))
	plan, _ := PlanBackdropBlur(dev, sigma, dst, dst.Inset(-reach))
	small := blurBackdrop(source, plan)
	ax := newBlurAxis(dst.Min.X, dst.Max.X, plan.Src.Min.X, plan.Down, small.w)
	ay := newBlurAxis(dst.Min.Y, dst.Max.Y, plan.Src.Min.Y, plan.Down, small.h)
	result := image.NewAlpha(image.Rect(0, 0, dst.Dx(), dst.Dy()))
	for y := range dst.Dy() {
		for x := range dst.Dx() {
			x0, x1, fx := ax.i0[x], ax.i1[x], ax.f[x]
			y0, y1, fy := ay.i0[y], ay.i1[y], ay.f[y]
			a := func(x, y int) float32 { return float32(small.pix[(y*small.w+x)*4+3]) }
			top := a(x0, y0)*(1-fx) + a(x1, y0)*fx
			bottom := a(x0, y1)*(1-fx) + a(x1, y1)*fx
			result.Pix[y*result.Stride+x] = quantize(top*(1-fy) + bottom*fy)
		}
	}
	return result
}
