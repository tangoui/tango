//go:build !tango_dev

package ui

import (
	"image"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

type paintShadow struct{}

func (r *Runner) beginPaintShadow()                    {}
func (c *Context) recordPaintScrollInput(*scrollState) {}

func (r *Runner) preparePaintShadow()                {}
func (r *Runner) prepareLeafPaintShadow(*node)       {}
func (r *Runner) checkPaintShadow([]image.Rectangle) {}

func (c *Context) shadowPainter(*node, *paint.List, geom.Rect, geom.Rect, bool) bool {
	return false
}

func (c *Context) shadowPaintDeclared(*node) bool { return false }
