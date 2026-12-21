package ui

import (
	"math"

	"github.com/tangoui/tango/ui/a11y"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

// RateW is a star rating (Ant Rate / Element el-rate).
type RateW struct {
	_ [0]func()

	c          *Context
	n          *node
	val        *Signal[float64]
	count      int
	half       bool
	allowClear bool
	disabled   bool
	char       string
	size       float32
	col        theme.Color
	colSet     bool
	texts      []string
	showScore  bool
	changed    bool
	ia         Interaction
	z          *lazy
	loc        *Locale
	th         *theme.Theme // Rate Alias applied
	tk         *theme.RateToken
	csize      ControlSize // Small / Large (Size in px wins)
	noKeys     bool        // Keyboard(false)
	cols       []theme.Color
	low, high  float64 // Thresholds (Element low-threshold / high-threshold)
	voidCol    theme.Color
	voidSet    bool
	scoreFmt   func(v float64) string
	charFn     func(i int) string
	icOn       *icon.Icon
	icVoid     *icon.Icon
	tips       []string
}

// Rate adds a rating bound to *val (0..count, steps of 1 or 0.5).
func Rate(c *Context, val *Signal[float64]) *RateW {
	w := &RateW{c: c, val: val, count: 5, allowClear: true, loc: c.Locale(), csize: c.defaultSize(), low: 2, high: 4}
	w.th = c.ThemeFor(theme.CompRate)
	w.tk = &w.th.Components.Rate
	w.n = c.add("rate", "")
	w.n.setRole(a11y.RoleSlider).setState(a11y.Horizontal).fill(w)
	w.n.ln.NoStretch = true
	w.n.ln.Measure = w.measure
	w.n.paint = w.paint
	w.n.ownKeys = true
	w.ia = c.interact(w.n, true, input.CursorPointer)
	w.configDefaults()
	// Defaults("Rate", {"size": …, "keyboard": bool}).
	shad2aSize(c, "Rate", &w.csize) // ControlSize or "small" / "middle" / "large"
	w.noKeys = !Prop(c, "Rate", "keyboard", true)
	w.z = c.lazy(w.n, w.finish)
	return w
}

// A11yLabel sets the accessible name (default: the Locale's "rating";
// inside a FormItem the item label is used).
func (w *RateW) A11yLabel(s string) *RateW { w.n.setName(s); return w }

func (w *RateW) semantics(s *a11y.Node) {
	if s.Name == "" {
		s.Name = w.loc.A11y.Rating
	}
	step := 1.0
	if w.half {
		step = 0.5
	}
	rangeSem(s, w.val.Get(w.c), 0, float64(w.count), step)
	s.Value = w.loc.Rating(w.val.Get(w.c), w.count)
	if w.dis() {
		s.States |= a11y.ReadOnly
	} else {
		s.Actions |= a11y.SetValue
	}
}

// Count sets the number of stars (default 5).
func (w *RateW) Count(n int) *RateW { w.count = max(1, n); return w }

// AllowHalf enables half-star values.
func (w *RateW) AllowHalf() *RateW { w.half = true; return w }

// AllowClear lets a click on the current value reset it to 0 (default on).
func (w *RateW) AllowClear(on bool) *RateW { w.allowClear = on; return w }

// Character replaces the star with a text character (e.g. "A", "好").
func (w *RateW) Character(s string) *RateW { w.char = s; return w }

// CharacterFunc draws the character fn returns for star i (0-based; Ant
// character as a function of the index).
func (w *RateW) CharacterFunc(fn func(i int) string) *RateW { w.charFn = fn; return w }

// Icons replaces the star icons: on for the filled part, void for the
// empty one (Element icons / void-icon; nil keeps the star).
func (w *RateW) Icons(on, void *icon.Icon) *RateW { w.icOn, w.icVoid = on, void; return w }

// Tooltips shows a tooltip over the star under the pointer, one text per
// star (Ant tooltips); "" entries show none.
func (w *RateW) Tooltips(tips ...string) *RateW { w.tips = tips; return w }

// Size sets the star size in px (Ant 20, Element 18).
func (w *RateW) Size(px float32) *RateW { w.size = px; return w }

// Color overrides the active color.
func (w *RateW) Color(col theme.Color) *RateW { w.col, w.colSet = col, true; return w }

// Small uses the small star size (Ant size="small": 15px; Element 14px).
func (w *RateW) Small() *RateW { w.csize = Small; return w }

// Large uses the large star size (Ant size="large": 25px; Element keeps
// 18px in a 40px row).
func (w *RateW) Large() *RateW { w.csize = Large; return w }

// Keyboard enables or disables the arrow / Home / End keys (Ant keyboard,
// default on).
func (w *RateW) Keyboard(on bool) *RateW { w.noKeys = !on; return w }

// Colors sets the active color by the value (Element colors): a value at
// or below the low threshold uses the first color, below the high
// threshold the second, from it on the third. One color applies to every
// value; Color overrides them all.
func (w *RateW) Colors(cols ...theme.Color) *RateW { w.cols = cols; return w }

// Thresholds sets the values that switch Colors (Element low-threshold /
// high-threshold; default 2 and 4).
func (w *RateW) Thresholds(low, high float64) *RateW { w.low, w.high = low, high; return w }

// VoidColor sets the color of the empty stars (Element void-color /
// disabled-void-color).
func (w *RateW) VoidColor(col theme.Color) *RateW { w.voidCol, w.voidSet = col, true; return w }

// ScoreFormat formats the score of ShowScore (Element score-template; by
// default the bare number).
func (w *RateW) ScoreFormat(fn func(v float64) string) *RateW { w.scoreFmt = fn; return w }

// Texts shows a description after the stars, one per star (Element show-text).
func (w *RateW) Texts(t ...string) *RateW { w.texts = t; return w }

// ShowScore shows the numeric value after the stars.
func (w *RateW) ShowScore() *RateW { w.showScore = true; return w }

// Disabled makes the rating read-only.
func (w *RateW) Disabled(on bool) *RateW {
	if on {
		w.disabled, w.n.focus, w.n.cursor = true, false, input.CursorDefault
	}
	return w
}

// Changed reports a new value this frame.
func (w *RateW) Changed() bool { w.z.run(); return w.changed }

// Hovered returns the value previewed under the pointer (0 = none).
func (w *RateW) Hovered() float64 {
	w.z.run()
	return w.hoveredValue()
}

func (w *RateW) hoveredValue() float64 {
	if w.dis() || !w.ia.Hovered() {
		return 0
	}
	if r, ok := w.c.RectOf(w.n.id); ok {
		return w.valueAt(r, w.c.pointerPos().X)
	}
	return 0
}

func (w *RateW) dis() bool { return w.disabled || w.n.disabled }

func (w *RateW) starSize() float32 {
	if w.size > 0 {
		return w.size
	}
	switch w.csize {
	case Small:
		return w.tk.StarSizeSM
	case Large:
		return w.tk.StarSizeLG
	}
	return w.tk.StarSize
}

func (w *RateW) gap() float32 { return w.tk.StarGap }

func (w *RateW) height() float32 {
	h := w.tk.Height
	switch w.csize {
	case Small:
		h = w.tk.HeightSM
	case Large:
		h = w.tk.HeightLG
	}
	if h > 0 {
		return h
	}
	return max(22, w.starSize()+2)
}

func (w *RateW) label(v float64) string {
	if w.showScore {
		if w.scoreFmt != nil {
			return w.scoreFmt(v)
		}
		return formatRateScore(v)
	}
	if len(w.texts) > 0 && v > 0 {
		i := int(math.Ceil(v)) - 1
		if i >= 0 && i < len(w.texts) {
			return w.texts[i]
		}
	}
	return ""
}

func formatRateScore(v float64) string {
	if v == math.Trunc(v) {
		return itoaEnt(int(v))
	}
	return itoaEnt(int(v)) + ".5"
}

func (w *RateW) labelWidth() float32 {
	mw := float32(0)
	st := w.c.style(w.th.FontSize, text.Regular)
	if w.showScore {
		mw = text.Width("0.5", st)
		if w.scoreFmt != nil {
			for i := 0; i <= 2*w.count; i++ {
				mw = max(mw, text.Width(w.scoreFmt(float64(i)/2), st))
			}
		}
	}
	for _, t := range w.texts {
		mw = max(mw, text.Width(t, st))
	}
	if mw > 0 {
		mw += 8
	}
	return mw
}

func (w *RateW) measure(_, _ float32) geom.Size {
	s, g := w.starSize(), w.gap()
	return geom.Size{W: float32(w.count)*s + float32(w.count-1)*g + w.labelWidth(), H: w.height()}
}

// valueAt maps a pointer x (absolute) to a rating; stars fill from the
// inline start (the right edge in RTL).
func (w *RateW) valueAt(r geom.Rect, x float32) float64 {
	s, g := w.starSize(), w.gap()
	dx := w.c.inline(r).Off(x)
	if dx < 0 {
		return 0
	}
	i := int(dx / (s + g))
	if i >= w.count {
		return 0
	}
	frac := (dx - float32(i)*(s+g)) / s
	if frac > 1 { // in the gap: count as the full star
		frac = 1
	}
	if w.half && frac < 0.5 {
		return float64(i) + 0.5
	}
	return float64(i + 1)
}

func (w *RateW) set(v float64) {
	v = math.Max(0, math.Min(float64(w.count), v))
	if !w.half {
		v = math.Round(v)
	} else {
		v = math.Round(v*2) / 2
	}
	if v != w.val.Get(w.c) {
		w.val.Set(v)
		w.changed = true
		w.c.touch()
	}
}

func (w *RateW) finish() {
	if w.dis() {
		return
	}
	c := w.c
	if v, ok := c.takeSetNumber(w.n.id); ok {
		w.set(v)
	}
	r, ok := c.RectOf(w.n.id)
	if len(w.tips) != 0 {
		if i := int(math.Ceil(w.hoveredValue())) - 1; i >= 0 && i < len(w.tips) && w.tips[i] != "" {
			s, g := w.starSize(), w.gap()
			typoTip(c, w.n.id, c.inline(r).Rect(float32(i)*(s+g), r.Y+(r.H-s)/2, s, s), w.tips[i])
		}
	}
	if w.ia.Clicked && ok && c.pointerPos().X > 0 {
		v := w.valueAt(r, c.pointerPos().X)
		if v > 0 {
			if w.allowClear && v == w.val.Get(w.c) {
				v = 0
			}
			w.set(v)
		}
	}
	step := 1.0
	if w.half {
		step = 0.5
	}
	for _, k := range c.KeysFor(w.n.id) {
		if !k.Down || w.noKeys {
			continue
		}
		// The arrow toward the filled side's growth (the inline end)
		// increases: Left in RTL.
		prev, next := c.inlineKey(k.Key)
		switch {
		case next || k.Key == input.KeyUp:
			w.set(w.val.Get(w.c) + step)
		case prev || k.Key == input.KeyDown:
			w.set(w.val.Get(w.c) - step)
		}
		switch k.Key {
		case input.KeyHome:
			w.set(0)
		case input.KeyEnd:
			w.set(float64(w.count))
		}
	}
}

// colors returns the active and empty star colors for the shown value v.
func (w *RateW) colors(v float64) (on, off theme.Color) {
	tk := w.tk
	on, off = tk.StarColor, tk.StarBg
	if w.dis() {
		off = tk.StarBgDisabled
	}
	if w.voidSet {
		off = w.voidCol
	}
	switch n := len(w.cols); {
	case w.colSet:
		on = w.col
	case n == 1:
		on = w.cols[0]
	case n >= 3:
		switch {
		case v <= w.low:
			on = w.cols[0]
		case v < w.high: // Element: the high threshold itself is excluded
			on = w.cols[1]
		default:
			on = w.cols[2]
		}
	case n == 2:
		on = w.cols[0]
		if v > w.low {
			on = w.cols[1]
		}
	}
	return on, off
}

func (w *RateW) paint(l *paint.List, r geom.Rect) {
	c, th, tk := w.c, w.th, w.tk
	s, g := w.starSize(), w.gap()
	if th.Flavor == theme.StyleShadcn && w.dis() {
		l.Opacity(0.5) // disabled:opacity-50
		defer l.Pop()
	}
	v := w.val.Get(w.c)
	hv := float64(0)
	if !w.dis() && w.ia.Hovered() {
		hv = w.valueAt(r, c.pointerPos().X)
	}
	if hv > 0 {
		v = hv
	}
	on, off := w.colors(v)
	y := r.Y + (r.H-s)/2
	hoverIdx := -1
	if hv > 0 && tk.StarHoverScale != 1 {
		hoverIdx = int(math.Ceil(hv)) - 1
	}
	in := c.inline(r)
	for i := 0; i < w.count; i++ {
		x := in.X(float32(i)*(s+g), s)
		target := float32(1)
		if i == hoverIdx {
			target = tk.StarHoverScale
		}
		sc := c.Anim(w.n.id, "rate-s"+itoaEnt(i), target, th.DurationMid)
		sr := geom.Rect{X: x + s/2 - s*sc/2, Y: y + s/2 - s*sc/2, W: s * sc, H: s * sc}
		fill := v - float64(i)
		switch {
		case fill >= 1:
			w.drawStar(l, sr, i, on, true)
		case fill >= 0.5:
			w.drawStar(l, sr, i, off, false)
			// The half at the inline start.
			half := geom.Rect{X: sr.X - 1, Y: sr.Y - 1, W: sr.W/2 + 1, H: sr.H + 2}
			if c.IsRTL() {
				half.X = sr.X + sr.W/2
			}
			l.Clip(half, geom.Radii{})
			w.drawStar(l, sr, i, on, true)
			l.Pop()
		default:
			w.drawStar(l, sr, i, off, false)
		}
	}
	if w.ia.FocusVisible() {
		fw := float32(w.count)*s + float32(w.count-1)*g
		full := in.Rect(0, y, fw, s)
		entFocusRing(c, l, full, 4)
	}
	if lb := w.label(v); lb != "" {
		off := float32(w.count)*s + float32(w.count-1)*g + 8
		col := tk.TextColor
		if w.showScore {
			col = tk.ScoreColor
			if col.A == 0 {
				col = on
			}
		}
		if w.dis() && tk.TextColorDisabled.A > 0 {
			col = tk.TextColorDisabled
		}
		entTextIn(c, l, lb, off, r, th.FontSize, text.Regular, col, 0)
	}
}

// drawStar draws star i in col; filled tells the filled from the void
// part (for Icons).
func (w *RateW) drawStar(l *paint.List, r geom.Rect, i int, col theme.Color, filled bool) {
	ch := w.char
	if w.charFn != nil {
		ch = w.charFn(i)
	}
	if ch != "" {
		st := w.c.style(r.H, text.Regular)
		lay := text.Shape(ch, st, text.Options{NoWrap: true})
		l.Glyphs(geom.Pt(r.X+(r.W-lay.Width)/2, r.Y+(r.H-lay.Height)/2), lay.Glyphs, col)
		return
	}
	if ic := w.icOn; filled && ic != nil {
		w.c.paintIcon(l, ic, r.Expand(1), col, 0)
		return
	}
	if ic := w.icVoid; !filled && ic != nil {
		w.c.paintIcon(l, ic, r.Expand(1), col, 0)
		return
	}
	if oc := w.tk.StarOutlineColor; oc.A > 0 && (col == w.tk.StarBg || col == w.tk.StarBgDisabled) && !w.colSet && !w.voidSet {
		// Outline stars for the voids (shadcn: lucide star).
		w.c.paintIcon(l, icon.Star, r.Expand(1), oc, 0)
		return
	}
	w.c.paintIcon(l, icon.StarFilled, r.Expand(1), col, 0)
}
