package ui

// Masonry (Ant Design 6): a waterfall layout that places each item in the
// currently shortest column, with responsive column counts, gutters and
// optional virtualization (only items near the viewport are built).

import (
	"slices"
	"sort"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

type fillMasonryState struct {
	heights       map[any]float32 // measured item heights (previous frames)
	ids           map[any]ID      // item boxes of the previous build
	ver           int             // bumped when a measured height changes
	changes       rowChanges
	callbackReads map[any]signalVersionRead

	// Placement cache.
	key     fillMasonryKey
	hs      []float32
	col     []int
	top     []float32
	colH    []float32
	perCol  [][]int32
	shown   []int // assignment reported by the last Show (LayoutChanged)
	exposed bool  // Assignment handed the current placement slice to a caller
}

type fillMasonryKey struct {
	n, cols       int
	gv, est       float32
	ver           int
	fixed, pinned bool
}

// MasonryW is a masonry (waterfall) layout. Configure it and call Show.
type MasonryW struct {
	_ [0]func()

	c        *Context
	count    int
	render   func(i int)
	height   func(i int) float32
	key      func(i int) any
	pin      func(i int) int
	cols     int
	colsAt   [6]int
	gh, gv   float32
	est      float32
	virtual  bool
	viewH    float32
	overscan float32
	st       *fillMasonryState
	rows     collectionRowSource
	stateID  ID

	assign  []int
	changed bool
	sb      *ScrollBox
	built   int
}

// Masonry lays out n items built by render(i) in columns, each item going
// to the shortest column so far. Data changes take O(n). Use MasonryOf for large data.
//
//	ui.Masonry(c, len(cards), func(i int) { card(i) }).Columns(4).Gutter(16).Show()
func Masonry(c *Context, n int, render func(i int)) *MasonryW {
	id := c.newID("fill-masonry", "")
	st := state(c, id, func() fillMasonryState {
		return fillMasonryState{heights: map[any]float32{}, ids: map[any]ID{}}
	})
	w := needShow(c, &MasonryW{c: c, count: max(0, n), render: render, cols: 3, est: 120, overscan: 200, st: st, stateID: id})
	// ConfigProvider.Defaults("Masonry", ...) keys: "columns" (int or
	// map[Breakpoint]int), "gutter" (px).
	var resp dataRespCols
	dataPropCols(c, "Masonry", "columns", &w.cols, &resp)
	w.colsAt = resp
	if v, ok := p2bNum(c, "Masonry", "gutter"); ok {
		w.gh, w.gv = float32(v), float32(v)
	}
	return w
}

// MasonryOf starts a waterfall layout over a keyed view.
func MasonryOf[K comparable, V any](c *Context, v View[K, V], render func(K, V)) *MasonryW {
	w := Masonry(c, v.Len(c), nil)
	w.rows = viewRows(v, render)
	return w
}

// Columns sets the column count (default 3).
func (w *MasonryW) Columns(n int) *MasonryW { w.cols = max(1, n); return w }

// ColumnsAt sets the column count from breakpoint bp upwards (Ant
// columns={{ xs: 1, sm: 2, md: 3 }}); the largest set breakpoint not above
// the window width wins, Columns is the fallback.
func (w *MasonryW) ColumnsAt(bp Breakpoint, n int) *MasonryW {
	if int(bp) < len(w.colsAt) {
		w.colsAt[bp] = max(1, n)
	}
	return w
}

// Gutter sets the horizontal and vertical spacing.
func (w *MasonryW) Gutter(px float32) *MasonryW { w.gh, w.gv = px, px; return w }

// Gutters sets horizontal and vertical spacing separately.
func (w *MasonryW) Gutters(h, v float32) *MasonryW { w.gh, w.gv = h, v; return w }

// ItemHeight gives known item heights (Ant item.height); items then get
// that fixed height. Without it heights are measured after the first
// paint (EstimatedHeight is used until then).
func (w *MasonryW) ItemHeight(fn func(i int) float32) *MasonryW { w.height = fn; return w }

// EstimatedHeight is the height assumed for items not measured yet.
func (w *MasonryW) EstimatedHeight(px float32) *MasonryW { w.est = max(1, px); return w }

// ItemKey gives items stable identities (default: the index).
func (w *MasonryW) ItemKey(fn func(i int) any) *MasonryW { w.key = fn; return w }

// ItemColumn pins items to a column (0-based; return -1 for automatic),
// so existing items keep their column when more are added.
func (w *MasonryW) ItemColumn(fn func(i int) int) *MasonryW { w.pin = fn; return w }

// Virtual scrolls the layout inside a viewport of the given height and
// builds only the items near it.
func (w *MasonryW) Virtual(height float32) *MasonryW { w.virtual, w.viewH = true, height; return w }

// Assignment returns the column of every item (after Show).
func (w *MasonryW) Assignment() []int {
	if len(w.assign) != 0 {
		w.st.exposed = true
	}
	return w.assign
}

// LayoutChanged reports that Show placed some item in another column
// than the previous Show, or the item count changed (Ant onLayoutChange;
// read the columns with Assignment).
func (w *MasonryW) LayoutChanged() bool { return w.changed }

// Built returns how many items were built by Show (virtual mode builds
// only the visible ones).
func (w *MasonryW) Built() int { return w.built }

// ID returns the viewport's ID in virtual mode (after Show).
func (w *MasonryW) ID() ID {
	if w.sb == nil {
		return 0
	}
	return w.sb.n.id
}

func (w *MasonryW) columns() int {
	bp := ScreenBreakpoint(w.c)
	for b := int(bp); b >= 0; b-- {
		if w.colsAt[b] > 0 {
			return w.colsAt[b]
		}
	}
	return w.cols
}

func (w *MasonryW) keyOf(i int) any {
	if w.rows != nil {
		return w.rows.keyAt(w.c, i)
	}
	if w.key != nil {
		return w.key(i)
	}
	return i
}

// scanKey is keyOf for placement passes: the row cursor already tracks the
// order.
func (w *MasonryW) scanKey(i int) any {
	if w.rows != nil {
		return w.rows.scanKeyAt(w.c, i)
	}
	return w.keyOf(i)
}

// fillMasonryPlace assigns items to columns greedily: the pinned column if
// valid, else the shortest one (leftmost on ties). It returns each item's
// column and top, and the column heights.
func fillMasonryPlace(heights []float32, cols int, gap float32, pin func(i int) int) (col []int, top []float32, colH []float32) {
	col = make([]int, len(heights))
	top = make([]float32, len(heights))
	colH = make([]float32, cols)
	for i, h := range heights {
		k := -1
		if pin != nil {
			if p := pin(i); p >= 0 && p < cols {
				k = p
			}
		}
		if k < 0 {
			k = 0
			for j := 1; j < cols; j++ {
				if colH[j] < colH[k] {
					k = j
				}
			}
		}
		col[i], top[i] = k, colH[k]
		colH[k] += h + gap
	}
	return col, top, colH
}

// refreshHeights calls ItemHeight in item order, including the suffix after
// the first change. The unchanged loop need not carry a dirty flag.
func (w *MasonryW) refreshHeights(hs []float32) bool {
	for i := range hs {
		h := w.height(i)
		if h != hs[i] {
			hs[i] = h
			for j := i + 1; j < len(hs); j++ {
				if h := w.height(j); h != hs[j] {
					hs[j] = h
				}
			}
			return true
		}
	}
	return false
}

// Show builds the layout.
func (w *MasonryW) Show() *MasonryW {
	w.c.didShow(w)
	c, st := w.c, w.st
	cols := w.columns()
	if w.rows != nil {
		w.syncViewPlacement(cols)
	} else {
		w.syncIndexedPlacement(cols)
	}
	hs, top := st.hs, st.top
	extent := fillMaxF(st.colH) - w.gv
	w.assign = st.col
	var lo, hi float64 = -1, -1 // visible content range (virtual)
	wake := c.wakeScope()
	content := func() {
		Row(c, func() {
			for k := 0; k < cols; k++ {
				items := st.perCol[k]
				Column(c, func() {
					from := 0
					if lo >= 0 {
						from = sort.Search(len(items), func(j int) bool {
							i := items[j]
							return float64(top[i]+hs[i]) >= lo
						})
					}
					for j := from; j < len(items); j++ {
						i := int(items[j])
						if lo >= 0 && float64(top[i]) > hi {
							break
						}
						if j == from && lo >= 0 && top[i] > 0 {
							pad := c.add("fill-masonry-pad", "")
							pad.ln.Height = top[i] - w.gv
						}
						key := w.keyOf(i)
						Key(c, key, func() {
							b := Column(c, func() {
								if w.rows != nil {
									w.rows.buildKey(c, key)
								} else {
									w.render(i)
								}
							}, layout.MinW(0))
							b.Semantics(a11y.RoleListItem, "")
							if w.height != nil {
								b.n.ln.Height = hs[i]
							} else {
								b.PaintOver(func(_ *paint.List, r geom.Rect) {
									if last, ok := c.RectOf(b.n.id); !ok || last.H != r.H {
										wake()
										c.transitioning = true
									}
								})
							}
							st.ids[key] = b.ID()
						})
						w.built++
					}
				}, layout.Grow(1), layout.MinW(0), layout.Gap(w.gv), layout.Self(layout.AlignStart))
			}
		}, layout.Gap(w.gh), layout.MinH(extent))
	}
	if !w.virtual {
		content()
		return w
	}
	w.sb = fillViewport(c, "fill-masonry", []layout.Option{layout.H(w.viewH)})
	total := float64(max(0, extent))
	view := fillViewH(w.sb, w.viewH)
	w.sb.s.extent.Y = total
	fillClampOff(w.sb, total, view)
	lo = max(0, w.sb.s.off.Y-float64(w.overscan))
	hi = w.sb.s.off.Y + view + float64(w.overscan)
	w.sb.Body(content)
	return w
}

func (w *MasonryW) syncIndexedPlacement(cols int) {
	c, st := w.c, w.st
	if w.height == nil {
		for k, id := range st.ids {
			if r, ok := c.RectOf(id); ok && r.H > 0 && st.heights[k] != r.H {
				st.heights[k] = r.H
				st.ver++
			}
		}
	}
	clear(st.ids)
	hs := st.hs[:0]
	key := fillMasonryKey{n: w.count, cols: cols, gv: w.gv, est: w.est, ver: st.ver, fixed: w.height != nil, pinned: w.pin != nil}
	rebuild := key != st.key || st.perCol == nil || w.pin != nil || st.changes.input != nil
	if w.height != nil {
		hs = slices.Grow(hs, w.count)[:w.count]
		rebuild = w.refreshHeights(hs) || rebuild
	}
	if rebuild {
		if w.height == nil {
			for i := range w.count {
				height, ok := st.heights[w.scanKey(i)]
				if !ok {
					height = w.est
				}
				hs = append(hs, height)
			}
		}
		st.hs = hs
		st.col, st.top, st.colH = fillMasonryPlace(hs, cols, w.gv, w.pin)
		st.perCol = make([][]int32, cols)
		for i, k := range st.col {
			st.perCol[k] = append(st.perCol[k], int32(i))
		}
		st.key = key
		st.exposed = false
	}
	if (rebuild || st.exposed) && !slices.Equal(st.shown, st.col) {
		w.changed = st.shown != nil || len(st.col) > 0
		st.shown = append(st.shown[:0], st.col...)
	}
}

func (w *MasonryW) syncViewPlacement(cols int) {
	c, st := w.c, w.st
	oldCount := len(st.col)
	start := min(w.count, oldCount)
	key := fillMasonryKey{n: w.count, cols: cols, gv: w.gv, est: w.est, fixed: w.height != nil, pinned: w.pin != nil}
	previous := st.key
	previous.n = key.n
	callbackChanged := false
	for _, input := range st.callbackReads {
		callbackChanged = input.read(c) != input.version || callbackChanged
	}
	reset := st.changes.update(c, w.stateID, w.rows, false, func(edit Change[any]) {
		switch edit.Kind {
		case Inserted:
			start = min(start, edit.To)
		case Updated:
			if i := w.rows.indexOf(c, edit.Key); i >= 0 && (w.height != nil || w.pin != nil) {
				start = min(start, i)
			}
		case Removed:
			start = min(start, edit.From)
			delete(st.heights, edit.Key)
		case Moved:
			start = min(start, edit.From, edit.To)
		}
	})
	if w.height == nil {
		for key, id := range st.ids {
			if r, ok := c.RectOf(id); ok && r.H > 0 && st.heights[key] != r.H {
				if i := w.rows.indexOf(c, key); i >= 0 {
					st.heights[key] = r.H
					start = min(start, i)
				}
			}
		}
	}
	clear(st.ids)
	if reset || callbackChanged || previous != key || st.perCol == nil {
		start = 0
		st.perCol = make([][]int32, cols)
		st.colH = make([]float32, cols)
	}
	if st.exposed {
		// Assignment may have been edited. Placement owns a separate copy.
		w.changed = !slices.Equal(st.shown, st.col)
		copy(st.col, st.shown)
	}
	st.key = key
	if start == oldCount && start == w.count {
		return
	}
	for col, entries := range st.perCol {
		keep := len(entries)
		if keep > 0 && int(entries[keep-1]) >= start {
			keep = sort.Search(keep, func(j int) bool { return int(entries[j]) >= start })
		}
		st.perCol[col] = entries[:keep]
		st.colH[col] = 0
		if keep != 0 {
			last := entries[keep-1]
			st.colH[col] = st.top[last] + st.hs[last] + w.gv
		}
	}
	st.col, st.top, st.hs = st.col[:start], st.top[:start], st.hs[:start]
	w.changed = w.changed || oldCount != w.count
	if start == 0 {
		clear(st.callbackReads)
	}
	if w.height != nil || w.pin != nil {
		outer := c.signalCapture
		c.signalCapture = &st.callbackReads
		defer func() { c.signalCapture = outer }()
	}
	for i := start; i < w.count; i++ {
		height := w.est
		if w.height != nil {
			height = w.height(i)
		} else if measured, ok := st.heights[w.scanKey(i)]; ok {
			height = measured
		}
		column := 0
		for col := 1; col < cols; col++ {
			if st.colH[col] < st.colH[column] {
				column = col
			}
		}
		if w.pin != nil {
			if pin := w.pin(i); pin >= 0 && pin < cols {
				column = pin
			}
		}
		w.changed = w.changed || i >= len(st.shown) || st.shown[i] != column
		st.hs = append(st.hs, max(0, height))
		st.col = append(st.col, column)
		st.top = append(st.top, st.colH[column])
		st.perCol[column] = append(st.perCol[column], int32(i))
		st.colH[column] += max(0, height) + w.gv
	}
	st.shown = append(st.shown[:min(start, len(st.shown))], st.col[start:]...)
	st.exposed = false
}

func fillMaxF(v []float32) float32 {
	m := float32(0)
	for _, x := range v {
		m = max(m, x)
	}
	return m
}
