package ui

// The selector shell shared by MultiSelect, TreeSelect, Cascader and
// InputTag: the frame (border, hover / focus / status colors, size, clear
// button, arrow) and the tag area (closable tags, MaxTagCount folding into
// "+ N ...", inline search editor). Single-value selectors (TreeSelect,
// Cascader without Multiple) use the same shell with the value as text.

import (
	"strings"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

// selectorState is the retained part of a selector: the search text, its
// editor state and where the clear button was drawn.
type selectorState struct {
	edit      editState
	query     string
	clearRect geom.Rect
}

// selector lays out value tags and an inline search editor in a wrapping
// row and draws the frame, arrow and clear button. The owning widget sets
// the fields, calls build from its lazy finish and reads removed /
// chipClicked / clicked() / clearClicked() afterwards.
type selector struct {
	c           *Context
	th          *theme.Theme // Select theme (its Alias applied)
	n, ed       *node
	st          *selectorState
	ia, edIA    Interaction
	size        ControlSize
	status      string
	variant     FieldVariant // frame look (Variant of the owner)
	prefix      *icon.Icon   // decoration before the tags / value
	prefixText  string
	prefixN     *node // the prefix node while shown
	disabled    bool
	placeholder string
	allowClear  bool
	arrow       bool
	arrowIcon   *icon.Icon
	search      bool   // the editor accepts text
	open        bool   // dropdown shown (focus look, arrow rotation)
	maxCount    int    // collapse chips after this many (0 = all)
	single      string // single-value selectors: the value label
	hasValue    bool
	loading     bool      // spinner in place of the arrow (Ant loading)
	place       Placement // dropdown placement (Ant placement)
	notFound    string    // empty-list text ("" = Locale NoData)
	tagText     int       // longest chip label in runes (0 = no limit)
	// tagRest builds the text of the collapsed "+ N ..." chip from the
	// hidden labels (nil = Ant's "+ N ...").
	tagRest func(omitted []string) string

	removed     int  // chip whose close icon was clicked (-1 none)
	chipClicked bool // a chip body was clicked

	// Semantics: the frame is the combobox (the editor is part of it).
	labels   []string // selected value labels (Value of the combobox)
	listID   ID       // the popup's listbox / tree while open
	activeID ID       // highlighted item of the popup (ActiveDescendant)
}

// newSelector adds the frame node of a selector widget of the given kind.
func newSelector(c *Context, kind string) *selector {
	b := &selector{c: c, status: c.itemStatus, arrow: true, removed: -1, size: c.defaultSize()}
	b.th = c.ThemeFor(theme.CompSelect)
	b.n = c.add(kind, "")
	b.st = state[selectorState](c, hashID(b.n.id, "ms-box"), nil)
	b.ia = c.interact(b.n, false, input.CursorPointer)
	b.n.paint = b.paint
	// The frame is the combobox; keyboard focus sits in its editor (a
	// hidden part, so focus is reported here).
	b.n.setRole(a11y.RoleCombobox).setState(a11y.Expandable | a11y.HasPopup).fill(b)
	b.n.aKbd = true
	return b
}

// popupName names the selector's popup list: the explicit name, else the
// placeholder, else the generic "please select".
func (b *selector) popupName() string { return popupName(b.c, b.n, b.placeholder) }

// popupName names the popup list of trigger: its explicit accessible name,
// else placeholder, else the generic "please select".
func popupName(c *Context, trigger *node, placeholder string) string {
	if trigger.aNameSet && trigger.aName != "" {
		return trigger.aName
	}
	if placeholder != "" {
		return placeholder
	}
	return c.Locale().SelectPlaceholder
}

// semantics completes the combobox node: value (selected labels),
// placeholder fallback name, popup relations. Owners name it with
// b.n.setName (A11yLabel) and set listID / activeID while open.
func (b *selector) semantics(s *a11y.Node) {
	if b.single != "" {
		s.Value = b.single
	} else {
		s.Value = strings.Join(b.labels, ", ")
	}
	s.Placeholder = b.placeholder
	if s.Name == "" {
		s.Name = b.placeholder
	}
	if b.search {
		s.States |= a11y.Editable
	}
	if b.open {
		s.States |= a11y.Expanded
		s.Controls = a11y.NodeID(b.listID)
		s.ActiveDescendant = a11y.NodeID(b.activeID)
	}
	if b.status == "error" {
		s.States |= a11y.Invalid
	}
}

func (b *selector) font() text.Style {
	return b.c.style(selectFontSize(b.th, b.size), text.Regular)
}

func selectFontSize(th *theme.Theme, size ControlSize) float32 {
	if th.Components.Select.InputSizing {
		return inputFontSize(&th.Components.Input, size)
	}
	return controlFontOf(th, size)
}

func selectRadius(th *theme.Theme, size ControlSize) float32 {
	if radius := th.Components.Select.ControlRadius; radius > 0 {
		return radius
	}
	return controlRadiusOf(th, size)
}

// selectFrameTok reads the frame tokens of the Select component of th
// (the halo geometry and the status halos come from its Input token).
func selectFrameTok(th *theme.Theme) frameTok {
	ft := inputFrameTok(th)
	k := &th.Components.Select
	ft.bg, ft.hoverBg, ft.activeBg = k.SelectorBg, k.SelectorBg, k.SelectorBg
	if th.Flavor == theme.StyleArco {
		// Filled selectors share the Arco input's hover and focus surfaces.
		ft.hoverBg, ft.activeBg = th.FillSecondary, th.BgContainer
	}
	ft.hoverBorder, ft.activeBorder, ft.outline = k.HoverBorderColor, k.ActiveBorderColor, k.ActiveOutlineColor
	return ft
}

// build adds chips for labels and the editor. Call it from the owner's lazy
// finish (current parent is the frame).
func (b *selector) build(labels []string) {
	c, th := b.c, b.th
	n := b.n
	n.ln.Dir = layout.Row
	n.ln.Wrap = true
	n.ln.Align = layout.AlignCenter
	gap := float32(4)
	if th.Flavor == theme.Element {
		gap = 6
	}
	n.ln.Gap, n.ln.LineGap = gap, 4
	n.ln.MinH = controlHeightOf(th, b.size)
	ch := selectorTagH(c, b.size)
	pv := max(1, (controlHeightOf(th, b.size)-ch)/2)
	ais, aright, _ := entArrowLook(c)
	padR := float32(11)
	if b.arrow || b.allowClear {
		padR += 18
	}
	if th.Flavor == theme.StyleShadcn {
		padR = aright
		if b.arrow || b.allowClear {
			padR += ais + 6
		}
	}
	n.ln.Padding = geom.Insets{Top: pv, Bottom: pv, Left: 4, Right: padR}
	if b.disabled {
		n.disabled = true
		n.cursor = input.CursorNotAllowed
	}
	b.hasValue = len(labels) > 0 || b.single != ""
	b.labels = labels
	b.prefixNode()
	b.removed, b.chipClicked = selectorTags(c, labels, selTagOpts{max: b.maxCount, textLen: b.tagText, rest: b.tagRest}, !b.disabled, b.disabled, b.size, b.variant == FieldFilled)
	ed := c.add("ms-input", b.placeholder)
	b.ed = ed
	ed.aHidden = true // the editor is part of the combobox
	ed.ln.Grow = 1
	ed.disabled = b.disabled
	padL := float32(7)
	if th.Flavor == theme.Element {
		padL = 8
	}
	if th.Flavor == theme.StyleShadcn {
		padL = th.ControlPaddingH - 4
	}
	if len(labels) == 0 && b.prefix == nil && b.prefixText == "" {
		ed.ln.Margin.Left = padL
	}
	// Snapshot the query and focus together with the editor margin.
	// Measure may run repeatedly at different widths.
	query := b.st.query
	hidden := len(labels) > 0 && !b.search
	if hidden {
		ed.ln.Margin.Left = -gap
	}
	c.beforeLayout(func() {
		nextQuery := b.st.query
		nextHidden := hidden
		if len(labels) > 0 && b.search {
			nextHidden = !c.nodeState(nodeFocus, ed.id) && nextQuery == ""
			ed.ln.Margin.Left = 0
			if nextHidden {
				ed.ln.Margin.Left = -gap
			}
		}
		if nextQuery != query || nextHidden != hidden {
			query, hidden = nextQuery, nextHidden
			ed.ln.MarkDirty()
		}
	}, ed)
	fsz := b.font()
	placeholder := b.placeholder
	if b.single != "" {
		placeholder = b.single
	}
	ed.ln.Measure = func(maxW, _ float32) geom.Size {
		if hidden {
			return geom.Size{W: 0, H: ch}
		}
		w := text.Width(query, fsz) + 8
		if len(labels) == 0 && query == "" {
			w = max(w, text.Width(placeholder, fsz)+4)
		}
		return geom.Size{W: min(max(w, 8), maxW), H: ch}
	}
	ed.ownKeys = true
	cur := input.CursorPointer
	if b.search {
		cur = input.CursorText
	}
	if b.disabled {
		cur = input.CursorNotAllowed
	}
	b.edIA = c.interact(ed, true, cur)
	if b.search {
		ed.paint = b.paintEditor
	} else {
		ed.registerScrollPainter("selector.paintEditor", b.paintEditor)
	}
	if !b.disabled && ((b.ia.PressedNow && !b.edIA.PressedNow) || b.chipClicked || b.removed >= 0) {
		c.SetFocus(ed.id)
	}
}

// prefixNode adds the Prefix icon / PrefixText at the start of the row
// (a decoration: the combobox is named by its label or placeholder).
func (b *selector) prefixNode() {
	if b.prefix == nil && b.prefixText == "" {
		return
	}
	c, th := b.c, b.th
	fs := controlFontOf(th, b.size)
	is := fs
	n := c.add("selector-prefix", "")
	b.prefixN = n
	n.aHidden = true
	n.ln.NoStretch = true
	n.ln.Margin.Left = 7
	n.ln.Margin.Right = 2
	ch := selectorTagH(c, b.size)
	n.ln.Measure = func(_, _ float32) geom.Size {
		wd := float32(0)
		if b.prefix != nil {
			wd = is
		}
		if b.prefixText != "" {
			if wd > 0 {
				wd += 4
			}
			wd += text.Width(b.prefixText, b.font())
		}
		return geom.Size{W: wd, H: ch}
	}
	n.paint = func(l *paint.List, r geom.Rect) {
		col := th.TextTertiary
		if b.disabled {
			col = th.TextDisabled
		}
		off := float32(0)
		if b.prefix != nil {
			c.paintIcon(l, b.prefix, c.inline(r).Rect(0, r.Y+(r.H-is)/2, is, is), col, 0)
			off = is + 4
		}
		if b.prefixText != "" {
			entTextIn(c, l, b.prefixText, off, r, fs, text.Regular, col, r.W-off+1)
		}
	}
}

// chipCount returns the number of tag nodes in the row (the prefix and
// the editor are not tags).
func (b *selector) chipCount() int {
	n := 0
	for _, k := range b.n.kids {
		if k != b.ed && k != b.prefixN {
			n++
		}
	}
	return n
}

// focused reports whether the editor has keyboard focus.
func (b *selector) focused() bool { return b.ed != nil && b.c.focusedOn(b.ed.id) }

// clicked reports a click on the frame or editor (not on the clear icon).
func (b *selector) clicked() bool {
	return (b.ia.Clicked && !b.clearClicked()) || b.edIA.Clicked || b.chipClicked
}

// clearClicked reports a click on the clear button.
func (b *selector) clearClicked() bool {
	return b.allowClear && b.hasValue && !b.disabled && b.ia.Clicked && b.st.clearRect.Expand(3).Contains(b.c.pointerPos())
}

// takeKeys removes the key presses accepted by want from the frame's input
// (when the editor is focused) and returns them.
func (b *selector) takeKeys(want func(k input.KeyEvent) bool) []input.KeyEvent {
	if b.ed == nil {
		return nil
	}
	return msTakeKeys(b.c, b.ed.id, want)
}

// edit runs the editor (search text) and consumes remaining input.
func (b *selector) edit() editResult {
	c := b.c
	if b.disabled || b.ed == nil {
		return editResult{}
	}
	if !b.search {
		c.KeysFor(b.ed.id)
		c.TextFor(b.ed.id)
		return editResult{}
	}
	return c.processEdit(b.ed.id, &b.st.edit, &b.st.query, editConfig{}, b.edIA)
}

func (b *selector) paintEditor(l *paint.List, r geom.Rect) {
	c, th := b.c, b.th
	col := th.Components.Select.ContentColor
	if b.disabled {
		col = th.TextDisabled
	}
	ph := ""
	if b.chipCount() == 0 {
		ph = b.placeholder
	}
	editing := b.search && b.focused() && (b.open || b.st.query != "")
	if !editing {
		s, scol := ph, entryPlaceholderColor(th, b.disabled)
		if b.single != "" {
			s, scol = b.single, col
		}
		entTextIn(c, l, s, 0, r, b.font().Size, text.Regular, scol, r.W+1)
		return
	}
	if b.single != "" {
		ph = b.single
	}
	l.Clip(r.Expand(1), geom.Radii{})
	c.entPaintEdit(l, r, b.ed.id, &b.st.edit, b.st.query, b.font(), col, entryPlaceholderColor(th, b.disabled), ph, false)
	l.Pop()
}

func (b *selector) hovered(r geom.Rect) bool {
	c := b.c
	pointer, inside := c.Pointer()
	return !b.disabled && inside && r.Contains(pointer) && c.topLayer == 0
}

func (b *selector) paint(l *paint.List, r geom.Rect) {
	c, th := b.c, b.th
	rad := geom.Rad(selectRadius(th, b.size))
	hover := b.hovered(r)
	focus := b.open || b.focused()
	c.paintFrameWith(l, r, b.variant.frameRadii(rad), b.n.id, frameState{hover: hover, focus: focus && !b.disabled, disabled: b.disabled, status: b.status, variant: string(b.variant)}, selectFrameTok(th))
	is, right, _ := entArrowLook(c)
	if th.Flavor == theme.StyleShadcn {
		is = 14
	}
	// Clear button and arrow sit at the inline end.
	cr := c.inline(r).Rect(r.W-right-is, r.Y+(r.H-is)/2, is, is)
	b.st.clearRect = cr
	if b.allowClear && b.hasValue && hover {
		entClearIcon(c, l, cr)
		return
	}
	if b.loading && b.arrowIcon == nil { // Ant: a custom suffix wins over loading
		selSpinner(c, l, cr)
		return
	}
	if b.arrow {
		entArrow(c, l, r, b.n.id, b.open, b.arrowIcon)
	}
}

// selSpinner draws the loading indicator of a select (Ant LoadingOutlined
// in the suffix slot) into r.
func selSpinner(c *Context, l *paint.List, r geom.Rect) {
	th := c.ThemeFor(theme.CompSelect)
	l.Transform(geom.Translate(r.X, r.Y))
	p2bSpin(c, l, geom.R(0, 0, r.W, r.H), th.Components.Select.LoadingIconColor)
	l.Pop()
}

// ---------------------------------------------------------------------------
// Shared Select-family settings (placement, variant, empty text)

// selDefaults reads the ConfigProvider.Defaults of a select-like comp:
// "variant" (string or FieldVariant) and "placement" (a placement name
// or a Placement, see s2cPlacement). Nil targets are skipped.
func selDefaults(c *Context, comp string, variant *FieldVariant, place *Placement) {
	if variant != nil {
		if v, ok := c.ConfigProp(comp, "variant"); ok {
			switch x := v.(type) {
			case FieldVariant:
				*variant = x
			case string:
				*variant = FieldVariant(x)
			}
		}
	}
	if place != nil {
		if v, ok := c.ConfigProp(comp, "placement"); ok {
			// One parser for every placement Defaults key (s2cPlacement):
			// Ant "bottomLeft" … "topRight", Element "bottom-start" …,
			// centered "bottom" / "top", case-insensitive, or a Placement.
			if p, ok := s2cPlacement(v); ok {
				*place = p
			}
		}
	}
}

// selPanel is entPanel at place: the dropdown of a select or picker opens
// below or above its trigger, flips when there is no room, and slides in
// from the trigger side. dtPanel is the same without width matching.
func selPanel(c *Context, anchor ID, p *entPopup, match bool, place Placement, fn func()) *Box {
	if place == BottomStart {
		return entPanel(c, anchor, p, match, fn)
	}
	th := c.Theme
	a := c.AnimFrom(anchor, "ent-open", 0, 1, th.DurationMid)
	shift := (1 - a) * -4
	if placeAbove(place) {
		shift = -shift // slide in from the trigger side
	}
	ov := inlineOverlay(c, OverlayOptions{Anchor: anchor, Place: place, Offset: 4, MatchWidth: match, Flip: true, ShiftY: shift}, fn)
	entStylePanel(c, ov)
	ov.Opacity(a)
	p.panel = ov.n.id
	return ov
}

// placeAbove reports whether an overlay at p opens above its anchor.
func placeAbove(p Placement) bool { return p == Top || p == TopStart || p == TopEnd }

// selEmptyText is the text of an empty dropdown: custom (NotFoundContent)
// or the Locale's "no data".
func selEmptyText(c *Context, custom string) string {
	if custom != "" {
		return custom
	}
	return c.Locale().NoData
}

// ---------------------------------------------------------------------------
// Tags (selected values inside multiple selectors)

// selectorTagH is the chip height for a selector of the given size.
func selectorTagH(c *Context, s ControlSize) float32 {
	tk := &c.ThemeFor(theme.CompSelect).Components.Select
	switch s {
	case Small:
		return tk.MultipleItemHeightSM
	case Large:
		return tk.MultipleItemHeightLG
	}
	return tk.MultipleItemHeight
}

func selectorTagFont(c *Context, s ControlSize) float32 {
	th := c.ThemeFor(theme.CompSelect)
	if th.Flavor != theme.Ant {
		return th.FontSizeSM
	}
	if s == Small {
		return th.FontSizeSM
	}
	return th.FontSize
}

// selectorTag adds a selected-value chip into the current (row) parent; it
// shows text (label cut by MaxTagTextLength) and is named by label. It
// returns 2 when the close icon was clicked, 1 for a click elsewhere on the
// chip and 0 otherwise.
// The label starts at the inline start of the chip, the close icon sits at
// its end.
func selectorTag(c *Context, label, shown string, closable, disabled bool, size ControlSize, filled bool) int {
	th := c.ThemeFor(theme.CompSelect)
	tk := &th.Components.Select
	n := c.add("selector-tag", label)
	n.ln.NoStretch = true
	h := selectorTagH(c, size)
	fs := selectorTagFont(c, size)
	pad := float32(8)
	if size == Small {
		pad = 4
	}
	if th.Flavor == theme.Element {
		pad = 9
	}
	n.ln.Measure = func(maxW, _ float32) geom.Size {
		w := entTextW(c, shown, fs, text.Regular) + 2*pad
		if closable {
			w += 14
		}
		return geom.Size{W: min(w, maxW), H: h}
	}
	if disabled {
		n.disabled = true
	}
	ia := c.interact(n, false, input.CursorDefault)
	if closable && !disabled {
		// Exposed as the tag's remove button (Backspace in the editor
		// removes the last tag from the keyboard).
		n.setRole(a11y.RoleButton)
		n.aTarget = n.id
		if c.a11yOn {
			n.setName(c.Locale().RemoveItem(label))
		}
	}
	res := 0
	if ia.Clicked && !disabled {
		res = 1
		if r := c.oldPaintRect(n.id); closable && c.inline(r).Off(c.pointerPos().X) > r.W-pad-14 {
			res = 2
			c.touch()
		}
		if act, _, ok := c.A11yAction(n.id); ok && act == a11y.Press && closable {
			res = 2
			c.touch()
		}
	}
	n.paint = func(l *paint.List, r geom.Rect) {
		bg, fg, cl := tk.MultipleItemBg, tk.MultipleItemColor, th.TextTertiary
		rad := geom.Rad(th.RadiusSM)
		if th.Flavor == theme.Element {
			cl = th.Info.Base
			rad = geom.Rad(th.Radius)
		}
		if disabled {
			fg = th.TextDisabled
			if th.Flavor == theme.Ant {
				bg = th.Fill
				bg.A /= 2
			}
		}
		if filled && !disabled {
			// On the tinted filled frame a tag is a container chip with a
			// hairline (Ant variant="filled").
			l.Fill(r, rad, th.BgContainer)
			l.Stroke(r, rad, 1, th.Split)
		} else {
			l.Fill(r, rad, bg)
		}
		maxW := r.W - 2*pad
		if closable {
			maxW -= 14
		}
		entTextIn(c, l, shown, pad, r, fs, text.Regular, fg, maxW)
		if closable && !disabled {
			s := c.inline(r)
			hov := ia.Hovered() && s.Off(c.pointerPos().X) > r.W-pad-14
			cr := s.Rect(r.W-pad-10, r.Y+(r.H-10)/2, 10, 10)
			if th.Flavor == theme.Element {
				cr = s.Rect(r.W-pad-12, r.Y+(r.H-12)/2, 12, 12)
				if hov {
					l.Path(paint.NewPath().Circle(cr.X+6, cr.Y+6, 7), th.Info.Base)
					cl = th.BgContainer
				}
				drawIcon(l, icon.Close, cr.X+2, cr.Y+2, 8, cl)
				return
			}
			if hov {
				cl = th.Text
			}
			drawIcon(l, icon.Close, cr.X, cr.Y, cr.W, cl)
		}
	}
	return res
}

// selTagOpts controls how selectorTags shows the chips: max collapses the
// chips after it (<= 0: show all), textLen cuts longer labels to that
// many runes plus "..." (Ant maxTagTextLength) and rest builds the
// collapsed chip's text (Ant maxTagPlaceholder; nil: "+ N ...").
type selTagOpts struct {
	max     int
	textLen int
	rest    func(omitted []string) string
}

// selTagText cuts label to n runes plus "..." (n <= 0: unchanged), as
// rc-select's maxTagTextLength.
func selTagText(label string, n int) string {
	if n <= 0 {
		return label
	}
	r := []rune(label)
	if len(r) <= n {
		return label
	}
	return string(r[:n]) + "..."
}

// selectorTags adds chips for labels, collapsing everything after o.max
// into a "+ N ..." chip. It returns the index of the label whose close icon
// was clicked (-1 none) and whether any chip body was clicked.
func selectorTags(c *Context, labels []string, o selTagOpts, closable, disabled bool, size ControlSize, filled bool) (removed int, clicked bool) {
	removed = -1
	shown := len(labels)
	if o.max > 0 && shown > o.max {
		shown = o.max
	}
	for i := 0; i < shown; i++ {
		i := i
		Key(c, labels[i], func() {
			switch selectorTag(c, labels[i], selTagText(labels[i], o.textLen), closable, disabled, size, filled) {
			case 2:
				removed = i
			case 1:
				clicked = true
			}
		})
	}
	if rest := len(labels) - shown; rest > 0 {
		s := "+ " + itoaEnt(rest) + " ..."
		if o.rest != nil {
			s = o.rest(append([]string(nil), labels[shown:]...)) // a copy: fn may keep or modify it
		}
		if selectorTag(c, s, s, false, disabled, size, filled) == 1 {
			clicked = true
		}
	}
	return removed, clicked
}
