package ui

import (
	"strings"
	"time"
	"unicode"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/internal/flexbox"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

type mtState struct {
	edit   editState
	pop    entPopup
	active int
	skip   int // trigger position dismissed with Escape / outside click (-1 none)
	init   bool
	remote remoteSearch  // debounce of Remote calls
	filt   msFilterCache // matches of a long list for the current query
	textW  msTextW       // label widths of the options
}

// MentionsW is a multi-line input that suggests options after a trigger
// character such as '@'.
type MentionsW struct {
	stamp widgetSliceVersion
	_     [0]func()

	c           *Context
	box, ed     *node
	val         *Signal[string]
	opts        []Option
	prefixes    []string
	remote      func(prefix, query string)
	debounce    time.Duration
	loading     bool
	st          *mtState
	rows        int
	placeholder string
	status      string
	variant     FieldVariant
	size        ControlSize
	disabled    bool
	forced      bool
	observe     bool
	changed     bool
	cleared     bool
	selected    string
	allowClear  bool
	whole       bool
	wholeCheck  func(prefix, value string) bool
	boxIA, edIA Interaction
	z           *lazy
	optIDs      fillIDs // suggestion nodes (ActiveDescendant)
	listID      ID
	split       string    // text inserted after a mention (Ant split, " ")
	place       Placement // BottomStart (default) or TopStart (Ant placement)
	virt        int       // Virtual: 0 auto (long lists), 1 always, -1 never

}

// Mentions adds a mention input bound to *val with candidate opts.
func Mentions(c *Context, val *Signal[string], opts []Option) *MentionsW {
	w := &MentionsW{c: c, val: val, opts: opts, stamp: c.optionSliceVersion(opts), prefixes: []string{"@"}, debounce: remoteDebounce, rows: 1, status: c.itemStatus, size: c.defaultSize()}
	w.box = c.add("mentions", "")
	w.st = state[mtState](c, hashID(w.box.id, "mt"), nil)
	if !w.st.init {
		w.st.skip, w.st.init = -1, true
	}
	w.ed = &node{id: hashID(w.box.id, "editor"), parent: w.box, disabled: w.box.disabled}
	w.ed.ln.Ref = w.ed
	w.ed.ln.Grow = 1
	w.ed.ln.Measure = func(_, _ float32) geom.Size { return geom.Size{W: 200, H: 22} }
	w.box.kids = append(w.box.kids, w.ed)
	w.box.paint = w.paintBox
	w.ed.paint = w.paintText
	w.ed.ownKeys = true
	w.edIA = c.interact(w.ed, true, input.CursorText)
	w.boxIA = c.interact(w.box, false, input.CursorText)
	w.ed.setRole(a11y.RoleTextbox).setState(a11y.Multiline | a11y.HasPopup).fill(w)
	w.split = " "
	w.configDefaults()
	selDefaults(c, "Mentions", &w.variant, &w.place) // "top" / "bottom" or a Placement
	// antd Mentions placement "top" / "bottom": the list opens at the
	// start edge above or below the input, not centered.
	switch w.place {
	case Top:
		w.place = TopStart
	case Bottom:
		w.place = BottomStart
	}
	w.z = c.lazy(w.box, func() {
		if w.observe {
			w.finish()
			return
		}
		c.body(w.box, w.finish)
	})
	return w
}

// A11yLabel sets the accessible name (inside a FormItem the item label is
// used; the placeholder is the last resort).
func (w *MentionsW) A11yLabel(s string) *MentionsW { w.ed.setName(s); return w }

func (w *MentionsW) semantics(s *a11y.Node) {
	s.Value, s.Placeholder = w.val.Get(w.c), w.placeholder
	if s.Name == "" {
		s.Name = w.placeholder
	}
	if w.status == "error" {
		s.States |= a11y.Invalid
	}
	if w.st.pop.open && w.listID != 0 {
		s.Controls = a11y.NodeID(w.listID)
		if id := w.optIDs.at(w.st.active); id != 0 {
			s.ActiveDescendant = a11y.NodeID(id)
		}
	}
}

func (w *MentionsW) Placeholder(s string) *MentionsW { w.placeholder = s; return w }
func (w *MentionsW) Status(s string) *MentionsW      { w.status = s; return w }
func (w *MentionsW) Size(s ControlSize) *MentionsW   { w.size = s; return w }
func (w *MentionsW) Rows(n int) *MentionsW           { w.rows = max(1, n); return w }
func (w *MentionsW) Width(px float32) *MentionsW     { w.box.ln.Width = px; return w }
func (w *MentionsW) Layout(o ...layout.Option) *MentionsW {
	flexbox.Apply(&w.box.ln.Style, o...)
	return w
}

// Variant sets the frame look (FieldOutlined by default).
func (w *MentionsW) Variant(v FieldVariant) *MentionsW { w.variant = v; return w }

// AllowClear shows a clear button at the inline end of the first line
// while the input has text (Ant allowClear).
func (w *MentionsW) AllowClear() *MentionsW { w.allowClear = true; return w }

// Cleared reports that the clear button emptied the input this frame.
func (w *MentionsW) Cleared() bool { w.observe = true; w.z.run(); return w.cleared }

// Whole makes Backspace delete a mention as one unit (Element whole):
// with the caret right after a mention ("@name", or "@name " as inserted
// by a pick), one Backspace removes the whole mention. A mention is a
// trigger prefix at the start of a word followed by non-space text; see
// WholeCheck to restrict which ones count.
func (w *MentionsW) Whole() *MentionsW { w.whole = true; return w }

// WholeCheck decides which mentions Whole deletes as a unit (Element
// check-is-whole): fn receives the trigger prefix and the text after it.
// Implies Whole.
//
//	ui.Mentions(c, &msg, users).WholeCheck(func(p, v string) bool { return known[v] })
func (w *MentionsW) WholeCheck(fn func(prefix, value string) bool) *MentionsW {
	w.whole, w.wholeCheck = true, fn
	return w
}

// Split sets the text inserted after a picked mention (Ant split, default
// " "; Element split). "" inserts nothing.
func (w *MentionsW) Split(s string) *MentionsW { w.split = s; return w }

// Placement opens the suggestions below (BottomStart, default) or above
// (TopStart) the input (Ant placement "bottom" / "top", Element
// placement); ConfigProvider.Defaults("Mentions", "placement") takes
// "top" / "bottom".
func (w *MentionsW) Placement(p Placement) *MentionsW { w.place = p; return w }

// Prefix sets the trigger characters (default "@").
func (w *MentionsW) Prefix(p ...string) *MentionsW { w.prefixes = p; return w }

// Remote turns on server-side suggestions: after an edit at an active
// mention, fn receives its trigger prefix and the text typed after it once
// Debounce (300ms by default) has passed, on the UI thread. Start the
// request in the background, pass Loading(true) while it runs, then
// replace the options given to Mentions (shown as-is, not filtered by the
// query) and wake the window with Invalidate.
//
//	ui.Mentions(c, &msg, users).Remote(func(p, q string) { go lookup(p, q) }).Loading(busy)
func (w *MentionsW) Remote(fn func(prefix, query string)) *MentionsW { w.remote = fn; return w }

// Debounce sets the delay before a Remote call.
func (w *MentionsW) Debounce(d time.Duration) *MentionsW { w.debounce = d; return w }

// Loading shows a spinner and the loading text in the suggestions (in
// place of the options with Remote, or when there are none).
func (w *MentionsW) Loading(on bool) *MentionsW { w.loading = on; return w }

func (w *MentionsW) Disabled(on bool) *MentionsW {
	if on {
		w.disabled = true
		w.box.disabled, w.ed.disabled, w.ed.focus = true, true, false
		w.box.cursor, w.ed.cursor = input.CursorNotAllowed, input.CursorNotAllowed
	}
	return w
}

// Virtual forces the virtual suggestion list on or off; by default lists
// longer than 100 suggestions are virtual (only the visible rows and the
// keyboard row are built; the list keeps the width, height and scroll
// range of the full list, but suggestions out of view are not in the
// accessibility tree). Labels, values and Disabled are always read live.
// A virtual list keeps which options match while the options slice
// (identity and length), the query and the source signal version stay the same, and
// measures label widths once per slice, source signal version and theme: an option
// renamed in place (same slice, same length) does not join or leave the
// matches, nor change the list's width, until the query, the slice or the
// source signal version (or the theme pointer) changes. Virtual(false) builds every
// row.
func (w *MentionsW) Virtual(on bool) *MentionsW { w.virt = p2bVirtualMode(on); return w }

// Open forces the suggestions open when a trigger is at the caret (tests,
// screenshots).
func (w *MentionsW) Open() *MentionsW {
	w.forced = true
	return w
}

// IsOpen reports whether suggestions are shown.
func (w *MentionsW) IsOpen() bool { w.observe = true; w.z.run(); return w.st.pop.open }

// Changed reports an edit this frame.
func (w *MentionsW) Changed() bool { w.observe = true; w.z.run(); return w.changed }

// Selected returns the option value inserted this frame ("" if none).
func (w *MentionsW) Selected() string { w.observe = true; w.z.run(); return w.selected }

// Query returns the mention being typed at the caret: its trigger prefix
// and the text after it; ok is false when the caret is not in a mention.
// Read it after the build (or from a Remote callback) to drive
// suggestions yourself.
func (w *MentionsW) Query() (prefix, query string, ok bool) {
	w.observe = true
	w.z.run()
	pos, p, q := w.trigger()
	return p, q, pos >= 0
}

// trigger finds the active mention before the caret: the index of the
// prefix rune, the prefix and the typed query.
func (w *MentionsW) trigger() (int, string, string) {
	value := w.val.Get(w.c)
	if w.changed {
		value = w.val.Peek()
	}
	rs := []rune(value)
	cur := clampIdx(w.st.edit.cur, len(rs))
	if w.st.edit.hasSel() {
		return -1, "", ""
	}
	for i := cur - 1; i >= 0; i-- {
		r := rs[i]
		for _, p := range w.prefixes {
			if string(r) == p && (i == 0 || unicode.IsSpace(rs[i-1])) {
				return i, p, string(rs[i+1 : cur])
			}
		}
		if unicode.IsSpace(r) {
			break
		}
	}
	return -1, "", ""
}

// filtered returns the options whose label or value contains q
// (case-insensitive), read live from the options slice.
func (w *MentionsW) filtered(q string) msView {
	if w.remote != nil {
		return msAll(w.opts) // already filtered by the server
	}
	lq := strings.ToLower(q)
	return w.st.filt.get(w.opts, q, w.stamp, w.virt, func(o *Option) bool {
		return strings.Contains(strings.ToLower(o.Label), lq) || strings.Contains(strings.ToLower(o.Value), lq)
	})
}

func (w *MentionsW) font() text.Style { return w.c.style(w.c.controlFont(w.size), text.Regular) }

func (w *MentionsW) finish() {
	c, st := w.c, w.st
	w.changed, w.cleared, w.selected = false, false, ""
	w.box.rs, w.ed.rs = c.rs, c.rs
	boxCursor, editCursor := input.CursorText, input.CursorText
	if w.disabled {
		boxCursor, editCursor = input.CursorNotAllowed, input.CursorNotAllowed
	}
	w.boxIA = c.interact(w.box, false, boxCursor)
	w.edIA = c.interact(w.ed, !w.disabled, editCursor)
	if w.forced && !c.focusedOn(w.ed.id) {
		n := len([]rune(w.val.Get(c)))
		st.edit.cur, st.edit.anc = n, n
	}
	lh := w.c.Theme.LineHeightFor(c.controlFont(w.size))
	pv := (c.controlHeight(w.size) - lh) / 2
	w.box.ln.Padding = geom.VH(pv, 11)
	if w.size == Small {
		w.box.ln.Padding = geom.VH(pv, 7)
	}
	w.box.ln.Height = float32(w.rows)*lh + 2*pv
	if w.allowClear {
		w.box.ln.Padding.Right += c.controlFont(w.size) + 4
	}
	if w.disabled || w.box.disabled {
		st.pop.open = false
		return
	}
	if w.allowClear && w.val.Get(w.c) != "" {
		w.clearPart(pv, lh)
	}
	if w.boxIA.PressedNow && !w.edIA.PressedNow {
		c.SetFocus(w.ed.id)
	}
	pos, _, q := w.trigger()
	opts := w.pickable(w.filtered(q))
	if st.pop.open {
		keys := msTakeKeys(c, w.ed.id, func(k input.KeyEvent) bool {
			return k.Key == input.KeyUp || k.Key == input.KeyDown || k.Key == input.KeyEnter
		})
		for _, k := range keys {
			switch k.Key {
			case input.KeyUp, input.KeyDown:
				st.active = msStepBy(opts.len(), st.active, k.Key == input.KeyDown, func(i int) bool { return opts.at(i).Disabled })
			case input.KeyEnter:
				if st.active >= 0 && st.active < opts.len() {
					w.insert(opts.at(st.active))
				}
			}
		}
	}
	if w.whole && w.wholeDelete() {
		w.changed = true
	}
	value := w.val.Get(c)
	if w.changed {
		value = w.val.Peek()
	}
	res := c.processEdit(w.ed.id, &st.edit, &value, editConfig{multiline: true}, w.edIA)
	if res.changed {
		w.val.Set(value)
		w.changed = true
	}
	prevPos := pos
	pos, _, q = w.trigger()
	if res.changed && w.remote != nil && pos >= 0 {
		st.remote.schedule(c, w.debounce)
	}
	st.remote.tick(c, func() {
		// The mention at the caret when the debounce ends (none: skip).
		if p, pf, pq := w.trigger(); p >= 0 && w.remote != nil {
			w.remote(pf, pq)
		}
	})
	if pos != prevPos {
		st.active = 0
	}
	if st.pop.open && c.Dismissed(st.pop.panel, w.box.id) {
		st.skip = pos
		c.touch()
	}
	if pos < 0 {
		st.skip = -1
	}
	all := w.filtered(q)
	busy := w.busy(all)
	opts = w.pickable(all)
	st.pop.open = pos >= 0 && pos != st.skip && (opts.len() > 0 || busy) &&
		(w.forced || c.focusedOn(w.ed.id) || (st.pop.open && c.focusedOn(0)))
	if st.active >= opts.len() {
		st.active = 0
	}
	if st.pop.open {
		w.dropdown(pos, q, opts, busy)
	}
}

// clearPart adds the clear button over the inline end of the first line
// (not a Tab stop, as Input's: select-all + Delete is the keyboard way).
// The current parent is the frame (lazy finish).
func (w *MentionsW) clearPart(pv, lh float32) {
	c := w.c
	is := c.controlFont(w.size)
	pad := float32(11)
	if w.size == Small {
		pad = 7
	}
	b := c.box("mt-clear", layout.Row, []layout.Option{
		layout.Abs(layout.Unset, pv+(lh-is)/2-3, pad-3, layout.Unset), layout.W(is + 6), layout.H(is + 6)})
	n := b.n
	n.label = "clear" // test locator, as Input's clear part
	n.setRole(a11y.RoleButton).setName(c.Locale().Clear)
	n.aKbd = true
	ia := c.interact(n, false, input.CursorPointer)
	n.paint = func(l *paint.List, r geom.Rect) {
		if ia.Hovered() || w.boxIA.Hovered() || w.edIA.Hovered() || c.focusedOn(w.ed.id) {
			entClearIcon(c, l, r.Expand(-3))
		}
	}
	if ia.Clicked {
		w.val.Set("")
		w.st.edit.cur, w.st.edit.anc = 0, 0
		w.st.pop.open = false
		w.changed, w.cleared = true, true
		c.SetFocus(w.ed.id)
		c.touch()
	}
}

// wholeAt returns the rune range [start, end) Backspace deletes as one
// mention with the caret at cur: a mention ending at cur, or ending one
// space before it (the space a pick inserts goes with it). ok is false
// when there is none.
func (w *MentionsW) wholeAt(rs []rune, cur int) (start, end int, ok bool) {
	if cur <= 0 || cur > len(rs) {
		return 0, 0, false
	}
	te := cur
	if unicode.IsSpace(rs[te-1]) {
		te--
	}
	i := te
	for i > 0 && !unicode.IsSpace(rs[i-1]) {
		i--
	}
	if te-i < 2 { // a prefix and at least one character
		return 0, 0, false
	}
	p := string(rs[i])
	for _, pf := range w.prefixes {
		if p != pf {
			continue
		}
		if w.wholeCheck != nil && !w.wholeCheck(p, string(rs[i+1:te])) {
			return 0, 0, false
		}
		return i, cur, true
	}
	return 0, 0, false
}

// wholeDelete takes a Backspace that sits right after a mention from the
// editor's input and deletes the mention (Whole). It reports a change.
func (w *MentionsW) wholeDelete() bool {
	c, st := w.c, w.st
	if st.edit.hasSel() {
		return false
	}
	rs := []rune(w.val.Peek())
	a, b, ok := w.wholeAt(rs, clampIdx(st.edit.cur, len(rs)))
	if !ok {
		return false
	}
	taken := false
	keys := msTakeKeys(c, w.ed.id, func(k input.KeyEvent) bool {
		if taken || k.Key != input.KeyBackspace || k.Mods != 0 {
			return false
		}
		taken = true
		return true
	})
	if len(keys) == 0 {
		return false
	}
	w.val.Set(string(append(append([]rune(nil), rs[:a]...), rs[b:]...)))
	st.edit.cur, st.edit.anc = a, a
	c.touch()
	return true
}

// busy reports whether the loading row replaces the suggestions.
func (w *MentionsW) busy(opts msView) bool {
	return w.loading && (opts.len() == 0 || w.remote != nil)
}

// pickable returns the suggestions that can be chosen: none while the
// loading row replaces them.
func (w *MentionsW) pickable(opts msView) msView {
	if w.busy(opts) {
		return msView{}
	}
	return opts
}

func (w *MentionsW) insert(o Option) {
	pos, p, _ := w.trigger()
	if pos < 0 {
		return
	}
	rs := []rune(w.val.Peek())
	cur := clampIdx(w.st.edit.cur, len(rs))
	ins := []rune(p + o.Value + w.split)
	nr := append(append(append([]rune(nil), rs[:pos]...), ins...), rs[cur:]...)
	w.val.Set(string(nr))
	w.st.edit.cur = pos + len(ins)
	w.st.edit.anc = w.st.edit.cur
	w.st.pop.open = false
	w.changed = true
	w.selected = o.Value
	w.c.SetFocus(w.ed.id)
	w.c.touch()
}

// caretAt returns the absolute position below rune index i of the editor
// (from the last frame's geometry).
func (w *MentionsW) caretAt(i int) (geom.Point, bool) {
	r, ok := w.c.RectOf(w.ed.id)
	if !ok {
		return geom.Point{}, false
	}
	lay := text.Shape(w.val.Peek(), w.font(), text.Options{MaxWidth: r.W})
	x, top, h := lay.Caret(clampIdx(i, len([]rune(w.val.Peek()))))
	return geom.Pt(r.X-w.st.edit.scroll.X+x, r.Y-w.st.edit.scroll.Y+top+h), true
}

func (w *MentionsW) dropdown(pos int, q string, opts msView, busy bool) {
	c, st := w.c, w.st
	loc := c.Locale()
	th := c.Theme
	a := c.AnimFrom(w.box.id, "ent-open", 0, 1, th.DurationMid)
	top := w.place == TopStart || w.place == TopEnd
	var sx, sy float32
	if p, ok := w.caretAt(pos); ok {
		er := c.oldPaintRect(w.ed.id)
		sx, sy = p.X-er.X, p.Y-er.Bottom()
		if c.IsRTL() {
			sx = p.X - er.Right() // BottomStart aligns the right edges in RTL
		}
		sy = max(sy, c.oldPaintRect(w.box.id).Bottom()-er.Bottom())
		if top {
			sy = c.oldPaintRect(w.box.id).Y - er.Y // above the frame
		}
	} else {
		c.animating = true // no geometry yet: ask for one more frame
	}
	place := BottomStart
	if top {
		place = TopStart
	}
	ov := inlineOverlay(c, OverlayOptions{Anchor: w.ed.id, Place: place, Offset: 4, ShiftX: sx, ShiftY: sy}, func() {
		if busy {
			entLoadingRow(c, loc.Loading, entOptionH(c))
			return
		}
		msOptionList(c, opts.len(), func(i int) (string, string, bool) {
			o := opts.at(i)
			return o.Value, o.Label, o.Disabled
		}, &st.active, nil, &w.optIDs, func(i int, l *paint.List, r geom.Rect) {
			o := opts.at(i)
			entPaintOption(c, l, r, o.Label, entOptState{active: st.active == i, disabled: o.Disabled})
		}, func(i int) { w.insert(opts.at(i)) }, w.virtual(opts, q))
	}, layout.MinW(120))
	entStylePanel(c, ov)
	ov.Style(layout.Padding(entListPad(c)))
	ov.Opacity(a)
	st.pop.panel = ov.n.id
	if !busy { // the loading row is a status, not a list
		ov.n.setRole(a11y.RoleListbox).setName(popupName(c, w.ed, w.placeholder))
		w.listID = ov.n.id
	}
}

// virtual is the virtual mode of the suggestion list: the matches of q
// keep their widest row, from label widths measured once per options
// slice; what Remote supplies is measured every frame.
func (w *MentionsW) virtual(opts msView, q string) msVirt {
	v := msVirt{mode: w.virt}
	if w.remote == nil {
		v.key = opts.key(q, w.stamp)
		tw := w.st.textW.of(w.c, w.opts, w.stamp)
		v.textEst = func(i int) float32 { return tw.est[opts.srcIndex(i)] }
		v.textExact = func(i int) float32 { return tw.measure(w.opts, opts.srcIndex(i)) }
	}
	return v
}

func (w *MentionsW) paintBox(l *paint.List, r geom.Rect) {
	c := w.c
	dis := w.disabled || w.box.disabled
	rad := w.variant.frameRadii(geom.Rad(controlRadiusOf(c.ThemeFor(theme.CompInput), w.size)))
	c.paintFrame(l, r, rad, w.box.id, frameState{
		hover: w.boxIA.Hovered() || w.edIA.Hovered(), focus: c.focusedOn(w.ed.id), disabled: dis, status: w.status, variant: string(w.variant)})
}

func (w *MentionsW) paintText(l *paint.List, r geom.Rect) {
	c, th := w.c, w.c.Theme
	col := th.Text
	if w.disabled || w.box.disabled {
		col = th.TextDisabled
	}
	l.Clip(r.Expand(1), geom.Radii{})
	c.paintEditor(l, r, w.ed.id, &w.st.edit, w.val.Peek(), w.font(), col, w.placeholder, false, true)
	l.Pop()
}
