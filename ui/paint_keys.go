package ui

import (
	"time"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

type labelPaintKey struct {
	measure                                    labelMeasureKey
	color                                      theme.Color
	stroke                                     paint.TextStroke
	shadows                                    [4]paint.TextShadow
	shadowCount                                int
	align                                      TextAlign
	under, strike, mark, customColor, disabled bool
}

func (t *Label) labelPaintInputs() (labelPaintKey, bool) {
	var shadows [4]paint.TextShadow
	if len(t.shadows) > len(shadows) {
		return labelPaintKey{}, false
	}
	copy(shadows[:], t.shadows)
	return labelPaintKey{
		t.measureInputs(), t.color(), t.stroke, shadows, len(t.shadows),
		t.align, t.under, t.strike, t.mark, t.colSet, t.disabled || t.n.disabled,
	}, true
}

func (w *IconW) paintInputs() any {
	return struct {
		icon         *icon.Icon
		color        theme.Color
		size         uint32
		rotation     float64
		colSet, spin bool
	}{w.ic, w.col, paintFloat(w.size), w.rot, w.colSet, w.spin}
}

func (b *ButtonW) paintInputs() any {
	if b.grp != nil {
		// Group segments also read adjacent buttons and membership.
		return nil
	}
	return struct {
		theme                                                                           *theme.Theme
		label                                                                           string
		variant                                                                         ButtonVariant
		size                                                                            ControlSize
		icon, loadingIcon                                                               *icon.Icon
		color                                                                           ButtonColor
		appearance                                                                      ButtonAppearance
		delay                                                                           time.Duration
		danger, ghost, disabled, loading, loadingShown, iconRight, round, circle, space bool
	}{
		b.th, b.label, b.variant, b.size, b.ic, b.loadIc, b.color, b.appear, b.loadDelay,
		b.danger, b.ghost, b.isDisabled(), b.loading, b.loadShown, b.icRight, b.round, b.circle, b.autoSpace,
	}
}

func (d *DividerW) paintInputs() any {
	return struct {
		token                     *theme.DividerToken
		label, variant, placement string
		plain, vertical           bool
	}{d.tk, d.n.aName, d.variant, d.placement(), d.plain, d.vertical}
}

func (t *TagW) paintInputs() any {
	return struct {
		theme                                                   *theme.Theme
		label, color, effect, variant                           string
		icon, closeIcon                                         *icon.Icon
		size                                                    ControlSize
		closable, closed, bordered, variantSet, disabled, round bool
	}{
		t.th, t.label, t.color, t.effect, t.variant, t.ic, t.closeIcon, t.size,
		t.closable, t.closed, t.bordered, t.varSet, t.isDisabled(), t.round,
	}
}

func (b *BadgeW) paintInputs() any {
	return struct {
		theme                                 *theme.Theme
		text, color, status, label            string
		count, overflow                       int
		x, y                                  uint32
		dot, showZero, small, wrapped, hidden bool
	}{
		b.th, b.text, b.color, b.status, b.label, b.count, b.overflow,
		paintFloat(b.offset.X), paintFloat(b.offset.Y), b.dot, b.showZero, b.small, b.wrapped, b.hidden,
	}
}

func (w *InputW) paintFrameInputs() any {
	var bg theme.Color
	if w.bg != nil {
		bg = *w.bg
	}
	var parts [8]ID
	if len(w.partInteractions) > len(parts) {
		return nil
	}
	for i, part := range w.partInteractions {
		parts[i] = part.ID
	}
	return struct {
		theme                                                                *theme.Theme
		val                                                                  *Signal[string]
		draft                                                                *string
		prefix, suffix                                                       *icon.Icon
		prefixText, suffixText, status, variant                              string
		size                                                                 ControlSize
		maxLen                                                               int
		bg                                                                   theme.Color
		parts                                                                [8]ID
		hasBg, disabled, bare, noBorder, allowClear, eye, showPwd, showCount bool
	}{
		w.th, w.val, w.draft, w.prefix, w.suffix, w.prefixText, w.suffixText, w.status, w.variant,
		w.size, w.maxLen, bg, parts, w.bg != nil, w.box.disabled, w.bare, w.noBorder,
		w.allowClear, w.eye(), w.st.showPwd, w.showCount,
	}
}

func (w *InputW) paintTextInputs() any {
	e := w.e
	return struct {
		theme                    *theme.Theme
		value, placeholder       string
		size                     ControlSize
		cur, anchor              int
		scroll                   geom.Point
		activity                 time.Time
		disabled, password, lead bool
	}{
		w.th, w.value(), w.placeholder, w.size, e.cur, e.anc, e.scroll, e.activity,
		w.box.disabled, w.password && !w.st.showPwd, e.lead,
	}
}
