package ui

import (
	"math"
	"slices"
	"strings"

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

// msTakeKeys removes the key-down events of focused id accepted by want
// from the frame's queue and returns them; other keys stay for editors.
func msTakeKeys(c *Context, id ID, want func(k input.KeyEvent) bool) []input.KeyEvent {
	c.readInput(readKeys)
	if len(c.keys) == 0 || !c.focusedOn(id) {
		return nil
	}
	var out []input.KeyEvent
	rest := c.keys[:0:0]
	for _, k := range c.keys {
		if k.Down && want(k) {
			out = append(out, k)
		} else {
			rest = append(rest, k)
		}
	}
	c.keys = rest
	return out
}

// ---------------------------------------------------------------------------
// MultiSelect

type msState struct {
	pop    entPopup
	active int
}

// MultiSelectW is a select with multiple values shown as closable tags.
type MultiSelectW struct {
	_ [0]func()

	c       *Context
	box     *selector
	val     *Signal[[]string]
	opts    []Option
	st      *msState
	changed bool
	forced  bool
	z       *lazy
	observe bool
	optIDs  fillIDs // option nodes of the open list

	wasOpen    bool // dropdown state before this build
	openChange bool // the dropdown opened or closed this frame

	rx      p2bRich         // groups, remote, create, render, limit, virtual (p2b_select.go)
	eng     *VirtualSelectW // dropdown engine while rx is in use
	created string
	isNew   bool
}

// MultiSelect adds a multiple-choice select bound to *val (selected values).
func MultiSelect(c *Context, val *Signal[[]string], opts []Option) *MultiSelectW {
	w := &MultiSelectW{c: c, val: val, opts: opts}
	w.box = newSelector(c, "multiselect")
	w.st = state[msState](c, hashID(w.box.n.id, "ms"), nil)
	w.wasOpen = w.st.pop.open
	w.rx.defaults(c)
	p2bSelectDefaults(c, w.box, nil, nil, nil)
	selDefaults(c, "Select", &w.box.variant, &w.box.place)
	if v, ok := p2bNum(c, "Select", "maxTagTextLength"); ok {
		w.box.tagText = int(v)
	}
	w.z = c.lazy(w.box.n, func() {
		if w.rx.render == nil || w.observe {
			w.finish()
			return
		}
		c.body(w.box.n, w.finish)
	})
	return w
}

func (w *MultiSelectW) Placeholder(s string) *MultiSelectW { w.box.placeholder = s; return w }

// A11yLabel sets the accessible name (inside a FormItem the item label is
// used; the placeholder is the last resort).
func (w *MultiSelectW) A11yLabel(s string) *MultiSelectW { w.box.n.setName(s); return w }

// Searchable filters options by typing into the selector.
func (w *MultiSelectW) Searchable() *MultiSelectW { w.box.search = true; return w }

// AllowClear shows a clear-all button on hover.
func (w *MultiSelectW) AllowClear() *MultiSelectW        { w.box.allowClear = true; return w }
func (w *MultiSelectW) Status(s string) *MultiSelectW    { w.box.status = s; return w }
func (w *MultiSelectW) Size(s ControlSize) *MultiSelectW { w.box.size = s; return w }
func (w *MultiSelectW) Width(px float32) *MultiSelectW   { w.box.n.ln.Width = px; return w }
func (w *MultiSelectW) Layout(o ...layout.Option) *MultiSelectW {
	flexbox.Apply(&w.box.n.ln.Style, o...)
	return w
}

// Variant sets the frame look (FieldOutlined by default).
func (w *MultiSelectW) Variant(v FieldVariant) *MultiSelectW { w.box.variant = v; return w }

// Prefix shows ic before the tags (Ant prefix).
func (w *MultiSelectW) Prefix(ic *icon.Icon) *MultiSelectW { w.box.prefix = ic; return w }

// PrefixText shows s before the tags (Ant prefix, Element prefix slot).
func (w *MultiSelectW) PrefixText(s string) *MultiSelectW { w.box.prefixText = s; return w }

// SuffixIcon replaces the dropdown arrow with ic (Ant suffixIcon); the
// clear button still takes its place on hover with AllowClear.
func (w *MultiSelectW) SuffixIcon(ic *icon.Icon) *MultiSelectW { w.box.arrowIcon = ic; return w }

// MaxTagCount collapses tags after n into a "+ N ..." tag.
func (w *MultiSelectW) MaxTagCount(n int) *MultiSelectW { w.box.maxCount = n; return w }

// MaxTagPlaceholder builds the text of the collapsed tag from the labels
// MaxTagCount hides (Ant maxTagPlaceholder; default "+ N ...").
func (w *MultiSelectW) MaxTagPlaceholder(fn func(omitted []string) string) *MultiSelectW {
	w.box.tagRest = fn
	return w
}

// MaxTagTextLength cuts tag labels longer than n runes to n runes plus
// "..." (Ant maxTagTextLength); the accessible names keep the full label.
func (w *MultiSelectW) MaxTagTextLength(n int) *MultiSelectW { w.box.tagText = n; return w }

// Placement sets where the dropdown opens: BottomStart (default),
// BottomEnd, TopStart or TopEnd (Ant placement, Element placement); it
// flips when there is no room.
func (w *MultiSelectW) Placement(p Placement) *MultiSelectW { w.box.place = p; return w }

// NotFoundContent sets the text of an empty dropdown (Ant
// notFoundContent, Element no-data-text).
func (w *MultiSelectW) NotFoundContent(s string) *MultiSelectW { w.box.notFound = s; return w }

// OpenChanged reports that the dropdown opened or closed this frame (Ant
// onOpenChange, Element visible-change).
func (w *MultiSelectW) OpenChanged() bool { w.observe = true; w.z.run(); return w.openChange }

func (w *MultiSelectW) Disabled(on bool) *MultiSelectW {
	if on {
		w.box.disabled = true
	}
	return w
}

// Open forces the dropdown open (screenshots, tests).
func (w *MultiSelectW) Open() *MultiSelectW { w.st.pop.open, w.forced = true, true; return w }

// IsOpen reports whether the dropdown is shown.
func (w *MultiSelectW) IsOpen() bool { w.observe = true; w.z.run(); return w.st.pop.open }

// Changed reports a selection change this frame.
func (w *MultiSelectW) Changed() bool { w.observe = true; w.z.run(); return w.changed }

func (w *MultiSelectW) labelOf(v string) string {
	if w.eng != nil {
		return w.eng.labelOf(v)
	}
	for _, o := range w.opts {
		if o.Value == v {
			return o.Label
		}
	}
	return v
}

func (w *MultiSelectW) filtered() []Option {
	return filterOptions(w.opts, w.box.st.query, w.rx.filter)
}

func (w *MultiSelectW) toggle(v string) {
	if contains(w.val.Get(w.c), v) {
		w.val.Set(msWithout(w.val.Get(w.c), v))
	} else {
		w.val.Set(append(slices.Clone(append([]string(nil), w.val.Get(w.c)...)), v))
	}
	w.changed = true
	w.c.touch()
}

// msWithout returns a copy of s without v.
func msWithout(s []string, v string) []string {
	out := make([]string, 0, len(s))
	for _, x := range s {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

func (w *MultiSelectW) finish() {
	if w.rx.render != nil {
		w.box.n.rs = w.c.rs
		w.changed, w.isNew, w.created = false, false, ""
	}
	w.box.loading = w.rx.loading
	defer func() { w.openChange = w.st.pop.open != w.wasOpen }()
	if w.rx.on(w.opts) {
		w.finishRich()
		return
	}
	c, b, st := w.c, w.box, w.st
	labels := make([]string, len(w.val.Get(w.c)))
	for i, v := range w.val.Get(w.c) {
		labels[i] = w.labelOf(v)
	}
	b.open = st.pop.open
	b.build(labels)
	if b.disabled {
		st.pop.open = false
		b.open = false
		return
	}
	if b.removed >= 0 && b.removed < len(w.val.Get(w.c)) {
		w.val.Set(msWithout(w.val.Get(w.c), (w.val.Get(w.c))[b.removed]))
		w.changed = true
	} else if b.clearClicked() {
		w.val.Set(nil)
		b.st.query = ""
		w.changed = true
		st.pop.open = false
	} else if b.clicked() {
		if !st.pop.open || !b.search {
			st.pop.open = !st.pop.open
		}
		st.active = 0
		c.SetFocus(b.ed.id)
		c.touch()
	}
	if !w.forced {
		st.pop.dismiss(c, b.n.id)
	}
	if st.pop.open && c.focusedOn(0) { // presses inside the panel keep focus
		c.SetFocus(b.ed.id)
	}
	opts := w.filtered()
	keys := b.takeKeys(func(k input.KeyEvent) bool {
		switch k.Key {
		case input.KeyUp, input.KeyDown, input.KeyEnter:
			return true
		case input.KeySpace:
			return !b.search
		case input.KeyBackspace:
			return b.st.query == ""
		}
		return false
	})
	for _, k := range keys {
		switch k.Key {
		case input.KeyDown, input.KeyUp:
			if !st.pop.open {
				st.pop.open = true
				st.active = 0
				continue
			}
			st.active = msStep(opts, st.active, k.Key == input.KeyDown)
		case input.KeyEnter, input.KeySpace:
			if !st.pop.open {
				st.pop.open = true
				st.active = 0
			} else if st.active >= 0 && st.active < len(opts) && !opts[st.active].Disabled {
				w.toggle(opts[st.active].Value)
				b.st.query = ""
			}
		case input.KeyBackspace:
			if n := len(w.val.Get(w.c)); n > 0 {
				w.val.Set(append(slices.Clone([]string(nil)), (w.val.Get(w.c))[:n-1]...))
				w.changed = true
			}
		}
	}
	if b.edit().changed {
		st.pop.open = true
		st.active = 0
	}
	if !st.pop.open && b.st.query != "" && !b.focused() {
		b.st.query = ""
	}
	b.open = st.pop.open
	if st.pop.open {
		w.dropdown(w.filtered())
	}
}

// msStep moves an option index to the next enabled option.
func msStep(opts []Option, i int, down bool) int {
	return msStepBy(len(opts), i, down, func(i int) bool { return opts[i].Disabled })
}

// msOptionList renders an option list (scrolling when long) into the current
// overlay. paintRow draws row i; onClick handles a click. Rows are options
// (sel reports the selected ones, nil: none); their IDs are recorded in
// *ids (nil: not collected) for the trigger's ActiveDescendant. The caller
// marks the overlay box as the listbox.
//
// v sets the virtual mode (msVirt): a long list then builds only the
// rows in view plus the keyboard row, and sizes itself by its widest
// label, so its width, height and scroll range stay those of the full
// list.
func msOptionList(c *Context, n int, labels func(i int) (key, label string, disabled bool), active *int, sel func(i int) bool, ids *fillIDs, row func(i int, l *paint.List, r geom.Rect), onClick func(i int), v msVirt) {
	th := c.Theme
	if ids != nil {
		ids.reset()
	}
	var hoverRows fillIDs
	var follow *rowFollow
	var painted uint64
	updateHover := func() {
		if painted == c.frameSeq {
			return
		}
		painted = c.frameSeq
		hot := c.hotID()
		for k, id := range hoverRows.ids {
			if hot == id {
				*active = hoverRows.rows[k]
				if follow != nil {
					follow.seen = *active
				}
				return
			}
		}
	}
	optW := func(label string) float32 { return entTextW(c, label, th.FontSize, text.Semibold) + 2*20 + 18 }
	one := func(i int) *node {
		var it *node
		key, label, dis := labels(i)
		Key(c, key, func() {
			it = c.add("ms-option", label)
			it.setRole(a11y.RoleOption).setState(a11y.Selectable).stateIf(sel != nil && sel(i), a11y.Selected)
			if ids != nil {
				ids.add(i, it.id)
			}
			it.aKbd = true // the trigger's arrow keys move the highlight
			it.ln.Height = entOptionH(c)
			it.ln.Measure = func(_, _ float32) geom.Size {
				return geom.Size{W: optW(label), H: entOptionH(c)}
			}
			cur := input.CursorPointer
			if dis {
				it.disabled = true
				cur = input.CursorNotAllowed
			}
			ia := c.interact(it, false, cur)
			if !dis {
				hoverRows.add(i, it.id)
			}
			if ia.Clicked && !dis {
				onClick(i)
			}
			it.paint = func(l *paint.List, r geom.Rect) {
				c.readPaintOption()
				updateHover()
				row(i, l, r)
			}
		})
		return it
	}
	if n <= 8 {
		for i := range n {
			one(i)
		}
		return
	}
	rowH := entOptionH(c)
	idx := *active
	if !p2bVirtualOn(v.mode, n) {
		sb := Scroll(c, func() {
			for i := range n {
				one(i)
			}
		}, layout.MaxH(rowH*8))
		followRow(c, sb, idx, *active, 0, rowH) // keep the keyboard row in view
		follow = listFollowState(c, sb)
		return
	}
	sb := fillViewport(c, "scroll", []layout.Option{layout.MaxH(rowH * 8)})
	var wd float32
	if v.textEst != nil {
		const pad = 2*20 + 18 // as optW
		wd = fillWidestEst(c, sb.n.id, v.key, n,
			func(i int) float32 { return v.textEst(i) + pad },
			func(i int) float32 { return v.textExact(i) + pad })
	} else {
		wd = fillWidest(c, sb.n.id, v.key, n, func(i int) float32 {
			_, label, _ := labels(i)
			return optW(label)
		})
	}
	win := fillWin{rowH: float64(rowH)}
	win.build(c, sb, n, idx, func(i int) *node {
		it := one(i)
		if c.a11yOn {
			// Position in the whole list, not among the built rows.
			pos := i + 1
			it.fill(semFunc(func(s *a11y.Node) { s.PosInSet, s.SetSize = pos, n }))
		}
		return it
	})
	sb.inline(func() { fillStrut(c, wd) })
	followRow(c, sb, idx, *active, 0, rowH)
	follow = listFollowState(c, sb)
}

// msVirt is the virtual mode of msOptionList.
type msVirt struct {
	mode int // Virtual tri-state (p2bVirtualOn)
	// key identifies the rows for the widest-row cache (comparable; nil:
	// every label is measured each frame, as for Sender's and Cascader's
	// search results, whose slices are rebuilt by the caller).
	key any
	// textEst estimates the label text width of row i and textExact
	// measures it (nil: every label is measured; see fillWidestEst).
	textEst, textExact func(i int) float32
}

// msView is a list of options read live from src: all of src, or
// src[idx[i]]. Labels, values and Disabled are never copied, so an
// option changed in place shows (and picks) its current fields.
type msView struct {
	src []Option
	idx []int32
	all bool
}

func msAll(src []Option) msView { return msView{src: src, all: true} }

func (v msView) len() int {
	if v.all {
		return len(v.src)
	}
	return len(v.idx)
}

// srcIndex is the index in src of row i.
func (v msView) srcIndex(i int) int {
	if v.all {
		return i
	}
	return int(v.idx[i])
}

func (v msView) at(i int) Option { return v.src[v.srcIndex(i)] }

// key identifies the rows of v for the widest-row cache; q is the query
// they matched and ver the component's source signal version (filters cached by
// msFilterCache keep their rows while the source, the query and the
// version stay the same).
func (v msView) key(q string, ver widgetSliceVersion) any {
	if len(v.src) == 0 {
		return nil
	}
	return msViewKey{&v.src[0], len(v.src), q, ver}
}

// msViewKey identifies the rows of a msView: source slice, query and
// source signal version. Holding &src[0] keeps the caller's previous option slice
// reachable (not collected) until the key is replaced or the component's
// state is dropped: the price of never matching a new slice that reuses
// the old one's address.
type msViewKey struct {
	p   *Option
	n   int
	q   string
	ver widgetSliceVersion
}

// msFilterCache keeps the indices of the options matching a query while
// the list is virtual (more than p2bVirtualMin matches, or any number
// with Virtual(true)) and the source slice (identity and length), the
// query and the source signal version ver stay the same; a shorter list is matched
// again every frame. Only indices are kept: fields are read live from the
// source. src (&src[0]) keeps the previous option slice reachable until it
// is replaced (see msViewKey).
type msFilterCache struct {
	src *Option
	n   int
	q   string
	ver widgetSliceVersion
	idx []int32
	ok  bool
}

// get returns the options of src that match q (all of them for an empty
// query); ver is the source signal version, mode the Virtual tri-state.
func (fc *msFilterCache) get(src []Option, q string, ver widgetSliceVersion, mode int, match func(o *Option) bool) msView {
	if q == "" {
		return msAll(src)
	}
	var p *Option
	if len(src) > 0 {
		p = &src[0]
	}
	if fc.ok && fc.src == p && fc.n == len(src) && fc.q == q && fc.ver == ver {
		return msView{src: src, idx: fc.idx}
	}
	var idx []int32
	for i := range src {
		if match(&src[i]) {
			idx = append(idx, int32(i))
		}
	}
	fc.src, fc.n, fc.q, fc.ver, fc.idx = p, len(src), q, ver, idx
	fc.ok = p2bVirtualOn(mode, len(idx))
	return msView{src: src, idx: idx}
}

// msTextW holds the label text widths of every option of a source slice,
// computed once per slice (identity and length), source signal version and theme, so
// a virtual list finds its widest row after a query change without
// measuring text: an estimate for every label (pairWidths) and the exact
// width of the labels measured so far. src (&src[0]) keeps the previous
// option slice reachable until it is replaced (see msViewKey).
type msTextW struct {
	src   *Option
	n     int
	ver   widgetSliceVersion
	theme *theme.Theme
	est   []float32
	exact []float32 // NaN: not measured
	pw    pairWidths
}

// of refreshes the estimates when src, the source signal version ver or the theme
// changed. Labels the estimate does not fit are measured now.
func (m *msTextW) of(c *Context, src []Option, ver widgetSliceVersion) *msTextW {
	var p *Option
	if len(src) > 0 {
		p = &src[0]
	}
	if m.est != nil && m.src == p && m.n == len(src) && m.ver == ver && m.theme == c.Theme {
		return m
	}
	st := c.style(c.Theme.FontSize, text.Semibold)
	if !m.pw.ready || m.pw.st != st {
		m.pw.reset(st)
	}
	m.est = slices.Grow(m.est[:0], len(src))[:len(src)]
	m.exact = slices.Grow(m.exact[:0], len(src))[:len(src)]
	var prefix string
	var prefixW float32
	prev := rune(-1)
	if len(src) > 1 {
		first, last := src[0].Label, src[len(src)-1].Label
		n := 0
		for n < min(len(first), len(last)) && first[n] == last[n] && first[n] >= ' ' && first[n] < 0x7f {
			n++
		}
		if n >= 4 {
			if w, ok := m.pw.width(first[:n]); ok {
				prefix, prefixW, prev = first[:n], w, rune(first[n-1])
			}
		}
	}
	nan := float32(math.NaN())
	for i := range src {
		m.exact[i] = nan
		label := src[i].Label
		var w float32
		var ok bool
		if suffix, shared := strings.CutPrefix(label, prefix); shared {
			w, ok = m.pw.widthAfter(suffix, prefixW, prev)
		} else {
			w, ok = m.pw.width(label)
		}
		if ok {
			m.est[i] = w
			continue
		}
		w = text.Width(label, st)
		m.est[i], m.exact[i] = w, w
	}
	m.src, m.n, m.ver, m.theme = p, len(src), ver, c.Theme
	return m
}

// measure returns the exact width of label i (of the slice of the last of).
func (m *msTextW) measure(src []Option, i int) float32 {
	if w := m.exact[i]; w == w {
		return w
	}
	w := text.Width(src[i].Label, m.pw.st)
	m.exact[i] = w
	return w
}

// msStepBy moves an index among n options to the next enabled one
// (disabled reports option i; see msStep).
func msStepBy(n, i int, down bool, disabled func(i int) bool) int {
	if n == 0 {
		return 0
	}
	for range n {
		if down {
			i = (i + 1 + n) % n
		} else {
			i = (i - 1 + n) % n
		}
		if !disabled(i) {
			return i
		}
	}
	return i
}

func (w *MultiSelectW) dropdown(opts []Option) {
	c, st := w.c, w.st
	ov := selPanel(c, w.box.n.id, &st.pop, true, w.box.place, func() {
		if len(opts) == 0 {
			Empty(c).Simple().Description(selEmptyText(c, w.box.notFound))
			return
		}
		msOptionList(c, len(opts), func(i int) (string, string, bool) {
			return opts[i].Value, opts[i].Label, opts[i].Disabled
		}, &st.active, func(i int) bool { return contains(w.val.Get(w.c), opts[i].Value) }, &w.optIDs, func(i int, l *paint.List, r geom.Rect) {
			o := opts[i]
			entPaintOption(c, l, r, o.Label, entOptState{selected: contains(w.val.Get(w.c), o.Value), active: st.active == i, disabled: o.Disabled, check: true})
		}, func(i int) {
			w.toggle(opts[i].Value)
			w.box.st.query = ""
			c.SetFocus(w.box.ed.id)
		}, msVirt{mode: -1}) // long lists use the engine (finishRich) unless Virtual(false)
	})
	ov.Style(layout.Padding(entListPad(c)))
	if len(opts) > 0 {
		ov.n.setRole(a11y.RoleListbox).setState(a11y.Multiselectable)
		ov.n.setName(w.box.popupName())
		w.box.listID = ov.n.id
		w.box.activeID = 0
		if st.active >= 0 {
			w.box.activeID = w.optIDs.at(st.active)
		}
	}
}
