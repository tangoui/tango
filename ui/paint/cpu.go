package paint

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/paintstate"
	"golang.org/x/image/vector"
)

// CPU is the pure-Go reference renderer. It is not safe for concurrent use.
type CPU struct {
	img                                                                     *image.RGBA
	windowFrame                                                             bool
	scale                                                                   float32
	size                                                                    geom.Size
	background                                                              color.NRGBA
	frameScale                                                              float32
	frameGamma                                                              float64
	scrollLayers                                                            map[uint64]*cpuScrollLayer
	repaintPixels, repaintCommands                                          int
	animationLayers                                                         map[uint64]*cpuAnimationLayer
	animationBudget, animationBytes, animationReplayOps, animationEvictions int
	animationUse                                                            uint64
	z                                                                       vector.Rasterizer

	stack      []layer
	groups     []*image.RGBA // free opacity targets, bounded by groupCacheBytes
	groupBytes int
	cur        *image.RGBA
	clip       image.Rectangle
	frame      image.Rectangle // the frame's device pixels (a BackdropBlur's edges)
	// cmask is the coverage of the active rounded clips (their product),
	// origin 0,0, placed at cmaskAt; nil when none is active. It covers
	// clip. Every drawing op multiplies its own coverage by it, exactly as
	// the GPU renderer multiplies clip coverage into each instance.
	cmask   *image.Alpha
	cmaskAt image.Point
	m       geom.Affine // current logical transform (PushTransform)
	ident   bool        // m is the identity: the fast paths apply

	imgs   map[imgCacheKey]*imgCacheEntry // sources prepared for transformed images
	filter imageFilterScratch

	glyphs  map[glyphKey]*glyphMask
	shadows map[shadowKey]*image.Alpha
	gen     uint32

	// TextGamma < 1 thickens glyph coverage slightly (closer to native
	// rasterizers). 1 is linear coverage.
	TextGamma float64
	gammaLUT  [256]uint8
	lutFor    float64
}

type layer struct {
	target  *image.RGBA
	clip    image.Rectangle
	alpha   float32
	mask    *image.Alpha // group composite mask anchored at maskAt (enclosing rounded clips)
	maskAt  image.Point
	isGroup bool // composite target onto parent on pop
	// the rounded-clip coverage to restore on pop
	cmask   *image.Alpha
	cmaskAt image.Point
	// the transform to restore on pop
	m     geom.Affine
	ident bool
}

type glyphKey struct {
	src  GlyphSource
	id   uint32
	size float32
	subx uint8
	skew float32
}

type glyphMask struct {
	mask *image.Alpha
	off  image.Point // mask origin relative to the pen
	gen  uint32
}

type shadowKey struct {
	w, h, r0, r1, r2, r3, sigma int32
}

// NewCPU returns a CPU renderer.
func NewCPU() *CPU {
	return &CPU{glyphs: map[glyphKey]*glyphMask{}, shadows: map[shadowKey]*image.Alpha{}, imgs: map[imgCacheKey]*imgCacheEntry{}, TextGamma: 0.85}
}

// Image returns the last rendered frame (device pixels).
func (r *CPU) Image() *image.RGBA { return r.img }

func cpuFrameBounds(size geom.Size, scale float32) image.Rectangle {
	if scale <= 0 {
		scale = 1
	}
	return image.Rect(0, 0, int(math.Ceil(float64(size.W*scale))), int(math.Ceil(float64(size.H*scale))))
}

func init() {
	paintstate.UseCPUFrame = func(renderer any, target func(image.Rectangle) *image.RGBA, size geom.Size, scale float32) bool {
		r := renderer.(*CPU)
		var img *image.RGBA
		if target != nil {
			img = target(cpuFrameBounds(size, scale))
		}
		if (img == nil && !r.windowFrame) || img == r.img {
			return false
		}
		r.img, r.windowFrame = img, img != nil
		r.cur = nil
		r.groups, r.groupBytes = nil, 0
		r.clearAnimations()
		return true
	}
}

// Render rasterizes l into an internal RGBA of ceil(size*scale) pixels.
func (r *CPU) Render(l *List, size geom.Size, scale float32) error {
	if scale <= 0 {
		scale = 1
	}
	bounds := cpuFrameBounds(size, scale)
	if r.img == nil || r.img.Rect != bounds ||
		r.frameScale != scale || r.frameGamma != r.TextGamma {
		r.clearAnimations()
	}
	if r.img == nil || r.img.Rect != bounds {
		r.img = image.NewRGBA(bounds)
		r.windowFrame = false
		r.groups, r.groupBytes = nil, 0
	}
	r.prepare(scale)
	r.size, r.background = size, l.Background
	r.frameScale, r.frameGamma = scale, r.TextGamma
	r.gen++
	r.scrollLayers = nil
	if slices.ContainsFunc(l.Ops, isLayerOp) {
		r.scrollLayers = r.scanScrollLayers(l)
		var flat List
		FlattenLayersExcept(&flat, l, nil, animationKind)
		l = &flat
	}
	r.repaintPixels, r.repaintCommands = 0, 0
	r.animationReplayOps = 0
	r.drawFrame(l, r.img)
	r.trimCaches()
	return nil
}

// trimCaches evicts glyphs unused for a while and resets an oversized shadow
// cache to bound memory.
func (r *CPU) trimCaches() {
	if len(r.glyphs) > 4096 {
		for k, g := range r.glyphs {
			if r.gen-g.gen > 30 {
				delete(r.glyphs, k)
			}
		}
	}
	if len(r.shadows) > 256 {
		r.shadows = map[shadowKey]*image.Alpha{}
	}
	for k, e := range r.imgs {
		if r.gen-e.gen > 30 {
			delete(r.imgs, k)
		}
	}
}

// prepare sets the device scale, dropping the scale-dependent caches when it
// changes, and builds the text gamma table for the current TextGamma.
func (r *CPU) prepare(scale float32) {
	if r.scale != scale {
		r.glyphs = map[glyphKey]*glyphMask{}
		r.shadows = map[shadowKey]*image.Alpha{}
	}
	r.scale = scale
	if r.lutFor != r.TextGamma {
		for i := range r.gammaLUT {
			r.gammaLUT[i] = uint8(math.Round(math.Pow(float64(i)/255, r.TextGamma) * 255))
		}
		r.lutFor = r.TextGamma
	}
}

// BeginFrame starts a frame for a caller that draws through RenderRegion
// and GlyphMask instead of Render (GPU renderers): it sets the device scale
// (dropping the scale-dependent caches when it changes) and counts one frame
// for evicting cached glyphs and images, as each Render call does. Call it
// once per frame, before the frame's RenderRegion and GlyphMask calls.
func (r *CPU) BeginFrame(scale float32) {
	if scale <= 0 {
		scale = 1
	}
	r.prepare(scale)
	r.gen++
	r.trimCaches()
}

// RenderRegion draws only ops onto a transparent image whose Bounds() is
// region (device pixels). Op coordinates stay absolute logical coordinates,
// so the result equals the region of a full Render of the same ops on a
// transparent background. Unbalanced Push ops are closed at the end and
// extra Pops are ignored, as in Render. It does not change Image().
//
// GPU renderers use it to rasterize the commands they do not draw natively
// (strokes, shadows, paths, gradients, images, opacity groups) as patches.
// It does not count as a frame for cache eviction: call BeginFrame once per
// frame, so the patches of one frame do not age each other's glyphs.
func (r *CPU) RenderRegion(ops []Op, region image.Rectangle, scale float32) *image.RGBA {
	return r.RenderRegionInto(nil, ops, region, scale)
}

// RenderRegionInto is RenderRegion drawing into dst when dst's bounds are
// exactly region: dst is cleared and reused, so a caller that redraws the
// same region every frame does not allocate a new raster each time. A nil
// dst or one of other bounds gets a fresh image, as RenderRegion does.
func (r *CPU) RenderRegionInto(dst *image.RGBA, ops []Op, region image.Rectangle, scale float32) *image.RGBA {
	if scale <= 0 {
		scale = 1
	}
	r.prepare(scale)
	if dst == nil || dst.Rect != region {
		dst = image.NewRGBA(region)
	} else {
		clear(dst.Pix)
	}
	saveCur, saveClip, saveStack, saveMask, saveMaskAt := r.cur, r.clip, r.stack, r.cmask, r.cmaskAt
	saveM, saveIdent, saveFrame := r.m, r.ident, r.frame
	r.cur, r.clip, r.stack, r.cmask, r.frame = dst, region, nil, nil, region
	r.m, r.ident = geom.Identity(), true
	r.replay(ops)
	r.cur, r.clip, r.stack, r.cmask, r.cmaskAt = saveCur, saveClip, saveStack, saveMask, saveMaskAt
	r.m, r.ident, r.frame = saveM, saveIdent, saveFrame
	return dst
}

// GlyphMask returns the coverage mask of g rasterized at deviceSize pixels
// with sub-pixel x bucket sub (0..3, quarter pixels; see GlyphPlacement),
// with TextGamma applied (a GlyphRasterizer source supplies its own mask,
// gamma included), exactly as Render draws it. off is the mask's
// top-left relative to the device pen position. A nil mask means the glyph
// is empty (space) or too large. Masks are cached and shared: do not modify.
func (r *CPU) GlyphMask(g Glyph, deviceSize float32, sub uint8) (mask *image.Alpha, off image.Point) {
	if g.Src == nil {
		return nil, image.Point{}
	}
	if r.scale == 0 {
		r.prepare(1)
	} else {
		r.prepare(r.scale)
	}
	gm := r.glyph(g, deviceSize, sub)
	if gm == nil || gm.mask == nil {
		return nil, image.Point{}
	}
	return gm.mask, gm.off
}

// GlyphPlacement returns the device pen position of glyph g of a Text op at
// origin: x is floored to whole pixels with the remainder bucketed into
// quarter pixels (sub, 0..3), y is rounded. Render places glyphs with it.
func GlyphPlacement(origin geom.Point, g Glyph, scale float32) (ix, iy int, sub uint8) {
	px := float64((origin.X + g.X) * scale)
	py := math.Round(float64((origin.Y + g.Y) * scale))
	fx := math.Floor(px)
	return int(fx), int(py), uint8(math.Floor((px - fx) * 4))
}

func (r *CPU) exec(op Op) {
	if !r.ident {
		var ok bool
		if op, ok = r.execTransformed(op); ok {
			return
		}
	}
	switch o := op.(type) {
	case FillRect:
		if o.Color.A == 0 {
			return
		}
		if o.Radii.IsZero() {
			r.fillRect(o.Rect, o.Color)
			return
		}
		r.fillRRect(o.Rect, o.Radii, o.Color)
	case StrokeRect:
		r.strokeRect(o)
	case ShadowRect:
		r.shadow(o)
	case FillPath:
		r.fill(o.Path, o.Color)
	case LinearGradient:
		r.gradient(Gradient{Kind: GradientLinear, Rect: o.Rect, Radii: o.Radii, Start: o.P0, End: o.P1,
			Stops: []Stop{{0, o.From}, {1, o.To}}})
	case Gradient:
		r.gradient(o)
	case Checker:
		r.checker(o)
	case Text:
		r.text(o)
	case Image:
		r.image(o)
	case ExternalTexture:
		if op := o.CPUOp("CPU renderer"); op != nil {
			r.exec(op)
		}
	case BackdropBlur:
		r.backdropBlur(o)
	case PushClip:
		// A rectangular clip only narrows clip. A rounded one also
		// multiplies its RRectCoverage into cmask; nested rounded clips
		// multiply their coverages. (Under a uniform scale+translate
		// execTransformed has already mapped Rect/Radii; other transforms
		// are clipped by pushPathClip.)
		r.pushState()
		r.clip = r.clip.Intersect(r.devRect(o.Rect))
		if !o.Radii.IsZero() {
			r.cmask, r.cmaskAt = r.rrectMask(o.Rect, o.Radii, r.clip)
		}
	case PushTransform:
		r.pushState()
		r.m = r.m.Mul(o.M)
		r.ident = r.m.IsIdentity()
	case Pop:
		r.pop()
	}
}

// pushState saves the clip, rounded-clip coverage and transform for pop.
func (r *CPU) pushState() {
	r.stack = append(r.stack, layer{target: r.cur, clip: r.clip, cmask: r.cmask, cmaskAt: r.cmaskAt, m: r.m, ident: r.ident})
}

// pushPathClip pushes a clip to the path p (logical coordinates already
// mapped through the current transform; a rounded rect under a rotating /
// skewing / non-uniform transform): clip narrows to its
// bounds and its rasterized coverage is multiplied into cmask, exactly like
// a rounded clip.
func (r *CPU) pushPathClip(p *Path) {
	r.pushState()
	r.clip = r.clip.Intersect(r.devBounds(p))
	m, at := r.coverage(p, r.clip)
	if r.cmask != nil {
		visible := m.Rect.Add(at).Intersect(r.cur.Rect)
		for y := visible.Min.Y; y < visible.Max.Y; y++ {
			row := m.Pix[(y-at.Y)*m.Stride:]
			for x := visible.Min.X; x < visible.Max.X; x++ {
				if i := x - at.X; row[i] != 0 {
					row[i] = uint8((uint32(row[i])*r.clipCov(x, y) + 127) / 255)
				}
			}
		}
	}
	r.cmask, r.cmaskAt = m, at
}

func (r *CPU) pushGroup(bounds image.Rectangle, alpha float32, mask *image.Alpha, at image.Point) {
	r.stack = append(r.stack, layer{target: r.cur, clip: r.clip, alpha: alpha, mask: mask, maskAt: at, isGroup: true,
		cmask: r.cmask, cmaskAt: r.cmaskAt, m: r.m, ident: r.ident})
	r.cur = r.acquireGroup(bounds)
	r.cmask = nil // mask is applied when the group is composited
}

func (r *CPU) pop() {
	if len(r.stack) == 0 {
		return
	}
	i := len(r.stack) - 1
	l := r.stack[i]
	// A shortened slice still owns its backing array. Clear the popped
	// references so an old, larger target or clip mask can be collected
	// when subsequent frames use fewer layers or a smaller viewport.
	r.stack[i] = layer{}
	r.stack = r.stack[:i]
	if l.isGroup {
		src := r.cur
		compositeLayer(l.target, src, l.mask, l.maskAt, l.alpha, l.clip)
		r.releaseGroup(src)
	}
	r.cur = l.target
	r.clip = l.clip
	r.cmask, r.cmaskAt = l.cmask, l.cmaskAt
	r.m, r.ident = l.m, l.ident
}

// rrectMask returns the coverage (RRectCoverage, device pixels) of the
// logical rounded rect g over bounds, multiplied by the active cmask, as a
// mask with origin 0,0 placed at bounds.Min.
func (r *CPU) rrectMask(g geom.Rect, rad geom.Radii, bounds image.Rectangle) (*image.Alpha, image.Point) {
	if bounds.Empty() {
		return image.NewAlpha(image.Rectangle{}), bounds.Min
	}
	s := r.scale
	dr := geom.Rect{X: g.X * s, Y: g.Y * s, W: g.W * s, H: g.H * s}
	drad := geom.Radii{TL: rad.TL * s, TR: rad.TR * s, BR: rad.BR * s, BL: rad.BL * s}
	// Beyond the largest (clamped) corner radius, coverage is constant
	// across a row. Keep a pixel of margin so float32 rounding cannot put
	// an edge of the band back into a corner quadrant.
	rmax := max(float32(0), min(max(drad.TL, drad.TR, drad.BR, drad.BL), min(dr.W, dr.H)/2))
	x0 := int(math.Ceil(float64(dr.X+rmax))) + 1
	x1 := int(math.Floor(float64(dr.X+dr.W-rmax))) - 1
	y0 := int(math.Ceil(float64(dr.Y+rmax))) + 1
	y1 := int(math.Floor(float64(dr.Y+dr.H-rmax))) - 1
	if dr.W > 0 && dr.H > 0 &&
		((bounds.Min.X >= x0 && bounds.Max.X <= x1 && float32(bounds.Min.Y) >= dr.Y+1 && float32(bounds.Max.Y) <= dr.Y+dr.H-1) ||
			(bounds.Min.Y >= y0 && bounds.Max.Y <= y1 && float32(bounds.Min.X) >= dr.X+1 && float32(bounds.Max.X) <= dr.X+dr.W-1)) {
		// The rectangular scissor already excludes every partial pixel of
		// this rounded clip. Its only remaining coverage is the parent mask.
		return r.cmask, r.cmaskAt
	}
	// Evaluate the mask-elision test on the logical clip first. Rasterization
	// under a mask uses 8-bit path coverage even in its opaque interior.
	if r.cur != nil {
		bounds = bounds.Intersect(r.cur.Rect)
	}
	if bounds.Empty() {
		return image.NewAlpha(image.Rectangle{}), bounds.Min
	}
	bx0, bx1 := max(bounds.Min.X, x0), min(bounds.Max.X, x1)
	m := image.NewAlpha(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		row := m.Pix[(y-bounds.Min.Y)*m.Stride:]
		put := func(x int, coverage float32) {
			cv := float64(coverage)
			if r.cmask != nil {
				cv *= float64(r.clipCov(x, y)) / 255
			}
			row[x-bounds.Min.X] = uint8(cv*255 + 0.5)
		}
		py := float32(y) + 0.5
		if bx0 >= bx1 {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				put(x, RRectCoverage(float32(x)+0.5, py, dr, drad))
			}
			continue
		}
		for x := bounds.Min.X; x < bx0; x++ {
			put(x, RRectCoverage(float32(x)+0.5, py, dr, drad))
		}
		band := RRectCoverage(float32(bx0)+0.5, py, dr, drad)
		if r.cmask == nil {
			if alpha := uint8(float64(band)*255 + 0.5); alpha != 0 {
				p := row[bx0-bounds.Min.X : bx1-bounds.Min.X]
				p[0] = alpha
				for n := 1; n < len(p); n *= 2 {
					copy(p[n:], p[:n])
				}
			}
		} else {
			for x := bx0; x < bx1; x++ {
				put(x, band)
			}
		}
		for x := bx1; x < bounds.Max.X; x++ {
			put(x, RRectCoverage(float32(x)+0.5, py, dr, drad))
		}
	}
	return m, bounds.Min
}

// clipCov returns the rounded-clip coverage (0..255) at device pixel x, y.
func (r *CPU) clipCov(x, y int) uint32 {
	if r.cmask == nil {
		return 255
	}
	mx, my := x-r.cmaskAt.X, y-r.cmaskAt.Y
	if mx < 0 || my < 0 || mx >= r.cmask.Rect.Dx() || my >= r.cmask.Rect.Dy() {
		return 0
	}
	return uint32(r.cmask.Pix[my*r.cmask.Stride+mx])
}

// clipOpaque reports whether dst is completely covered by the active mask.
// Most glyphs are far from rounded edges. Their cached masks can be drawn
// directly without allocating and multiplying a temporary alpha image.
func (r *CPU) clipOpaque(dst image.Rectangle) bool {
	if r.cmask == nil {
		return true
	}
	m, at := r.cmask, r.cmaskAt
	if !dst.In(image.Rectangle{Min: at, Max: at.Add(m.Rect.Size())}) {
		return false
	}
	x0 := dst.Min.X - at.X
	for y := dst.Min.Y; y < dst.Max.Y; y++ {
		i := (y-at.Y)*m.Stride + x0
		for _, coverage := range m.Pix[i : i+dst.Dx()] {
			if coverage != 255 {
				return false
			}
		}
	}
	return true
}

// clipMask returns m (placed at at) restricted to dst and multiplied by the
// rounded-clip coverage, as a new mask with origin 0,0 placed at dst.Min.
// m is not modified (it may be a cached glyph or shadow mask).
func (r *CPU) clipMask(m *image.Alpha, at image.Point, dst image.Rectangle) *image.Alpha {
	out := image.NewAlpha(image.Rect(0, 0, dst.Dx(), dst.Dy()))
	for y := dst.Min.Y; y < dst.Max.Y; y++ {
		src := m.Pix[(y-at.Y)*m.Stride:]
		row := out.Pix[(y-dst.Min.Y)*out.Stride:]
		for x := dst.Min.X; x < dst.Max.X; x++ {
			v := uint32(src[x-at.X])
			if v != 0 {
				v = (v*r.clipCov(x, y) + 127) / 255
			}
			row[x-dst.Min.X] = uint8(v)
		}
	}
	return out
}

// compositeLayer blends premultiplied src over dst, modulated by mask and alpha.
func compositeLayer(dst, src *image.RGBA, mask *image.Alpha, at image.Point, alpha float32, clip image.Rectangle) {
	b := src.Rect.Intersect(clip).Intersect(dst.Rect)
	ia := uint32(alpha*255 + 0.5)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		si := src.PixOffset(b.Min.X, y)
		di := dst.PixOffset(b.Min.X, y)
		for x := b.Min.X; x < b.Max.X; x, si, di = x+1, si+4, di+4 {
			m := ia
			if mask != nil {
				mx, my := x-at.X, y-at.Y
				if mx < 0 || my < 0 || mx >= mask.Rect.Dx() || my >= mask.Rect.Dy() {
					continue
				}
				m = m * uint32(mask.Pix[my*mask.Stride+mx]) / 255
			}
			if m == 0 {
				continue
			}
			sa := uint32(src.Pix[si+3]) * m / 255
			if sa == 0 {
				continue
			}
			inv := 255 - sa
			for c := 0; c < 3; c++ {
				sc := uint32(src.Pix[si+c]) * m / 255
				dst.Pix[di+c] = uint8((uint32(dst.Pix[di+c])*inv)/255 + sc)
			}
			dst.Pix[di+3] = uint8((uint32(dst.Pix[di+3])*inv)/255 + sa)
		}
	}
}

func (r *CPU) devRect(g geom.Rect) image.Rectangle {
	s := r.scale
	return image.Rect(int(math.Round(float64(g.X*s))), int(math.Round(float64(g.Y*s))),
		int(math.Round(float64(g.Right()*s))), int(math.Round(float64(g.Bottom()*s))))
}

func (r *CPU) devBounds(p *Path) image.Rectangle {
	b := p.Bounds()
	s := r.scale
	return image.Rect(int(math.Floor(float64(b.X*s)))-1, int(math.Floor(float64(b.Y*s)))-1,
		int(math.Ceil(float64(b.Right()*s)))+1, int(math.Ceil(float64(b.Bottom()*s)))+1)
}

// feedSnap is the grid (per pixel) feed snaps device path coordinates to:
// x/image/vector's fixed point resolution (ϕ = 9).
const feedSnap = 512

// feed adds p (logical coords) to the rasterizer, scaled and offset by -o.
//
// snap rounds the offset coordinates to multiples of 1/feedSnap pixel, so
// that a path drawn again a whole number of pixels away (a scroll copy
// compared with a fresh render, see ui/gpu's verify mode) feeds the
// rasterizer exactly the same numbers. Without it the float32 rounding of
// p·scale, which differs with the magnitude of the coordinates, reaches
// the rasterizer: x/image/vector's fixed point path truncates each row's
// x step (dy·dxdy) to its 1/512 grid, so an edge with a slope that is a
// whole number (a 45° line: dxdy ≈ ±1) truncates one step differently per
// row depending on a 1e-6 difference, and the error grows along the edge
// (several coverage levels after a few rows) instead of staying within
// one level.
func (r *CPU) feed(p *Path, scale float32, o geom.Point, snap bool) {
	z := &r.z
	open := false
	var first geom.Point
	tx := func(pt geom.Point) (float32, float32) {
		x, y := pt.X*scale-o.X, pt.Y*scale-o.Y
		if snap {
			x = float32(math.Round(float64(x)*feedSnap) / feedSnap)
			y = float32(math.Round(float64(y)*feedSnap) / feedSnap)
		}
		return x, y
	}
	for _, s := range p.Segs {
		switch s.Op {
		case SegMove:
			if open {
				z.ClosePath()
			}
			x, y := tx(s.P[0])
			z.MoveTo(x, y)
			first = s.P[0]
			open = true
		case SegLine:
			x, y := tx(s.P[0])
			z.LineTo(x, y)
		case SegQuad:
			x0, y0 := tx(s.P[0])
			x1, y1 := tx(s.P[1])
			z.QuadTo(x0, y0, x1, y1)
		case SegCubic:
			x0, y0 := tx(s.P[0])
			x1, y1 := tx(s.P[1])
			x2, y2 := tx(s.P[2])
			z.CubeTo(x0, y0, x1, y1, x2, y2)
		case SegClose:
			if open {
				z.ClosePath()
				x, y := tx(first)
				z.MoveTo(x, y)
				open = false
			}
		}
	}
	if open {
		z.ClosePath()
	}
}

func (r *CPU) fill(p *Path, c color.NRGBA) {
	if c.A == 0 {
		return
	}
	b := r.devBounds(p).Intersect(r.clip)
	dst := b.Intersect(r.cur.Rect)
	if dst.Empty() {
		return
	}
	if r.cmask != nil {
		m, at := r.coverage(p, b)
		draw.DrawMask(r.cur, dst, image.NewUniform(c), image.Point{}, r.clipMask(m, at, dst), image.Point{}, draw.Over)
		return
	}
	r.z.Reset(b.Dx(), b.Dy())
	r.feed(p, r.scale, geom.Pt(float32(b.Min.X), float32(b.Min.Y)), true)
	r.z.DrawOp = draw.Over
	src := image.NewUniform(c)
	if dst == b {
		r.z.Draw(r.cur, b, src, image.Point{})
		return
	}
	// Keep the original path grid and 16-bit mask, then blend only dst.
	// Cropping the rasterizer changes its fixed/float math and edge steps.
	mask := image.NewAlpha16(image.Rect(0, 0, b.Dx(), b.Dy()))
	r.z.DrawOp = draw.Src
	r.z.Draw(mask, mask.Rect, image.Opaque, image.Point{})
	draw.DrawMask(r.cur, dst, src, image.Point{}, mask, dst.Min.Sub(b.Min), draw.Over)
}

// coverage rasterizes p into an alpha mask clipped to bounds; returns the
// mask (origin 0,0) and its device position.
func (r *CPU) coverage(p *Path, bounds image.Rectangle) (*image.Alpha, image.Point) {
	b := r.devBounds(p).Intersect(bounds)
	if b.Empty() {
		return image.NewAlpha(image.Rect(0, 0, 0, 0)), b.Min
	}
	m := image.NewAlpha(image.Rect(0, 0, b.Dx(), b.Dy()))
	r.z.Reset(b.Dx(), b.Dy())
	r.feed(p, r.scale, geom.Pt(float32(b.Min.X), float32(b.Min.Y)), true)
	r.z.DrawOp = draw.Src
	r.z.Draw(m, m.Rect, image.Opaque, image.Point{})
	return m, b.Min
}

// strokeRect draws a StrokeRect with the shared StrokeCoverage definition
// (the GPU shader's) in device pixels, times the rounded-clip coverage.
// Pixels of the inner area, whose coverage is exactly 0, are skipped.
func (r *CPU) strokeRect(o StrokeRect) {
	s := r.scale
	w := o.Width * s
	dr := geom.Rect{X: o.Rect.X * s, Y: o.Rect.Y * s, W: o.Rect.W * s, H: o.Rect.H * s}
	if o.Color.A == 0 || !(w > 0) || dr.W <= 0 || dr.H <= 0 {
		return
	}
	drad := geom.Radii{TL: o.Radii.TL * s, TR: o.Radii.TR * s, BR: o.Radii.BR * s, BL: o.Radii.BL * s}
	var d [4]float32 // the GPU carries 4 dash entries; longer patterns are truncated
	for i := 0; i < len(o.Dash) && i < len(d); i++ {
		d[i] = o.Dash[i] * s
	}
	x0, y0 := float64(dr.X), float64(dr.Y)
	x1, y1 := float64(dr.X+dr.W), float64(dr.Y+dr.H)
	b := r.clip.Intersect(r.cur.Rect).Intersect(image.Rect(
		int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x1)), int(math.Ceil(y1))))
	if b.Empty() {
		return
	}
	// The hole: pixels at least m+1 inside every edge, m covering the
	// outer corners and the inner rectangle's (inset by w) corners, are
	// fully inside both rounded rectangles (ring coverage 1-1 = 0).
	hx0, hx1, hy0, hy1 := 0, 0, 0, 0
	if iw, ih := dr.W-2*w, dr.H-2*w; iw > 0 && ih > 0 {
		co := drad.Clamp(dr.W, dr.H)
		ci := drad.Grow(-w).Clamp(iw, ih)
		m := float64(max(co.TL, co.TR, co.BR, co.BL, w+max(ci.TL, ci.TR, ci.BR, ci.BL)))
		hx0, hx1 = int(math.Ceil(x0+m))+1, int(math.Floor(x1-m))-1
		hy0, hy1 = int(math.Ceil(y0+m))+1, int(math.Floor(y1-m))-1
	}
	if r.cmask == nil && !(d[0] > 0) && hx0 < hx1 && hy0 < hy1 &&
		x0 >= -(1<<20) && y0 >= -(1<<20) && x1 <= 1<<20 && y1 <= 1<<20 {
		hole := image.Rect(hx0, hy0, hx1, hy1)
		if r.strokeSolidSpans(b, hole, dr, drad, w, o.Color) {
			return
		}
	}
	dst := r.cur
	for y := b.Min.Y; y < b.Max.Y; y++ {
		py := float32(y) + 0.5
		hole := y >= hy0 && y < hy1 && hx0 < hx1
		for x := b.Min.X; x < b.Max.X; x++ {
			if hole && x >= hx0 && x < hx1 {
				x = hx1
				if x >= b.Max.X {
					break
				}
			}
			cv := float64(strokeCoverage(float32(x)+0.5, py, dr, drad, w, d, 0))
			if cv <= 0 {
				continue
			}
			if r.cmask != nil {
				cv *= float64(r.clipCov(x, y)) / 255
			}
			blendCov(dst, x, y, o.Color, cv)
		}
	}
}

// strokeRectPath is the fillable outline of a StrokeRect. paint.CPU
// draws a StrokeRect under a non-uniform transform with it; otherwise
// strokeRect's StrokeCoverage replaces it.
func strokeRectPath(o StrokeRect) *Path {
	if len(o.Dash) > 0 {
		hw := o.Width / 2
		center := NewPath().RRect(o.Rect.Expand(-hw), o.Radii.Grow(-hw))
		return StrokeToFill(center, StrokeStyle{Width: o.Width, Dash: o.Dash})
	}
	p := NewPath().RRect(o.Rect, o.Radii)
	inner := o.Rect.Expand(-o.Width)
	if !inner.Empty() {
		p.Append(NewPath().RRect(inner, o.Radii.Grow(-o.Width)).Reversed())
	}
	return p
}

func (r *CPU) shadow(o ShadowRect) {
	g, blurred := ShadowPlacement(o, r.scale)
	if !blurred {
		// No blur: the rounded rectangle itself, drawn as FillRect draws it
		// (the GPU renderer's KindSolid).
		if g.ShapeRadii.IsZero() {
			r.fillRect(g.Shape, o.Shadow.Color)
		} else {
			r.fillRRect(g.Shape, g.ShapeRadii, o.Shadow.Color)
		}
		return
	}
	if g.Rect.Empty() {
		return
	}
	m := r.shadowMask(g)
	at := g.Rect.Min.Sub(image.Pt(g.Margin, g.Margin))
	r.blendMask(m, at, o.Shadow.Color)
}

// shadowMask returns the cached coverage of the blurred shadow g: a mask of
// g.Rect's size plus g.Margin pixels on every side, ShadowCoverage of
// g.Rect (placed at the margin) at each pixel center, rounded to 8 bits.
// The cache key is the device size, radii and sigma, all of which g holds
// already quantized, so the mask depends only on its key.
func (r *CPU) shadowMask(g ShadowGeom) *image.Alpha {
	w, h := g.Rect.Dx(), g.Rect.Dy()
	key := shadowKey{int32(w), int32(h), int32(g.Radii.TL), int32(g.Radii.TR), int32(g.Radii.BR), int32(g.Radii.BL), int32(g.Sigma * 16)}
	m, ok := r.shadows[key]
	if !ok {
		m = shadowMaskImage(w, h, g.Radii, g.Sigma, g.Margin)
		r.shadows[key] = m
	}
	return m
}

func lerpNRGBA(a, b color.NRGBA, t float32) color.NRGBA {
	t = max(0, min(1, t))
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return color.NRGBA{R: l(a.R, b.R), G: l(a.G, b.G), B: l(a.B, b.B), A: l(a.A, b.A)}
}

func blendPixel(dst *image.RGBA, x, y int, c color.NRGBA, cov uint32) {
	if !(image.Point{x, y}.In(dst.Rect)) {
		return
	}
	i := dst.PixOffset(x, y)
	a := uint32(c.A) * cov / 255
	inv := 255 - a
	dst.Pix[i+0] = uint8((uint32(dst.Pix[i+0])*inv + uint32(c.R)*a) / 255)
	dst.Pix[i+1] = uint8((uint32(dst.Pix[i+1])*inv + uint32(c.G)*a) / 255)
	dst.Pix[i+2] = uint8((uint32(dst.Pix[i+2])*inv + uint32(c.B)*a) / 255)
	dst.Pix[i+3] = uint8((uint32(dst.Pix[i+3])*inv)/255 + a)
}

func (r *CPU) text(o Text) {
	if len(o.Shadows) != 0 {
		r.drawTextShadows(o)
	}
	r.drawTextStroke(o)
	if o.Color.A == 0 {
		return
	}
	src := image.NewUniform(o.Color)
	for _, g := range o.Glyphs {
		gm, at := r.placedGlyph(o.Origin, g, r.m, r.ident)
		if gm == nil {
			continue
		}
		dst := image.Rectangle{Min: at, Max: at.Add(gm.mask.Rect.Size())}.Intersect(r.clip).Intersect(r.cur.Rect)
		if dst.Empty() {
			continue
		}
		if r.cmask != nil && !r.clipOpaque(dst) {
			draw.DrawMask(r.cur, dst, src, image.Point{}, r.clipMask(gm.mask, at, dst), image.Point{}, draw.Over)
			continue
		}
		draw.DrawMask(r.cur, dst, src, image.Point{}, gm.mask, dst.Min.Sub(at), draw.Over)
	}
}

// placedGlyph places a glyph under identity or a uniform scale+translate.
func (r *CPU) placedGlyph(origin geom.Point, g Glyph, m geom.Affine, ident bool) (*glyphMask, image.Point) {
	if g.Src == nil {
		return nil, image.Point{}
	}
	k := r.scale
	var ix, iy int
	var sub uint8
	if ident {
		ix, iy, sub = GlyphPlacement(origin, g, k)
	} else {
		k *= m.A
		px := float64((origin.X+g.X)*k + r.scale*m.E)
		py := math.Round(float64((origin.Y+g.Y)*k + r.scale*m.F))
		fx := math.Floor(px)
		ix, iy, sub = int(fx), int(py), uint8(math.Floor((px-fx)*4))
	}
	gm := r.glyph(g, g.Size*k, sub)
	if gm == nil || gm.mask == nil {
		return nil, image.Point{}
	}
	return gm, image.Pt(ix+gm.off.X, iy+gm.off.Y)
}

func (r *CPU) glyph(g Glyph, size float32, sub uint8) *glyphMask {
	k := glyphKey{g.Src, g.ID, size, sub, g.Skew}
	if gm, ok := r.glyphs[k]; ok {
		gm.gen = r.gen
		return gm
	}
	gm := &glyphMask{gen: r.gen}
	r.glyphs[k] = gm
	// A platform text engine rasterizes its own glyphs (gamma included;
	// see GlyphRasterizer), so Render and GlyphMask (the GPU atlas) agree.
	if m, off, ok := rasterGlyph(g, size, sub); ok {
		gm.mask, gm.off = m, off
		return gm
	}
	p := g.Src.GlyphPath(g.ID, size)
	if p == nil || len(p.Segs) == 0 {
		return gm
	}
	if g.Skew != 0 {
		p = p.Skewed(g.Skew)
	}
	b := p.Bounds()
	dx := float32(sub) / 4
	x0 := int(math.Floor(float64(b.X+dx))) - 1
	y0 := int(math.Floor(float64(b.Y))) - 1
	x1 := int(math.Ceil(float64(b.Right()+dx))) + 1
	y1 := int(math.Ceil(float64(b.Bottom()))) + 1
	w, h := x1-x0, y1-y0
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return gm
	}
	m := image.NewAlpha(image.Rect(0, 0, w, h))
	r.z.Reset(w, h)
	r.feed(p, 1, geom.Pt(float32(x0)-dx, float32(y0)), false)
	r.z.DrawOp = draw.Src
	r.z.Draw(m, m.Rect, image.Opaque, image.Point{})
	if r.TextGamma != 1 {
		for i, v := range m.Pix {
			m.Pix[i] = r.gammaLUT[v]
		}
	}
	gm.mask = m
	gm.off = image.Pt(x0, y0)
	return gm
}

// image draws o like the GPU renderer's KindImage instance: the image's
// prepared pixels (PrepareImage: premultiplied, reduced first when much
// larger than drawn) are sampled with SampleCatmullRomF at every device
// pixel center mapped linearly from the device rectangle onto the whole
// image, times RRectCoverage of the device rounded rectangle and the
// rounded-clip coverage (shadeRect). A nil or empty image, or a
// non-finite or empty rectangle, draws nothing.
func (r *CPU) image(o Image) {
	s := r.scale
	dr := geom.Rect{X: o.Rect.X * s, Y: o.Rect.Y * s, W: o.Rect.W * s, H: o.Rect.H * s}
	if !ImageDrawable(o) || !finiteRect(dr) {
		return
	}
	w, h := ImageReduction(o.Img.Bounds(), dr.W, dr.H)
	src := r.preparedImage(o.Img, w, h)
	if ImageAligned(dr, src.Rect.Size()) {
		if o.Radii.IsZero() && r.cmask == nil && r.drawAlignedImage(src, dr) {
			return
		}
		// Every pixel center is a texel center: the filter is the texel.
		r.shadeRect(o.Rect, o.Radii, func(p geom.Point, _, _ int) [4]float32 {
			return ImageTexelF(src, p.X-dr.X, p.Y-dr.Y)
		})
		return
	}
	if r.drawScaledImage(src, dr, o.Radii) {
		return
	}
	r.shadeRect(o.Rect, o.Radii, func(p geom.Point, _, _ int) [4]float32 {
		return SampleCatmullRomF(src, (p.X-dr.X)/dr.W, (p.Y-dr.Y)/dr.H)
	})
}

// ImageAligned reports whether an image of size texels drawn on the device
// rectangle dr maps its texels one to one onto device pixels: dr is at a
// whole device pixel and has the same positive size as the image. Every
// device pixel center is then a texel center, where the Catmull-Rom
// filter's weights on each axis are 0, 1, 0, 0.
func ImageAligned(dr geom.Rect, size image.Point) bool {
	return size.X > 0 && size.Y > 0 && dr.W == float32(size.X) && dr.H == float32(size.Y) && finiteRect(dr) &&
		dr.X == float32(math.Floor(float64(dr.X))) && dr.Y == float32(math.Floor(float64(dr.Y)))
}

// ImageTexelF is SampleCatmullRomF of an aligned image (ImageAligned) at
// the device pixel whose center is (x, y) from the image's corner: the
// texel there, with edge and premultiplied color clamping. An empty
// image samples transparent.
func ImageTexelF(src *image.RGBA, x, y float32) [4]float32 {
	w, h := float32(src.Rect.Dx()), float32(src.Rect.Dy())
	if !(w > 0) || !(h > 0) {
		return [4]float32{}
	}
	c := texelF(src, float32(math.Floor(float64(x))), float32(math.Floor(float64(y))), w, h)
	a := clampF(c[3], 0, 1)
	return [4]float32{clampF(c[0], 0, a), clampF(c[1], 0, a), clampF(c[2], 0, a), a}
}

// ImageDrawable reports whether o draws anything: a non-nil image with
// pixels in a rectangle of positive, finite size at a finite position.
func ImageDrawable(o Image) bool {
	return o.Img != nil && !o.Img.Bounds().Empty() && o.Rect.W > 0 && o.Rect.H > 0 && finiteRect(o.Rect)
}

func finiteRect(g geom.Rect) bool {
	for _, v := range [4]float32{g.X, g.Y, g.W, g.H} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return false
		}
	}
	return true
}

// InvalidateImage drops the prepared pixels cached for img (by its
// image.Image value), so the next frame drawing it reads its current
// pixels: call it after changing an image's pixels in place.
func (r *CPU) InvalidateImage(img image.Image) {
	for k := range r.imgs {
		if k.src == img {
			delete(r.imgs, k)
		}
	}
}
