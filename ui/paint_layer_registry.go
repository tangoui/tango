package ui

import (
	"reflect"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

// Only method bodies audited for translation belong here. Method value
// identity distinguishes the built-in label from widget and application
// callbacks that replace it on the same node.
var labelScrollPaintCode = reflect.ValueOf((*Label)(nil).paint).Pointer()
var buttonScrollPaintCode = reflect.ValueOf((*ButtonW)(nil).paint).Pointer()
var checkboxScrollPaintCode = reflect.ValueOf((*CheckboxW)(nil).paint).Pointer()

func scrollPaintRegistered(n *node, over, round bool) bool {
	if n.paintClipped != nil {
		return false
	}
	if n.translationInvariantPaint {
		return true
	}
	if over {
		return appendOnlyPainter(n.over, scrollPaintCode) || appendOnlyPainter(n.over, registeredScrollCode)
	}
	if n.paint == nil {
		return true
	}
	switch reflect.ValueOf(n.paint).Pointer() {
	case registeredScrollCode, boxPaintCode, buttonScrollPaintCode, checkboxScrollPaintCode:
		return true
	}
	return n.labelWidget != nil && (!round || !n.labelWidget.code) &&
		appendOnlyPainter(n.paint, labelScrollPaintCode)
}

// Bind registration to this exact callback. Replacing or wrapping the
// callback with Box.Paint or PaintOver drops the method identity.
type registeredScrollPaint PaintFunc

func (fn registeredScrollPaint) draw(l *paint.List, r geom.Rect) { fn(l, r) }

var registeredScrollCode = reflect.ValueOf(registeredScrollPaint(nil).draw).Pointer()

func (n *node) registerScrollPainter(name string, fn PaintFunc) {
	n.registerScrollPainterIf(name, true, fn)
}

// Only register the static variant when a builder also supports a
// position-dependent painter or a clock-driven loading indicator.
func (n *node) registerScrollPainterIf(name string, invariant bool, fn PaintFunc) {
	if !invariant {
		n.paint = fn
		return
	}
	n.noteScrollPainter(0, name)
	n.paint = registeredScrollPaint(fn).draw
}

func (n *node) registerScrollOver(name string, fn PaintFunc) {
	n.noteScrollPainter(1, name)
	n.over = registeredScrollPaint(fn).draw
}

// These table painters align glyphs to the absolute horizontal pixel grid.
func verticalScrollPaint(n *node) bool {
	_, cell := n.paintKey.(tableCellPaintKey)
	return cell || n.kind == "th" || n.kind == "tf"
}
