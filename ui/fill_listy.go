package ui

// Listy (Ant Design 6.6): a data-driven list built for long data: rows
// built by a callback, optional virtual scrolling with measured (variable)
// row heights, grouping with sticky group headers, programmatic scrolling
// and a load-more footer.

import (
	"math"
	"slices"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

// Scroll alignments of Listy.ScrollToKey / ScrollToGroup.
const (
	AlignAuto   = "auto"
	AlignTop    = "top"
	AlignBottom = "bottom"
)

type fillListyState struct {
	heights map[any]float32   // measured row heights by RowKey
	hIdx    map[int32]float32 // measured row heights by index (no RowKey)
	ids     map[any]ID        // row boxes of the previous build

	rows   []fillListyRow
	groups []string
	counts []int
	index  heightIndex

	changes        rowChanges
	groupPositions []int32
	groupHeight    float32
	itemHeight     float32
	estimate       float32

	anchor    any
	anchorSet bool
	anchorOff float64
	lastOff   float64

	pending       fillListyScroll // last ScrollTo* request (re-applied while heights settle)
	pendingFrames int
}

// fillListyRow is a row: an item (index) or a group header (item -1).
type fillListyRow struct {
	item  int32
	group int32
}

type fillListyScroll struct {
	set     bool
	px      float64
	key     any
	group   string
	byKey   bool
	byGroup bool
	align   string
	offset  float64
	pxOnly  bool
}

// ListyW is a Listy list. Configure it and call Show.
type ListyW struct {
	_ [0]func()

	c         *Context
	count     int
	item      func(i int)
	key       func(i int) any
	groupKey  func(i int) string
	groupHead func(key string, count int)
	sticky    bool
	height    float32
	virtual   bool
	itemH     float32
	est       float32
	hoverable bool
	split     bool
	hasMore   bool
	loading   bool
	more      bool
	rowsOf    collectionRowSource
	stateID   ID
	req       fillListyScroll
	st        *fillListyState
	th        *theme.Theme     // ThemeFor(CompList)
	tk        *theme.ListToken // &th.Components.List (Listy* fields)

	sb         *ScrollBox
	rows       []fillListyRow
	groups     []string
	counts     []int
	first, end int
	clicked    int
	nearEnd    bool
}

// Listy starts a list of n items; item(i) builds the content of row i
// (padded 12/16 with a divider and hover background). Data changes take O(n).
// Use ListyOf for large data.
//
//	ui.Listy(c, len(users), func(i int) { ui.Text(c, users[i].Name) }).
//		Virtual().Height(400).Group(byLetter, letterHeader).Sticky().Show()
func Listy(c *Context, n int, item func(i int)) *ListyW {
	id := c.newID("fill-listy", "")
	st := state(c, id, func() fillListyState {
		return fillListyState{heights: map[any]float32{}, hIdx: map[int32]float32{}, ids: map[any]ID{}}
	})
	th := c.ThemeFor(theme.CompList)
	tk := &th.Components.List
	// antd: itemHeight = fontHeight + itemPaddingBlock * 2 (46).
	est := th.LineHeightFor(th.FontSize) + 2*tk.ListyItemPaddingBlock
	w := needShow(c, &ListyW{c: c, count: max(0, n), item: item, est: est, hoverable: true, split: true, st: st, stateID: id, clicked: -1, th: th, tk: tk})
	w.configDefaults() // Defaults("Listy", ...): split, rowHoverable
	return w
}

// ListyOf starts a keyed list over a view. Configure it and call Show.
func ListyOf[K comparable, V any](c *Context, v View[K, V], item func(K, V)) *ListyW {
	w := Listy(c, v.Len(c), nil)
	w.rowsOf = viewRows(v, item)
	return w
}

// RowKey gives indexed rows stable identities (default: the index).
// ListyOf uses the view keys.
func (w *ListyW) RowKey(fn func(i int) any) *ListyW { w.key = fn; return w }

// Group groups items by key(i) (items with equal keys are gathered in
// order of first appearance) under headers built by title(key, count).
func (w *ListyW) Group(key func(i int) string, title func(key string, count int)) *ListyW {
	w.groupKey, w.groupHead = key, title
	return w
}

// Sticky pins the current group header to the top while scrolling.
func (w *ListyW) Sticky() *ListyW { w.sticky = true; return w }

// Height fixes the viewport height; longer content scrolls.
func (w *ListyW) Height(px float32) *ListyW { w.height = px; return w }

// Virtual builds only the visible rows (needs Height).
func (w *ListyW) Virtual() *ListyW { w.virtual = true; return w }

// ItemHeight fixes every item's height (fast path; default: measured).
func (w *ListyW) ItemHeight(px float32) *ListyW { w.itemH = px; return w }

// EstimatedItemHeight is assumed for items not measured yet (default 46).
func (w *ListyW) EstimatedItemHeight(px float32) *ListyW { w.est = max(1, px); return w }

// RowHoverable toggles the row hover background (default on).
func (w *ListyW) RowHoverable(on bool) *ListyW { w.hoverable = on; return w }

// Split toggles the row dividers (default on).
func (w *ListyW) Split(on bool) *ListyW { w.split = on; return w }

// LoadMore adds a footer: a spinner while loading, "no more" when hasMore
// is false. EndReached reports when the user scrolled near it.
func (w *ListyW) LoadMore(hasMore, loading bool) *ListyW {
	w.more, w.hasMore, w.loading = true, hasMore, loading
	return w
}

// ScrollTo scrolls to a vertical pixel offset.
func (w *ListyW) ScrollTo(px float64) *ListyW {
	w.req = fillListyScroll{set: true, px: px, pxOnly: true}
	return w
}

// ScrollToKey scrolls to the item with key (RowKey) using align
// (AlignTop, AlignBottom or AlignAuto) plus offset pixels.
func (w *ListyW) ScrollToKey(key any, align string, offset float64) *ListyW {
	w.req = fillListyScroll{set: true, key: key, byKey: true, align: align, offset: offset}
	return w
}

// ScrollToGroup scrolls to a group header.
func (w *ListyW) ScrollToGroup(group string, align string, offset float64) *ListyW {
	w.req = fillListyScroll{set: true, group: group, byGroup: true, align: align, offset: offset}
	return w
}

// EndReached reports that the viewport is within 100px of the end while
// more data can be loaded (after Show).
func (w *ListyW) EndReached() bool { return w.nearEnd }

// Clicked returns the item clicked in Show.
func (w *ListyW) Clicked() (int, bool) { return w.clicked, w.clicked >= 0 }

// Range returns the rows [first, end) built by Show (headers count as rows).
func (w *ListyW) Range() (first, end int) { return w.first, w.end }

// Offset returns the scroll offset (0 without a viewport).
func (w *ListyW) Offset() float64 {
	if w.sb == nil {
		return 0
	}
	return w.sb.s.off.Y
}

// ID returns the viewport's ID (after Show; 0 without Height).
func (w *ListyW) ID() ID {
	if w.sb == nil {
		return 0
	}
	return w.sb.n.id
}

func (w *ListyW) keyOf(i int) any {
	if w.rowsOf != nil {
		return w.rowsOf.keyAt(w.c, i)
	}
	if w.key != nil {
		return w.key(i)
	}
	return i
}

// scanKey is keyOf for passes over all items: Show's cursor or height index
// already tracks the order.
func (w *ListyW) scanKey(i int) any {
	if w.rowsOf != nil {
		return w.rowsOf.scanKeyAt(w.c, i)
	}
	return w.keyOf(i)
}

// fillListyGroups orders items by group (first appearance) and returns
// the rows with headers, the group keys and their sizes.
func fillListyGroups(n int, key func(i int) string) (rows []fillListyRow, groups []string, counts []int) {
	if key == nil {
		rows = make([]fillListyRow, n)
		for i := range rows {
			rows[i] = fillListyRow{item: int32(i), group: -1}
		}
		return rows, nil, nil
	}
	gi := map[string]int{}
	var members [][]int32
	for i := 0; i < n; i++ {
		k := key(i)
		g, ok := gi[k]
		if !ok {
			g = len(groups)
			gi[k] = g
			groups = append(groups, k)
			members = append(members, nil)
		}
		members[g] = append(members[g], int32(i))
	}
	rows = make([]fillListyRow, 0, n+len(groups))
	counts = make([]int, len(groups))
	for g, ms := range members {
		counts[g] = len(ms)
		rows = append(rows, fillListyRow{item: -1, group: int32(g)})
		for _, i := range ms {
			rows = append(rows, fillListyRow{item: i, group: int32(g)})
		}
	}
	return rows, groups, counts
}

// headerH is the group header height: fontHeight + paddingXS * 2 (38).
func (w *ListyW) headerH() float32 {
	return w.th.LineHeightFor(w.th.FontSize) + 2*w.tk.ListyGroupHeaderPaddingBlock
}

func (w *ListyW) footerH() float32 { return 48 }

func (w *ListyW) rowKey(r fillListyRow) any {
	if r.item < 0 {
		return fillListyHead{w.groups[r.group]}
	}
	return w.keyOf(int(r.item))
}

type fillListyHead struct{ g string }

// heightOf returns the (measured or assumed) height of row r.
func (w *ListyW) heightOf(r fillListyRow) float32 {
	if r.item < 0 {
		return w.headerH()
	}
	if w.itemH > 0 {
		return w.itemH
	}
	if w.key == nil && w.rowsOf == nil {
		if h, ok := w.st.hIdx[r.item]; ok {
			return h
		}
		return w.est
	}
	if h, ok := w.st.heights[w.scanKey(int(r.item))]; ok {
		return h
	}
	return w.est
}

// Show builds the list.
func (w *ListyW) Show() *ListyW {
	w.c.didShow(w)
	c, st := w.c, w.st
	viewOrder := w.directRows()
	var heights *viewHeights
	refreshGroups := !viewOrder
	if w.rowsOf != nil && !viewOrder {
		edited := false
		reset := st.changes.update(c, w.stateID, w.rowsOf, false, func(Change[any]) { edited = true })
		refreshGroups = reset || edited || len(st.groupPositions) != w.count
	}
	if !viewOrder {
		if refreshGroups {
			st.rows, st.groups, st.counts = fillListyGroups(w.count, w.groupKey)
			if w.rowsOf != nil {
				st.groupPositions = slices.Grow(st.groupPositions[:0], w.count)[:w.count]
				for pos, row := range st.rows {
					if row.item >= 0 {
						st.groupPositions[row.item] = int32(pos)
					}
				}
			}
		}
		w.rows, w.groups, w.counts = st.rows, st.groups, st.counts
	} else {
		st.rows, st.groups, st.counts, st.groupPositions = nil, nil, nil, nil
		st.index = heightIndex{}
		if w.itemH <= 0 {
			id := hashID(w.stateID, "positions")
			heights = state[viewHeights](c, id, nil)
			heights.sync(c, id, w.rowsOf, w.count, w.est)
		}
	}
	n := w.rowCount()
	if w.itemH <= 0 {
		for key, id := range st.ids {
			if r, ok := c.RectOf(id); ok && r.H > 0 {
				switch {
				case heights != nil:
					heights.measure(c, w.rowsOf, key, r.H)
				case w.key == nil && w.rowsOf == nil:
					st.hIdx[int32(key.(int))] = r.H
				default:
					if st.heights[key] != r.H {
						st.heights[key] = r.H
						if w.rowsOf != nil && !viewOrder && !refreshGroups {
							if i := w.rowsOf.indexOf(c, key); i >= 0 {
								st.index.set(key, int(st.groupPositions[i]), r.H)
							}
						}
					}
				}
			}
		}
	}
	clear(st.ids)
	top := func(i int) float64 { return float64(i) * float64(w.itemH) }
	find := func(y float64) int { return min(n-1, int(y/float64(w.itemH))) }
	if !viewOrder || heights != nil {
		index := &st.index
		if heights != nil {
			index = &heights.index
		} else if refreshGroups || index.len() != n || st.itemHeight != w.itemH || st.estimate != w.est || st.groupHeight != w.headerH() {
			index.reset(n, func(i int) float32 { return w.heightOf(w.rows[i]) })
			st.itemHeight, st.estimate, st.groupHeight = w.itemH, w.est, w.headerH()
		}
		top = func(i int) float64 { return float64(index.offsetOf(i)) }
		find = func(y float64) int { return min(n-1, index.indexAt(float32(y))) }
	}
	total := top(n)
	if w.more {
		total += float64(w.footerH())
	}
	if w.height <= 0 {
		w.first, w.end = 0, n
		inlineColumn(c, func() { w.buildRows(0, n) })
		return w
	}
	inlineStack(c, func() {
		if w.virtual {
			w.sb = fillViewport(c, "fill-listy", []layout.Option{layout.H(w.height), layout.Grow(1)})
		} else {
			b := c.box("fill-listy", layout.Column, []layout.Option{layout.H(w.height), layout.Grow(1)})
			b.n.ln.ScrollY = true
			w.sb = c.finishScroll(b, nil)
		}
		view := fillViewH(w.sb, w.height)
		if w.rowsOf != nil && st.anchorSet && !w.req.set && st.pendingFrames == 0 && math.Abs(w.sb.s.off.Y-st.lastOff) < 0.5 {
			if i := w.rowsOf.indexOf(c, st.anchor); i >= 0 {
				if !viewOrder {
					i = int(st.groupPositions[i])
				}
				w.sb.s.off.Y = top(i) + st.anchorOff
			}
		}
		w.applyScroll(top, total, view)
		off := w.sb.s.off.Y
		if w.virtual {
			w.sb.s.extent.Y = total
			fillClampOff(w.sb, total, view)
			off = w.sb.s.off.Y
			w.first = max(0, find(off)-2)
			last := find(off + view)
			w.end = min(n, last+3)
			if n == 0 {
				w.first, w.end = 0, 0
			}
			w.sb.s.base.Y = top(w.first)
			st.anchorSet = false
			if w.rowsOf != nil && n > 0 {
				at := max(0, find(off))
				if !viewOrder && w.rows[at].item < 0 {
					at++
				}
				if at < n {
					item := at
					if !viewOrder {
						item = int(w.rows[at].item)
					}
					st.anchor, st.anchorSet, st.anchorOff = w.keyOf(item), true, off-top(at)
				}
			}
			st.lastOff = off
		} else {
			w.first, w.end = 0, n
		}
		w.sb.Semantics(a11y.RoleList, "")
		c.inlineBody(w.sb.n, func() { w.buildRows(w.first, w.end) })
		w.nearEnd = w.more && w.hasMore && !w.loading && off+view >= total-100
		if w.sticky && len(w.groups) > 0 && off > 0 {
			w.stickyHeader(top, find(off), off)
		}
	}, layout.H(w.height))
	return w
}

// applyScroll applies a pending ScrollTo* request.
func (w *ListyW) applyScroll(offset func(int) float64, total, view float64) {
	q := w.req
	st := w.st
	if q.set {
		// Row heights below estimates are measured once the target is
		// built, so a key / group request is re-applied for a few frames.
		st.pending, st.pendingFrames = q, 4
		if q.pxOnly {
			st.pendingFrames = 0
		}
	} else if st.pendingFrames > 0 {
		q = st.pending
		st.pendingFrames--
	} else {
		return
	}
	s := w.sb.s
	target := -1.0
	var top, h float64
	switch {
	case q.pxOnly:
		target = q.px
	case q.byKey || q.byGroup:
		if q.byKey && w.rowsOf != nil && w.groupKey == nil {
			if i := w.rowsOf.indexOf(w.c, q.key); i >= 0 {
				top, h = offset(i), offset(i+1)-offset(i)
				target = 0
			}
		} else if q.byKey && w.directRows() && w.key == nil {
			if i, ok := q.key.(int); ok && i >= 0 && i < w.count {
				top, h = offset(i), offset(i+1)-offset(i)
				target = 0
			}
		} else if q.byKey || w.groupKey != nil {
			for i := range w.rowCount() {
				r := w.rowAt(i)
				hit := false
				if q.byKey {
					hit = r.item >= 0 && w.scanKey(int(r.item)) == q.key
				} else {
					hit = r.item < 0 && w.groups[r.group] == q.group
				}
				if hit {
					top, h = offset(i), offset(i+1)-offset(i)
					target = 0
					break
				}
			}
		}
		if target < 0 {
			return
		}
		switch q.align {
		case AlignTop:
			target = top
		case AlignBottom:
			target = top + h - view
		default:
			target = s.off.Y
			if top < target {
				target = top
			} else if top+h > target+view {
				target = top + h - view
			}
		}
		target += q.offset
	}
	s.off.Y = max(0, min(target, total-view))
	// Pixel requests are applied before the visible window is built. Key
	// and group requests may need another pass as measured heights settle.
	if !q.pxOnly {
		w.c.touch()
	}
}

// Direct rows need neither a materialized row order nor, with fixed
// heights, a height index. The virtual window addresses them by index.
func (w *ListyW) directRows() bool {
	return w.groupKey == nil && (w.rowsOf != nil || w.itemH > 0)
}

func (w *ListyW) rowCount() int {
	if w.directRows() {
		return w.count
	}
	return len(w.rows)
}

func (w *ListyW) rowAt(i int) fillListyRow {
	if w.directRows() {
		return fillListyRow{item: int32(i), group: -1}
	}
	return w.rows[i]
}

func (w *ListyW) buildRows(first, end int) {
	for i := first; i < end; i++ {
		w.buildRow(w.rowAt(i))
	}
	if w.more && end == w.rowCount() {
		w.footer()
	}
}

func (w *ListyW) buildRow(r fillListyRow) {
	c, tk, st := w.c, w.tk, w.st
	k := w.rowKey(r)
	Key(c, k, func() {
		if r.item < 0 {
			w.header(r.group, false)
			return
		}
		i := int(r.item)
		opts := []layout.Option{layout.PadVH(tk.ListyItemPaddingBlock, tk.ListyItemPaddingInline)}
		if w.itemH > 0 {
			opts = append(opts, layout.H(w.itemH), layout.JustifyContent(layout.JustifyCenter))
		}
		b := c.box("fill-listy-item", layout.Column, opts)
		b.Semantics(a11y.RoleListItem, "")
		ia := c.interact(b.n, false, input.CursorDefault)
		if ia.Clicked {
			w.clicked = i
		}
		b.Body(func() {
			if w.rowsOf != nil {
				w.rowsOf.buildKey(c, k)
			} else {
				w.item(i)
			}
		})

		split := w.split
		b.Paint(func(l *paint.List, rr geom.Rect) {
			hover := w.hoverable && ia.Hovered()

			if hover {
				l.Fill(rr, geom.Radii{}, tk.ListyItemHoverBg)
			}
			if split {
				l.Fill(geom.Rect{X: rr.X, Y: rr.Bottom() - 1, W: rr.W, H: 1}, geom.Radii{}, tk.ListySplitColor)
			}
		})
		st.ids[k] = b.ID()
	})
}

// header builds a group header (also used as the sticky copy).
func (w *ListyW) header(g int32, sticky bool, opts ...layout.Option) {
	c, th, tk := w.c, w.th, w.tk
	key := w.groups[g]
	opts = append([]layout.Option{layout.H(w.headerH()), layout.PadVH(0, tk.ListyItemPaddingInline), layout.JustifyContent(layout.JustifyCenter)}, opts...)
	b := c.box("fill-listy-group", layout.Column, opts)
	b.Semantics(a11y.RoleHeading, "")
	if sticky {
		b.A11yHidden() // a copy of the real header
	}
	if sticky {
		b.n.blocks = true
		c.interact(b.n, false, input.CursorDefault)
	}
	b.Body(func() {
		if w.groupHead != nil {
			w.groupHead(key, w.counts[g])
			return
		}
		// antd group header: colorTextDescription, fontWeightStrong.
		Text(c, key).Weight(themeWeight(tk.ListyGroupHeaderFontWeight)).Color(tk.ListyGroupHeaderColor)
	})
	b.Paint(func(l *paint.List, r geom.Rect) {
		// backgroundColor colorBgContainer + a colorFillAlter layer; no rule.
		l.Fill(r, geom.Radii{}, th.BgContainer)
		l.Fill(r, geom.Radii{}, tk.ListyGroupHeaderBg)
	})
}

// stickyHeader pins the header of the group at the top of the viewport;
// the next header pushes it up as it arrives.
func (w *ListyW) stickyHeader(topOf func(int) float64, row int, off float64) {
	if row < 0 {
		return
	}
	g := w.rows[row].group
	if g < 0 {
		return
	}
	top := float32(0)
	hh := float64(w.headerH())
	for i := row + 1; i < len(w.rows); i++ {
		if w.rows[i].item < 0 {
			if d := topOf(i) - off; d < hh {
				top = float32(d - hh)
			}
			break
		}
	}
	if w.rows[row].item < 0 && topOf(row) == off {
		return // the real header sits at the top
	}
	Key(w.c, fillListyHead{"\x00sticky"}, func() {
		w.header(g, true, layout.Abs(0, top, 0, layout.Unset))
	})
}

func (w *ListyW) footer() {
	c, th := w.c, w.c.Theme
	loc := c.Locale()
	Row(c, func() {
		switch {
		case w.loading:
			Icon(c, icon.Loading).Spin().Size(14).Color(th.Primary.Base)
			Text(c, loc.Loading).Tertiary()
		case !w.hasMore:
			Text(c, loc.NoMore).Tertiary()
		}
	}, layout.H(w.footerH()), layout.Center(), layout.Gap(8))
}
