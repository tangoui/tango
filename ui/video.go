package ui

import (
	"image"
	"math"

	"github.com/tangoui/tango/internal/videoview"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
	"github.com/tangoui/tango/video"
)

// VideoFit specifies how video fills its layout box.
type VideoFit uint8

const (
	VideoContain VideoFit = iota // Preserve the entire picture.
	VideoCover                   // Fill the box, cropping the picture.
	VideoFill                    // Stretch to the box.
)

// VideoW configures an experimental video view.
type VideoW struct {
	box *Box
	fit VideoFit
}

// Video adds a video view with a placeholder and optional overlay children.
// Enable video.Options.Video when creating the player. Mount the player in
// one view for its lifetime. The default fit is VideoContain.
// For overlay controls that show progress, update them from video.Progress.
func Video(c *Context, player *video.Player, opts ...layout.Option) *VideoW {
	b := c.box("video", layout.Stack, opts).Clip()
	b.n.ln.Measure = func(maxW, maxH float32) geom.Size {
		return geom.Size{W: min(320, maxW), H: min(180, maxH)}
	}
	w := &VideoW{box: b}
	b.n.paint = func(l *paint.List, r geom.Rect) {
		b.paintBox(l, r)
		w.paint(c, l, r, player)
	}
	b.Bg(c.Theme.BgSpotlight)
	return w
}

// Fit sets the video's sizing mode.
func (w *VideoW) Fit(fit VideoFit) *VideoW { w.fit = fit; return w }

// Radius sets the clip radius for the picture and overlay children.
func (w *VideoW) Radius(radius float32) *VideoW { w.box.Radius(radius); return w }

// Placeholder sets the background visible while awaiting a frame or in
// the bars around a contained picture.
func (w *VideoW) Placeholder(color theme.Color) *VideoW { w.box.Bg(color); return w }

// Body lays out overlay children in a stack above the picture.
func (w *VideoW) Body(fn func()) *VideoW { w.box.Body(fn); return w }

func (w *VideoW) paint(c *Context, list *paint.List, bounds geom.Rect, player *video.Player) {
	if player == nil || c.runner == nil || bounds.Empty() {
		return
	}
	state := player.State()
	rect := videoRect(bounds, state.Width, state.Height, w.fit)
	scale := c.PixelScale()
	// Keep cover targets within the GPU texture limit at extreme aspect ratios.
	scale = min(scale, 8192/max(rect.W, rect.H))
	size := image.Pt(max(1, int(math.Round(float64(rect.W*scale)))),
		max(1, int(math.Round(float64(rect.H*scale)))))
	invalidator := State(c, w.box.n.id, func() func() {
		if win, ok := c.win.(interface{ InvalidateVideo() }); ok {
			return win.InvalidateVideo
		}
		return c.Invalidator()
	})
	frame := videoview.Draw(player, size, c.Now(), c.runner.renderer, *invalidator)
	if frame.Finish != nil {
		c.runner.presentCallbacks = append(c.runner.presentCallbacks, frame.Finish)
	}
	if !frame.Next.IsZero() {
		c.WakeAtDamaged(frame.Next)
	}
	if frame.Texture.Handle != 0 {
		c.runner.videoTexture = true
		frame.Texture.Rect = rect
		frame.Texture.Fallback = w.box.bg
		// The node's clip also covers overlays. Clip the picture here
		// because a box painter runs before the clip of its children.
		list.Clip(bounds, w.box.n.radii)
		list.External(frame.Texture)
		list.Pop()
	}
}

func videoRect(bounds geom.Rect, width, height int, fit VideoFit) geom.Rect {
	if width <= 0 || height <= 0 || fit == VideoFill || bounds.Empty() {
		return bounds
	}
	x, y := bounds.W/float32(width), bounds.H/float32(height)
	scale := min(x, y)
	if fit == VideoCover {
		scale = max(x, y)
	}
	w, h := float32(width)*scale, float32(height)*scale
	return geom.Rect{X: bounds.X + (bounds.W-w)/2, Y: bounds.Y + (bounds.H-h)/2, W: w, H: h}
}
