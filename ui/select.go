package ui

import (
	"reflect"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/internal/flexbox"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

// FieldVariant is the frame look of an input-like selector (Ant
// variant): AutoComplete, Mentions, Select, MultiSelect, Cascader and
// TreeSelect take it. The values are the strings Input.Variant and the
// date pickers accept, so FieldVariant(s) converts a string default.
type FieldVariant string

const (
	// FieldOutlined is the default bordered frame.
	FieldOutlined FieldVariant = "outlined"
	// FieldFilled is a tinted fill whose border shows on focus.
	FieldFilled FieldVariant = "filled"
	// FieldBorderless draws no frame (the padding stays).
	FieldBorderless FieldVariant = "borderless"
	// FieldUnderlined draws only the bottom line.
	FieldUnderlined FieldVariant = "underlined"
)

// frameRadii returns rad for the variant: the underlined frame is square.
func (v FieldVariant) frameRadii(rad geom.Radii) geom.Radii {
	if v == FieldUnderlined {
		return geom.Radii{}
	}
	return rad
}

type selectState struct {
	open   bool
	active int
	query  string
	edit   editState
	panel  ID // dropdown overlay; its rect is looked up when needed
	// List scrolling: the highlight last shown, whether the list was shown
	// last frame, and the pointer then (hover only moves the highlight
	// after the pointer moves, not when the list scrolls under it).
	shown     int
	listShown bool
	ptr       geom.Point
}

// SelectW is a dropdown select.
type SelectW struct {
	_ [0]func()

	c           *Context
	th          *theme.Theme // Select theme (its Alias applied)
	n           *node
	val         *Signal[string]
	opts        []Option
	st          *selectState
	placeholder string
	search      bool
	allowClear  bool
	disabled    bool
	status      string
	variant     FieldVariant
	size        ControlSize
	changed     bool
	ia          Interaction
	prefix      *icon.Icon // Prefix icon before the value
	prefixText  string     // PrefixText before the value
	suffixIcon  *icon.Icon // SuffixIcon in place of the arrow
	z           *lazy
	observe     bool
	edID        ID
	optIDs      []ID // option nodes of the open list (ActiveDescendant)
	listID      ID
	a11yName    string // name computed for the combobox (names the listbox)

	place       Placement             // dropdown placement (Ant placement)
	labelRender func(o Option) string // text of the selected value (Ant labelRender)
	notFound    string                // empty-list text (Ant notFoundContent)
	wasOpen     bool                  // dropdown state before this build
	openChange  bool                  // the dropdown opened or closed this frame

	rx      p2bRich         // groups, remote, create, render, virtual (p2b_select.go)
	eng     *VirtualSelectW // dropdown engine while rx is in use
	created string
	isNew   bool
}

// Select adds a single-value select bound to *val.
func Select(c *Context, val *Signal[string], opts []Option) *SelectW {
	w := &SelectW{c: c, val: val, opts: opts, status: c.itemStatus, size: c.defaultSize()}
	w.th = c.ThemeFor(theme.CompSelect)
	w.n = c.add("select", "")
	w.n.ln.Dir = layout.Row
	w.n.ln.Align = layout.AlignCenter
	w.st = state[selectState](c, w.n.id, nil)
	w.wasOpen = w.st.open
	w.edID = hashID(w.n.id, "search")
	w.n.ln.Measure = nil
	w.n.paint = w.paint
	w.n.ownKeys = true
	w.n.setRole(a11y.RoleCombobox).setState(a11y.Expandable | a11y.HasPopup).fill(w)
	w.ia = c.interact(w.n, true, input.CursorPointer)
	w.rx.defaults(c)
	sb := selector{}
	sb.size = w.size
	p2bSelectDefaults(c, &sb, nil, nil, nil)
	w.allowClear, w.search, w.placeholder, w.size = sb.allowClear, sb.search, sb.placeholder, sb.size
	selDefaults(c, "Select", &w.variant, &w.place)
	w.z = c.lazy(w.n, func() {
		if w.rx.render == nil || w.observe {
			w.finish()
			return
		}
		c.body(w.n, w.finish)
	})
	return w
}

// A11yLabel sets the accessible name (inside a FormItem the item label is
// used; the placeholder is the last resort).
func (w *SelectW) A11yLabel(s string) *SelectW { w.n.setName(s); return w }

func (w *SelectW) semantics(s *a11y.Node) {
	s.Value, s.Placeholder = w.label(), w.placeholder
	if s.Name == "" {
		s.Name = w.placeholder
	}
	w.a11yName = s.Name
	if w.search {
		s.States |= a11y.Editable
	} else if !s.States.Has(a11y.Disabled) {
		s.Actions |= a11y.SetValue
	}
	if w.st.open {
		s.States |= a11y.Expanded
		s.Controls = a11y.NodeID(w.listID)
		if w.eng != nil {
			s.ActiveDescendant = a11y.NodeID(w.eng.st.activeID)
		} else if a := w.st.active; a >= 0 && a < len(w.optIDs) {
			s.ActiveDescendant = a11y.NodeID(w.optIDs[a])
		}
	}
	if w.status == "error" {
		s.States |= a11y.Invalid
	}
}

func (w *SelectW) Placeholder(s string) *SelectW { w.placeholder = s; return w }
func (w *SelectW) Searchable() *SelectW          { w.search = true; return w }
func (w *SelectW) AllowClear() *SelectW          { w.allowClear = true; return w }
func (w *SelectW) Status(s string) *SelectW      { w.status = s; return w }

// Variant sets the frame look (FieldOutlined by default).
func (w *SelectW) Variant(v FieldVariant) *SelectW { w.variant = v; return w }

// Prefix shows ic before the value (Ant prefix).
func (w *SelectW) Prefix(ic *icon.Icon) *SelectW { w.prefix = ic; return w }

// PrefixText shows s before the value (Ant prefix, Element prefix slot),
// e.g. a field name inside the frame.
func (w *SelectW) PrefixText(s string) *SelectW { w.prefixText = s; return w }

// SuffixIcon replaces the dropdown arrow with ic (Ant suffixIcon, Element
// suffix-icon); it is not rotated and also stays while searching. The
// clear button still takes its place on hover with AllowClear.
func (w *SelectW) SuffixIcon(ic *icon.Icon) *SelectW  { w.suffixIcon = ic; return w }
func (w *SelectW) Size(s ControlSize) *SelectW        { w.size = s; return w }
func (w *SelectW) Width(px float32) *SelectW          { w.n.ln.Width = px; return w }
func (w *SelectW) Layout(o ...layout.Option) *SelectW { flexbox.Apply(&w.n.ln.Style, o...); return w }
func (w *SelectW) Disabled(on bool) *SelectW {
	if on {
		w.disabled, w.n.disabled, w.n.focus, w.n.cursor = true, true, false, input.CursorNotAllowed
	}
	return w
}

// Placement sets where the dropdown opens: BottomStart (default),
// BottomEnd, TopStart or TopEnd (Ant placement bottomLeft / bottomRight /
// topLeft / topRight; Element placement). It flips when there is no room.
// ConfigProvider.Defaults("Select", "placement") takes the Ant names.
func (w *SelectW) Placement(p Placement) *SelectW { w.place = p; return w }

// LabelRender sets the text shown for the selected value (Ant
// labelRender). fn also receives values that are not among the options,
// as Option{Label: value, Value: value}.
func (w *SelectW) LabelRender(fn func(o Option) string) *SelectW { w.labelRender = fn; return w }

// NotFoundContent sets the text of an empty dropdown (Ant
// notFoundContent, Element no-data-text / no-match-text); by default the
// Locale's NoData.
func (w *SelectW) NotFoundContent(s string) *SelectW { w.notFound = s; return w }

// OpenChanged reports that the dropdown opened or closed this frame (Ant
// onOpenChange, Element visible-change); read IsOpen for the new state.
func (w *SelectW) OpenChanged() bool { w.observe = true; w.z.run(); return w.openChange }

// Open forces the dropdown open (screenshots, tests).
func (w *SelectW) Open() *SelectW {
	if !w.st.open {
		w.st.open = true
		w.st.active = max(0, w.index(w.val.Get(w.c)))
	}
	return w
}

// IsOpen reports whether the dropdown is shown.
func (w *SelectW) IsOpen() bool { return w.st.open }

// Changed reports a new selection this frame.
func (w *SelectW) Changed() bool { w.observe = true; w.z.run(); return w.changed }

// label returns the text shown for the value: the option's label, or the
// value itself when no option has it (as Ant; rc-select label ?? value),
// passed through LabelRender.
func (w *SelectW) label() string {
	v := w.val.Get(w.c)
	o, found := Option{Label: v, Value: v}, false
	if w.eng != nil {
		if v != "" {
			o.Label, found = w.eng.labelOf(v), true
		}
	} else {
		for _, x := range w.opts {
			if x.Value == v {
				o, found = x, true
				break
			}
		}
	}
	if !found && v == "" {
		return "" // no value: the placeholder shows
	}
	if w.labelRender != nil {
		return w.labelRender(o)
	}
	return o.Label
}

func (w *SelectW) filtered() []Option {
	if !w.search {
		return w.opts
	}
	return filterOptions(w.opts, w.st.query, w.rx.filter)
}

func (w *SelectW) finish() {
	if (!w.rx.loading || w.c.still()) && appendOnlyPainter(w.n.paint, reflect.ValueOf(w.paint).Pointer()) {
		w.n.registerScrollPainter("SelectW.paint", w.paint)
	}
	c := w.c
	if w.rx.render != nil {
		w.n.rs = c.rs
		w.ia = c.interact(w.n, !w.disabled, input.CursorPointer)
		w.changed, w.isNew, w.created = false, false, ""
	}
	st := w.st
	w.n.ln.Height = controlHeightOf(w.th, w.size)
	w.n.ln.Padding = geom.Insets{Left: 11, Right: 11 + 18}
	if w.th.Components.Select.InputSizing {
		// theme-chalk $select-wrapper-padding includes its inset border.
		pad := inputPaddingInline(&w.th.Components.Input, w.size) + 1
		w.n.ln.Padding.Left, w.n.ln.Padding.Right = pad, pad+18
	}
	w.prefixNode()
	// Text node for selected label / placeholder / search editor.
	ed := &node{id: w.edID, parent: w.n}
	ed.ln.Ref = ed
	ed.ln.Grow = 1
	ed.ln.Measure = func(_, _ float32) geom.Size {
		return geom.Size{W: max(80, text.Width(w.label(), c.style(selectFontSize(w.th, w.size), text.Regular))), H: 22}
	}
	w.n.kids = append(w.n.kids, ed)
	if w.search || w.labelRender != nil {
		ed.paint = w.paintValue
	} else {
		ed.registerScrollPainter("SelectW.paintValue", w.paintValue)
	}
	defer func() { w.openChange = w.st.open != w.wasOpen }()
	if w.disabled || w.n.disabled {
		st.open = false
		return
	}
	if value, ok := c.takeSetValue(w.n.id); ok {
		if option, found := w.a11yValueOption(value); found {
			w.pick(option)
		}
	}
	if w.rx.on(w.opts) {
		h := &fillVSStateOf(c, w.n.id).host
		h.place, h.notFound = w.place, w.notFound
		w.finishRich(ed)
		return
	}
	if w.ia.Clicked {
		if r := c.oldPaintRect(w.n.id); w.allowClear && w.val.Get(w.c) != "" && c.inline(r).Off(c.pointerPos().X) > r.W-30 {
			w.val.Set("")
			w.changed = true
			st.open = false
		} else if !st.open || !w.search {
			st.open = !st.open
		}
		if st.open {
			st.query = ""
			st.active = max(0, w.index(w.val.Get(w.c)))
		}
		c.touch()
	}
	if st.open && c.PressedOutside(w.n.id, st.panel) {
		st.open = false
		c.touch()
	}
	if st.open && c.EscapeAt(st.panel) {
		st.open = false
	}
	opts := w.filtered()
	if len(c.keys) != 0 && (c.focusedOn(w.n.id) || c.focusedOn(w.edID)) {
		for _, k := range c.keys {
			if !k.Down {
				continue
			}
			switch k.Key {
			case input.KeyDown:
				if !st.open {
					st.open = true
					st.active = max(0, w.index(w.val.Get(w.c)))
				} else if len(opts) > 0 {
					// Disabled options are skipped (rc-select getEnabledActiveIndex).
					st.active = msStep(opts, st.active, true)
				}
			case input.KeyUp:
				if len(opts) > 0 {
					st.active = msStep(opts, st.active, false)
				}
			case input.KeyEnter, input.KeySpace:
				if !st.open {
					st.open = true
					st.active = max(0, w.index(w.val.Get(w.c)))
				} else if k.Key == input.KeyEnter && st.active < len(opts) && !opts[st.active].Disabled {
					w.pick(opts[st.active])
				}
			}
		}
	}
	ed.aHidden = true // the search editor is part of the combobox
	if st.open && w.search {
		if !w.wasOpen || c.nodeState(nodeFocus, w.n.id) {
			c.SetFocus(w.edID)
		}
		ed.hit, ed.focus = true, true
		if c.processEdit(w.edID, &st.edit, &st.query, editConfig{}, Interaction{}).changed {
			st.active = 0
		}
	}
	if !st.open {
		if w.th.UsesElementPlusControls() {
			delete(c.anims, animKey{w.n.id, "open"})
		}
		st.listShown = false
		if c.nodeState(nodeFocus, w.edID) {
			c.SetFocus(w.n.id)
		}
		return
	}
	w.dropdown(opts)
}

// prefixNode adds the Prefix icon / PrefixText before the value (a
// decoration: the combobox is named by its label or placeholder).
func (w *SelectW) prefixNode() {
	if w.prefix == nil && w.prefixText == "" {
		return
	}
	c, th := w.c, w.th
	fs := controlFontOf(th, w.size)
	is := fs
	pn := &node{id: hashID(w.n.id, "prefix"), parent: w.n, aHidden: true}
	pn.ln.Ref = pn
	pn.ln.NoStretch = true
	pn.ln.Margin.Right = 4
	pn.ln.Measure = func(_, _ float32) geom.Size {
		wd := float32(0)
		if w.prefix != nil {
			wd = is
		}
		if w.prefixText != "" {
			if wd > 0 {
				wd += 4
			}
			wd += text.Width(w.prefixText, c.style(fs, text.Regular))
		}
		return geom.Size{W: wd, H: 22}
	}
	pn.paint = func(l *paint.List, r geom.Rect) {
		col := th.TextTertiary
		if w.disabled || w.n.disabled {
			col = th.TextDisabled
		}
		s := c.inline(r)
		off := float32(0)
		if w.prefix != nil {
			c.paintIcon(l, w.prefix, s.Rect(0, r.Y+(r.H-is)/2, is, is), col, 0)
			off = is + 4
		}
		if w.prefixText != "" {
			entTextIn(c, l, w.prefixText, off, r, fs, text.Regular, col, r.W-off+1)
		}
	}
	w.n.kids = append(w.n.kids, pn)
}

func (w *SelectW) index(v string) int {
	for i, o := range w.filtered() {
		if o.Value == v {
			return i
		}
	}
	return -1
}

func (w *SelectW) pick(o Option) {
	if w.val.Get(w.c) != o.Value {
		w.val.Set(o.Value)
		w.changed = true
	}
	w.st.open = false
	w.st.query = ""
	w.c.SetFocus(w.n.id)
	w.c.touch()
}

// a11yValueOption resolves the bound option value, independently of the
// displayed label, search results, or visible portion of the dropdown.
func (w *SelectW) a11yValueOption(value string) (Option, bool) {
	if w.search || w.disabled || w.n.disabled {
		return Option{}, false
	}
	find := func(options []Option) (Option, bool) {
		for _, option := range options {
			if option.Value == value && !option.Disabled {
				return option, true
			}
		}
		return Option{}, false
	}
	if len(w.rx.groups) == 0 {
		return find(w.opts)
	}
	for _, group := range w.rx.groups {
		if option, ok := find(group.Options); ok {
			return option, true
		}
	}
	return Option{}, false
}

func (w *SelectW) dropdown(opts []Option) {
	c, th := w.c, w.th
	tk := &th.Components.Select
	el := th.Flavor == theme.Element
	var a float32
	if th.UsesElementPlusControls() {
		a = c.anim(w.n.id, "open", 0, 1, th.DurationSlow, elementFastEase)
	} else {
		a = c.AnimFrom(w.n.id, "open", 0, 1, th.DurationMid)
	}
	st := w.st
	follow := !st.listShown || st.active != st.shown
	updateHover := func() {
		p := c.pointerPos()
		if st.ptr == p {
			return
		}
		st.ptr = p
		hot := c.hotID()
		for i, id := range w.optIDs {
			if hot == id && !opts[i].Disabled {
				st.active, st.shown = i, i
				return
			}
		}
	}
	optH := tk.OptionHeight
	listH := selectListHeight(w.rx.listH, 256)
	off := float32(4)
	if th.UsesElementPlusControls() {
		off = 12 // Element Plus select.mjs offset default.
	}
	ov := inlineOverlay(c, OverlayOptions{Anchor: w.n.id, Place: w.place, Offset: off, MatchWidth: true, Flip: true}, func() {
		if len(opts) == 0 {
			Empty(c).Simple().Description(selEmptyText(c, w.notFound))
			return
		}
		sb := Scroll(c, func() { w.options(opts, optH) }, layout.MaxH(listH))
		sb.n.setRole(a11y.RoleListbox)
		if c.a11yOn {
			// The page (and the combobox) is visited before this overlay.
			sb.n.fill(semFunc(func(s *a11y.Node) { s.Name = w.a11yName }))
		}
		w.listID = sb.n.id
		if follow && st.active >= 0 {
			// Keep the highlighted option (the value on open) in view.
			s := sb.s
			view := min(fillViewH(sb, listH), float64(listH))
			top, h := float64(st.active)*float64(optH), float64(optH)
			if top < s.off.Y {
				s.off.Y = top
			} else if top+h > s.off.Y+view {
				s.off.Y = top + h - view
			}
		}
	}, layout.PadVH(4, 4))
	st.shown, st.listShown = st.active, true
	if el {
		ov.n.ln.Padding = geom.VH(6, 0)
	}
	ov.Bg(tk.PopupBg).Radius(tk.PopupRadius).Shadow(tk.PopupShadow)
	ov.Paint(func(*paint.List, geom.Rect) { updateHover() })
	if tk.PopupBorderColor.A > 0 {
		ov.Border(1, tk.PopupBorderColor)
	}
	ov.Opacity(a)
	ov.n.clip = true
	if th.UsesElementPlusControls() {
		elementPopupArrow(c, ov.n.id, tk.PopupBg, tk.PopupBorderColor)
		elementPopupZoom(c, ov.n.id, a)
	}
	w.st.panel = ov.n.id
}

// options builds the option rows of the dropdown list.
func (w *SelectW) options(opts []Option, optH float32) {
	c, th := w.c, w.th
	tk := &th.Components.Select
	el := th.Flavor == theme.Element
	{
		w.optIDs = w.optIDs[:0]
		for i, o := range opts {
			i, o := i, o
			it := c.add("option", o.Label)
			w.optIDs = append(w.optIDs, it.id)
			it.setRole(a11y.RoleOption).setState(a11y.Selectable).stateIf(o.Value == w.val.Get(w.c), a11y.Selected)
			it.ln.Height = optH
			it.ln.Measure = func(_, _ float32) geom.Size {
				return geom.Size{W: text.Width(o.Label, c.style(th.FontSize, text.Semibold)) + 24, H: 32}
			}
			ia := c.interact(it, false, input.CursorPointer)
			if o.Disabled {
				it.disabled = true
				it.cursor = input.CursorNotAllowed
			}
			if ia.Clicked && !o.Disabled {
				w.pick(o)
			}
			sel := o.Value == w.val.Get(w.c)
			it.paint = func(l *paint.List, r geom.Rect) {
				c.readPaintOption()
				if th.Flavor == theme.StyleShadcn {
					entPaintOption(c, l, r, o.Label, entOptState{selected: sel, active: w.st.active == i, disabled: o.Disabled})
					return
				}
				col := tk.ContentColor
				wt := text.Regular
				if el {
					col = th.TextSecondary
				}
				if !el {
					r = r.Inset(geom.Insets{})
				}
				rad := geom.Rad(th.RadiusSM)
				if el {
					rad = geom.Radii{}
				}
				switch {
				case o.Disabled:
					col = th.TextDisabled
				case sel:
					col, wt = tk.OptionSelectedColor, themeWeight(tk.OptionSelectedFontWeight)
					if !el || w.st.active == i {
						bg := tk.OptionSelectedBg
						if el {
							bg = tk.OptionActiveBg
						}
						l.Fill(r, rad, bg)
					}
				case w.st.active == i:
					l.Fill(r, rad, tk.OptionActiveBg)
				}
				padL := tk.OptionPadding
				lay := text.Shape(o.Label, c.style(tk.OptionFontSize, wt), text.Options{NoWrap: true, Ellipsis: true, MaxWidth: r.W - padL - 12})
				l.Glyphs(geom.Pt(c.inline(r).X(padL, lay.Width), r.Y+(r.H-lay.Height)/2), lay.Glyphs, col)
			}
		}
	}
}

func (w *SelectW) paint(l *paint.List, r geom.Rect) {
	c, th := w.c, w.th
	rad := geom.Rad(selectRadius(th, w.size))
	dis := w.disabled || w.n.disabled
	focus := w.st.open || c.focusedOn(w.n.id) || c.focusedOn(w.edID)
	c.paintFrameWith(l, r, w.variant.frameRadii(rad), w.n.id, frameState{hover: w.ia.Hovered(), focus: focus, disabled: dis, status: w.status, variant: string(w.variant)}, selectFrameTok(th))
	is, right, col := entArrowLook(c)
	if th.Flavor == theme.Element {
		is, col = 12, th.TextTertiary
	}
	x := c.inline(r).X(r.W-right-is, is) // arrow / clear at the inline end
	y := r.Y + (r.H-is)/2
	if w.allowClear && w.val.Get(w.c) != "" && w.ia.Hovered() && !dis {
		entClearIcon(c, l, geom.Rect{X: x, Y: y, W: is, H: is})
		return
	}
	if w.rx.loading && w.suffixIcon == nil { // Ant: a custom suffix wins over loading
		selSpinner(c, l, geom.Rect{X: x, Y: y, W: is, H: is})
		return
	}
	ic := icon.Down
	ang := 0.0
	if w.suffixIcon != nil {
		ic = w.suffixIcon
	} else if w.search && w.st.open {
		ic = icon.Search
	} else if th.Flavor == theme.Element {
		ang = float64(c.Anim(w.n.id, "arrow", b2f(w.st.open), th.DurationMid)) * 3.14159
	}
	c.paintIcon(l, ic, geom.Rect{X: x, Y: y, W: is, H: is}, col, ang)
}

func (w *SelectW) paintValue(l *paint.List, r geom.Rect) {
	c, th := w.c, w.th
	st := c.style(selectFontSize(th, w.size), text.Regular)
	dis := w.disabled || w.n.disabled
	col := th.Components.Select.ContentColor
	if dis {
		col = th.TextDisabled
	}
	l.Clip(r, geom.Radii{})
	defer l.Pop()
	if w.search && w.st.open {
		ph := w.label()
		if ph == "" {
			ph = w.placeholder
		}
		c.entPaintEdit(l, r, w.edID, &w.st.edit, w.st.query, st, col, entryPlaceholderColor(th, dis), ph, false)
		return
	}
	s, ccol := w.label(), col
	if s == "" {
		s, ccol = w.placeholder, entryPlaceholderColor(th, dis)
	}
	lay := text.Shape(s, st, text.Options{NoWrap: true, Ellipsis: true, MaxWidth: r.W})
	l.Glyphs(geom.Pt(c.inline(r).X(0, lay.Width), r.Y+(r.H-lay.Height)/2), lay.Glyphs, ccol)
}
