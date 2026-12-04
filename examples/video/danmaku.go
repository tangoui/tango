package main

import (
	"image"
	"math"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

type overlay struct {
	start   time.Time
	scale   float32
	ink     theme.Color
	size    float32
	sprites [3]*image.RGBA
}

func (o *overlay) body(c *ui.Context, paused bool) {
	now := c.Now()
	if o.start.IsZero() {
		o.start = now
	}
	scale, size, ink := c.PixelScale(), c.Theme.FontSizeLG, c.Theme.TextOnSolid
	if scale != o.scale || size != o.size || ink != o.ink {
		o.prepare(scale, size, ink)
	}
	if !paused {
		c.WakeAtDamaged(now.Add(time.Second / 60))
	}
	ui.Custom(c, nil, func(list *paint.List, bounds geom.Rect) {
		for row, sprite := range o.sprites {
			pix := sprite.Bounds()
			w, h := float32(pix.Dx())/scale, float32(pix.Dy())/scale
			const period = 8 * time.Second
			offset := (now.Sub(o.start) + time.Duration(row)*time.Second) % period
			phase := float32(offset) / float32(period)
			y := bounds.Y + 20 + float32(row)*30
			// The two copies in a lane are spaced far enough apart to
			// draw consecutively as instances of the same cached image.
			spacing := bounds.W + w
			if bounds.W < w {
				continue
			}
			for _, start := range []float32{phase, phase + 0.5} {
				start -= float32(math.Floor(float64(start)))
				x := bounds.X + bounds.W - spacing*start
				list.DrawImage(sprite, geom.Rect{X: x, Y: y, W: w, H: h}, geom.Radii{})
			}
		}
	}, layout.Abs(0, 0, 0, 0))
}

func (o *overlay) prepare(scale, size float32, ink theme.Color) {
	o.scale, o.size, o.ink = scale, size, ink
	cpu := paint.NewCPU()
	pad := int(math.Ceil(2 * float64(scale)))
	for i, label := range [...]string{"Tango Video", "Danmaku", "Video overlay"} {
		shaped := text.Shape(label, text.Style{Size: size}, text.Options{NoWrap: true})
		w := int(math.Ceil(float64(shaped.Width * scale)))
		h := int(math.Ceil(float64(shaped.Height * scale)))
		var list paint.List
		list.GlyphsWithStroke(geom.Point{}, shaped.Glyphs, ink,
			paint.TextStroke{Width: 1, Color: theme.Hex("#000000")})
		o.sprites[i] = cpu.RenderRegion(list.Ops, image.Rect(-pad, -pad, w+pad, h+pad), scale)
	}
}
