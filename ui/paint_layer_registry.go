package ui

import "reflect"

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
		return appendOnlyPainter(n.over, scrollPaintCode)
	}
	if n.paint == nil {
		return true
	}
	switch reflect.ValueOf(n.paint).Pointer() {
	case boxPaintCode, buttonScrollPaintCode, checkboxScrollPaintCode:
		return true
	}
	return n.labelWidget != nil && (!round || !n.labelWidget.code) &&
		appendOnlyPainter(n.paint, labelScrollPaintCode)
}
