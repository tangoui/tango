package terminal

import (
	"container/list"
	"math"
	"strings"
	"time"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/terminal/vt"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

// Drawing.
//
// Each viewport row is drawn in three passes: the backgrounds that differ
// from the default (runs of equal color), the selection, then the text.
// Consecutive cells of one width with the same style and selection state
// form a segment, shaped as one string (blanks at either end trimmed)
// and cached by text and font style (segCache); its glyphs are then
// snapped to the cell grid, so a font whose advance is not a whole number
// of device pixels cannot drift from the cells. Wide characters and
// characters with combining marks are shaped on their own and centered in
// their cells. Inverse swaps the colors, Faint halves the foreground's
// alpha, Invisible draws no text, Underline and Strike are 1px lines at
// the bottom and the middle of the cells; Blink draws as normal text (M1).
// The focused cursor uses the requested shape and blink interval. An
// unfocused block is hollow. The program can hide the caret.
//
// Redraw hints (declareDamage): the view damages the rows TakeDirty
// reports, shifts its pixels with Box.ScrollShift by the rows TakeScroll
// reports, and damages the old and new cursor rows and the scrollbar
// strip when they change; anything else that changes (size, colors,
// selection, the exit message, a full redraw from the emulator) damages
// the whole view. A row's damage reaches rowPad past its line box, where
// glyphs such as "|", "_" and descenders overhang it; a scroll also
// damages the grid's top edge, where the copy leaves the overhang of the
// rows it moved out of the grid.

// segKey identifies a shaped segment.
type segKey struct {
	s            string
	bold, italic bool
	single       bool // a wide or combining character, centered
}

// segShape is a shaped segment: glyphs relative to the segment's first
// cell (snapped to the grid unless single) and the shaped width.
type segShape struct {
	glyphs []paint.Glyph
	width  float32
}

type segEntry struct {
	k segKey
	v *segShape
}

// segCache is an LRU cache of shaped segments. Every frame paints the
// rows top to bottom, so a cache smaller than the segments on screen
// would evict each one just before the next frame asks for it and miss
// on every lookup; the view sizes it to the grid with fit.
type segCache struct {
	cap    int
	ll     *list.List
	m      map[segKey]*list.Element
	misses int // segments shaped, for tests
}

func newSegCache(n int) *segCache {
	return &segCache{cap: n, ll: list.New(), m: make(map[segKey]*list.Element, n)}
}

func (c *segCache) reset() { c.ll.Init(); clear(c.m) }

// fit sets the capacity to n (at least segCacheMin), dropping the least
// recently used entries over it. A row holds at most one segment per
// cell, so twice the grid's cells keep the screen and what has just
// scrolled off it.
func (c *segCache) fit(n int) {
	c.cap = max(n, segCacheMin)
	for c.ll.Len() > c.cap {
		old := c.ll.Back()
		c.ll.Remove(old)
		delete(c.m, old.Value.(*segEntry).k)
	}
}

// get returns the shape of k, shaping it with make on a miss.
func (c *segCache) get(k segKey, make func() *segShape) *segShape {
	if e, ok := c.m[k]; ok {
		c.ll.MoveToFront(e)
		return e.Value.(*segEntry).v
	}
	v := make()
	c.misses++
	c.m[k] = c.ll.PushFront(&segEntry{k, v})
	if c.ll.Len() > c.cap {
		old := c.ll.Back()
		c.ll.Remove(old)
		delete(c.m, old.Value.(*segEntry).k)
	}
	return v
}

// frame is the per-paint drawing context.
type frame struct {
	overrides *vt.Colors
	l         *paint.List
	r         geom.Rect
	m         metrics
	sch       *Scheme
	styles    *vt.StyleTable
	// selFg is the text color of selected cells when the selection color
	// is opaque (zero alpha: keep the cells' colors).
	selFg theme.Color
	runes []rune
	one   []rune // a wide or combining character
	grid  viewportGrid
}

// cursorKey is what the cursor drawing depends on.
type cursorKey struct {
	vy, x, n       int
	shown, focused bool
	comp           string
	compCur        int
	shape          CursorShape
	blinkHidden    bool
}

// damageRec is what the last paint drew, for the redraw hints.
type damageRec struct {
	ok       bool
	r        geom.Rect
	m        metrics
	sch      Scheme
	cur      cursorKey
	selA     selPos
	selB     selPos
	selOK    bool
	bar      geom.Rect
	exited   bool
	viewRows int
	echo     echoPreview
	link     LinkHit
	firstRow int
}

// schemeFrom returns the scheme this frame: ViewW.Scheme or the token's.
func (w *ViewW) schemeFrom(tok *theme.TerminalToken) Scheme {
	if w.scheme != nil {
		return *w.scheme
	}
	return Scheme{Background: tok.Background, Foreground: tok.Foreground, Cursor: tok.Cursor,
		CursorText: tok.CursorText, Selection: tok.Selection, Palette: tok.Palette}
}

func (w *ViewW) paint(l *paint.List, r geom.Rect) {
	c, vs := w.c, w.vs
	tok := &c.ThemeFor(theme.CompTerminal).Components.Terminal
	sch := w.schemeFrom(tok)
	if !vs.baseSchemeSet || vs.baseScheme != sch {
		vs.baseScheme, vs.baseSchemeSet = sch, true
		v := w.t.Lock()
		colors := sch.vtColors()
		v.SetBaseColors(colors)
		if remote := w.t.remote; remote != nil {
			remote.baseColors = &colors
		}
		w.t.Unlock()
	}
	px := w.fontSize
	if px <= 0 {
		px = tok.ContentFontSize
	}
	if px <= 0 {
		px = defaultFontSize
	}
	m := vs.metricsFor(px, c.PixelScale(), w.fontFamily)
	cols, rows := max(int(r.W/m.cellW), 2), max(int(r.H/m.lineH), 1)
	w.sizeTo(cols, rows, m)
	vs.cache.fit(2 * cols * rows)
	exited, _ := w.t.Exited()
	focused := w.ia.Focused() && c.WindowFocused()

	var links []effect
	if !w.done {
		w.readPaste() // the clipboard is read outside the emulator lock
		links = w.linkInput(vs.pend, r)
	}
	v := w.t.Lock()
	s := v.Screen()
	w.syncLayout(v)
	n := v.TakeScroll()
	dirty, all := v.TakeDirty()
	dirty = append(vs.dirty[:0], dirty...) // TakeDirty reuses its slice
	vs.trackEviction(s)
	out := append(links, w.applyInput(v, r)...)
	vs.trackEviction(s)
	// Input may have scrolled the viewport or written to the screen
	// (Cmd+K): take those changes too.
	if n2 := v.TakeScroll(); n2 > 0 {
		all = true
	}
	d2, all2 := v.TakeDirty()
	dirty = append(dirty, d2...)
	all = all || all2
	vs.dirty = dirty
	var echo echoPreview
	if w.t.echoEnabled {
		w.t.dropStaleEcho()
		if !focused || exited || vs.comp != "" {
			w.t.echo = echoState{}
		} else {
			var remaining time.Duration
			echo, remaining = w.t.echo.preview(v, time.Now())
			if remaining > 0 {
				c.WakeAt(c.Now().Add(remaining))
			}
		}
	}
	snap := v.Snapshot()
	clipboard := w.t.clipboard.queue
	w.t.clipboard.queue, w.t.clipboard.bytes = nil, 0
	w.t.Unlock()
	w.t.perf.snapshotBytes.Store(uint64(snapshotBytes(snap)))

	if colors := snap.Colors; colors != nil {
		if colors.Foreground != vt.ColorDefault {
			sch.Foreground = ResolveColor(colors.Foreground, &sch, true)
		}
		if colors.Background != vt.ColorDefault {
			sch.Background = ResolveColor(colors.Background, &sch, false)
		}
		if colors.Cursor != vt.ColorDefault {
			sch.Cursor = ResolveColor(colors.Cursor, &sch, true)
		}
	}
	if snap.Modes.ReverseVideo {
		sch.Foreground, sch.Background = sch.Background, sch.Foreground
	}
	f := &frame{l: l, r: r, m: m, sch: &sch, styles: snap.Styles(), overrides: snap.Colors}
	if sch.SelectionForeground.A != 0 {
		f.selFg = sch.SelectionForeground
	} else if sch.Selection.A == 255 {
		f.selFg = sch.Foreground
	}
	l.Fill(r, geom.Radii{}, sch.Background)
	vcols, vrows := snap.Size()
	topRow := 0
	if w.t.remote != nil {
		f.grid = w.remoteGrid(r, vcols, vrows, snap.ViewOffset())
		topRow, vrows, vcols = f.grid.top, f.grid.rows, f.grid.cols
		l.Clip(f.grid.rect, geom.Radii{})
	}
	selA, selB, selOK := vs.sel.bounds()
	for y := range vrows {
		line := snap.ViewLine(topRow + y)
		top := r.Y + float32(y)*m.lineH
		lo, hi := 0, 0
		if selOK {
			lo, hi, _ = rowRange(line, vs.evicted+snap.ScrollbackLen()-snap.ViewOffset()+topRow+y, selA, selB)
		}
		row := snap.Rows[topRow+y]
		key := rowCacheKey{id: row.ID, version: row.Version, cols: snap.Cols, metrics: m, scheme: sch, selLo: lo, selHi: hi}
		if line.Size == vt.RowSingle {
			w.paintRow(f, line, top, lo, hi, key)
		} else {
			l.Clip(geom.Rect{X: r.X, Y: top, W: r.W, H: m.lineH}, geom.Radii{})
			origin := geom.Pt(r.X, top)
			scaleY := float32(1)
			if line.Size != vt.RowDoubleWidth {
				scaleY = 2
			}
			transform := geom.ScaleAround(2, scaleY, origin)
			if line.Size == vt.RowDoubleHeightBottom {
				transform.F -= m.lineH
			}
			l.Transform(transform)
			w.paintRow(f, line, top, lo, hi, key)
			l.Pop()
			l.Pop()
		}
	}
	first := int(snap.Evicted()) + snap.ScrollbackLen() - snap.ViewOffset() + topRow
	link := w.hoverLink(f, first, vrows, vcols)
	cur := w.paintCursor(f, &snap, focused, echo)
	if exited {
		w.paintExited(f, &snap)
	}
	if w.t.remote != nil {
		l.Pop()
	}
	bar := geom.Rect{}
	var thumb geom.Rect
	var hasThumb bool
	if w.t.remote == nil {
		thumb, hasThumb = thumbRectSnapshot(&snap, r)
	} else {
		extra := snap.Height - vrows
		offset := extra - topRow + snap.ViewOffset()
		thumb, hasThumb = remoteThumb(r, offset, extra+snap.ScrollbackLen(), vrows)
	}
	if hasThumb && (vs.bar.drag || w.ia.Hovered() || w.c.Dragging(w.box.ID())) {
		bar = thumb
		l.Fill(geom.Rect{X: thumb.X + 1, Y: thumb.Y, W: thumb.W - 2, H: thumb.H}, geom.Rad(3), tok.ScrollbarThumb)
	}
	if c.A11yEnabled() {
		w.updateAccessibility(&snap, topRow, vrows, vcols)
	}
	w.t.perf.cacheHits.Store(vs.rowCache.hits)
	w.t.perf.cacheMisses.Store(vs.rowCache.misses)

	snap.Release()

	rec := damageRec{ok: true, r: r, m: m, sch: sch, cur: cur, selA: selA, selB: selB, selOK: selOK,
		bar: bar, exited: exited, viewRows: vrows, echo: echo, link: link, firstRow: first}
	if w.t.remote != nil {
		all = all || n != 0 || vs.dmg.firstRow != first
		// Row indices reported by the VT are relative to its full grid.
		for i := range dirty {
			dirty[i] -= topRow
		}
	}
	w.declareDamage(rec, n, dirty, all)
	vs.dmg = rec
	vs.needFull = false

	w.runEffects(out)
	if len(clipboard) > 0 || len(vs.clipboardApprovals) > 0 {
		w.runClipboard(clipboard)
	}
}

// colors returns the foreground and background of style st.
func (f *frame) colors(st vt.Style) (fg, bg theme.Color) {
	if st.Attr&vt.AttrInverse != 0 {
		fg, bg = f.resolve(st.Bg, false), f.resolve(st.Fg, true)
	} else {
		fg, bg = f.resolve(st.Fg, true), f.resolve(st.Bg, false)
	}
	if st.Attr&vt.AttrFaint != 0 {
		fg.A /= 2
	}
	return fg, bg
}

func (f *frame) resolve(c vt.Color, fg bool) theme.Color {
	if f.overrides != nil && c.Kind() == vt.ColorIndexed {
		if override := f.overrides.Palette[c.Index()]; override != vt.ColorDefault {
			c = override
		}
	}
	return ResolveColor(c, f.sch, fg)
}

// cellRect returns the rect of cells [x0, x1) of the row at top.
func (f *frame) cellRect(x0, x1 int, top float32) geom.Rect {
	cw := f.m.cellW
	return geom.Rect{X: f.r.X + float32(x0)*cw, Y: top, W: float32(x1-x0) * cw, H: f.m.lineH}
}

// paintRow draws one row; cells [selLo, selHi) are selected.
func (w *ViewW) paintRow(f *frame, line *vt.Line, top float32, selLo, selHi int, key rowCacheKey) {
	w.t.perf.paintRows.Add(1)
	l, cells := f.l, line.Cells
	// Backgrounds.
	start, col := -1, theme.Color{}
	flush := func(end int) {
		if start >= 0 {
			l.Fill(f.cellRect(start, end, top), geom.Radii{}, col)
			start = -1
		}
	}
	lastIdx, lastBg := -1, theme.Color{}
	for x, c := range cells {
		if int(c.Style) != lastIdx {
			lastIdx = int(c.Style)
			_, lastBg = f.colors(f.styles.Get(c.Style))
		}
		if lastBg == f.sch.Background || start >= 0 && lastBg != col {
			flush(x)
		}
		if lastBg != f.sch.Background && start < 0 {
			start, col = x, lastBg
		}
	}
	flush(len(cells))
	if selLo < selHi {
		l.Fill(f.cellRect(selLo, selHi, top), geom.Radii{}, f.sch.Selection)
	}

	// Text: the row plan avoids scanning and splitting unchanged cells every
	// frame; absolute y/top coordinates stay outside the cache.
	plan, ok := w.vs.rowCache.get(key)
	if !ok {
		plan = buildRowPlan(line, selLo, selHi, f.selFg.A != 0)
		bytes := 0
		for _, seg := range plan.segments {
			bytes += 32 + 4*len(seg.runes)
		}
		w.vs.rowCache.put(key, plan, bytes)
	}
	for _, seg := range plan.segments {
		w.drawText(f, seg.runes, seg.x, seg.n, top, seg.idx, seg.selected, seg.single)
	}
}

func buildRowPlan(line *vt.Line, selLo, selHi int, selectionColor bool) *rowPlan {
	cells := line.Cells
	plan := &rowPlan{}
	seg := make([]rune, 0, len(cells))
	segStart, segStyle := 0, -1
	segSel := false
	flush := func() {
		if len(seg) > 0 {
			plan.segments = append(plan.segments, rowSegment{x: segStart, n: len(seg), idx: uint16(segStyle), runes: append([]rune(nil), seg...), selected: segSel})
		}
		seg = seg[:0]
		segStyle = -1
	}
	for x := 0; x < len(cells); {
		c := cells[x]
		if c.Width == 0 {
			x++
			continue
		}
		sel := selectionColor && x >= selLo && x < selHi
		marks := line.Combining(x)
		if len(marks) == 0 && isGridGlyph(c.Rune) {
			flush()
			plan.segments = append(plan.segments, rowSegment{x: x, n: int(c.Width), idx: c.Style, runes: []rune{c.Rune}, selected: sel, single: true})
			x += int(c.Width)
			continue
		}
		if c.Width > 1 || len(marks) > 0 {
			flush()
			if c.Rune != 0 {
				runes := append([]rune{c.Rune}, marks...)
				plan.segments = append(plan.segments, rowSegment{x: x, n: max(int(c.Width), 1), idx: c.Style, attr: 0, runes: runes, selected: sel, single: true})
			}
			x += max(int(c.Width), 1)
			continue
		}
		if int(c.Style) != segStyle || sel != segSel {
			flush()
			segStart, segStyle, segSel = x, int(c.Style), sel
		}
		r := c.Rune
		if r == 0 {
			r = ' '
		}
		seg = append(seg, r)
		x++
	}
	flush()
	return plan
}

// drawText draws runes rs over cells [x, x+n) of the row at top in style
// idx: a segment of one-cell characters, or one wide or combining
// character (single), centered in its cells.
func (w *ViewW) drawText(f *frame, rs []rune, x, n int, top float32, idx uint16, sel, single bool) {
	st := f.styles.Get(idx)
	fg, _ := f.colors(st)
	if sel {
		fg = f.selFg
	}
	if st.Attr&vt.AttrUnderline != 0 && st.Attr&vt.AttrInvisible == 0 {
		color := fg
		if st.UnderlineColor != vt.ColorDefault {
			color = f.resolve(st.UnderlineColor, true)
		}
		style := st.Underline
		if style == vt.UnderlineNone {
			style = vt.UnderlineSingle
		}
		drawUnderline(f.l, f.cellRect(x, x+n, top), style, color, f.m.scale)
	}
	w.drawRunes(f, rs, x, n, top, st.Attr, fg, single)
}

func drawUnderline(l *paint.List, cell geom.Rect, style vt.UnderlineStyle, color theme.Color, scale float32) {
	pixel := 1 / scale
	y := cell.Bottom() - pixel
	fill := func(x, y, w float32) {
		l.Fill(geom.Rect{X: x, Y: y, W: w, H: pixel}, geom.Radii{}, color)
	}
	switch style {
	case vt.UnderlineSingle:
		fill(cell.X, y, cell.W)
	case vt.UnderlineDouble:
		fill(cell.X, y-2*pixel, cell.W)
		fill(cell.X, y, cell.W)
	case vt.UnderlineCurly:
		top, bottom := y-2*pixel, y-pixel/2
		for x := cell.X; x < cell.Right(); x += 4 * pixel {
			mid := min(x+2*pixel, cell.Right())
			l.Line(geom.Pt(x, bottom), geom.Pt(mid, top), pixel, color)
			if mid < cell.Right() {
				l.Line(geom.Pt(mid, top), geom.Pt(min(x+4*pixel, cell.Right()), bottom), pixel, color)
			}
		}
	case vt.UnderlineDotted, vt.UnderlineDashed:
		width := pixel
		if style == vt.UnderlineDashed {
			width = 3 * pixel
		}
		for x := cell.X; x < cell.Right(); x += width + pixel {
			fill(x, y, min(width, cell.Right()-x))
		}
	}
}

// drawRunes draws rs with attributes attr in color fg (see drawText).
func (w *ViewW) drawRunes(f *frame, rs []rune, x, n int, top float32, attr vt.Attr, fg theme.Color, single bool) {
	if attr&vt.AttrInvisible != 0 {
		return
	}
	l := f.l
	cell := f.cellRect(x, x+n, top)
	if attr&vt.AttrStrike != 0 {
		l.Fill(geom.Rect{X: cell.X, Y: top + float32(int(f.m.lineH/2)), W: cell.W, H: 1}, geom.Radii{}, fg)
	}
	if len(rs) == 1 && isGridGlyph(rs[0]) {
		drawGridGlyph(l, cell, rs[0], fg)
		return
	}
	lead, trail := 0, len(rs)
	if !single {
		for lead < trail && rs[lead] == ' ' {
			lead++
		}
		for trail > lead && rs[trail-1] == ' ' {
			trail--
		}
		if lead == trail {
			return
		}
	}
	k := segKey{s: string(rs[lead:trail]), bold: attr&vt.AttrBold != 0, italic: attr&vt.AttrItalic != 0, single: single}
	sh := w.vs.cache.get(k, func() *segShape { return shapeSeg(k, f.m) })
	if len(sh.glyphs) == 0 {
		return
	}
	org := geom.Pt(f.r.X+float32(x+lead)*f.m.cellW, top)
	if single {
		org.X += (cell.W - sh.width) / 2
	}
	l.Glyphs(org, sh.glyphs, fg)
}

// shapeSeg shapes k in the cell font of m.
func shapeSeg(k segKey, m metrics) *segShape {
	st := m.st
	if k.bold {
		st.Weight = text.Bold
	}
	st.Italic = k.italic
	lay := text.Shape(k.s, st, text.Options{NoWrap: true, Direction: text.DirLTR})
	g := append([]paint.Glyph(nil), lay.Glyphs...)
	if !k.single {
		// Snap each cluster to its cell: segments hold one-cell
		// characters only, so the rune index is the cell offset.
		cl, base := int32(-1), float32(0)
		for i := range g {
			c := int32(i)
			if i < len(lay.GlyphCluster) {
				c = lay.GlyphCluster[i]
			}
			if c != cl {
				cl, base = c, g[i].X
			}
			g[i].X = float32(c)*m.cellW + (g[i].X - base)
		}
	}
	return &segShape{glyphs: g, width: lay.Width}
}

// paintCursor draws the cursor or the IME composition and reports the
// caret rect to the host. snap is an immutable frame snapshot.
func (w *ViewW) paintCursor(f *frame, snap *vt.Snapshot, focused bool, echo echoPreview) cursorKey {
	vs := w.vs
	cols, rows := snap.Size()
	cx, cy, shown := snap.CursorX, snap.CursorY, snap.CursorVisible
	if echo.text != "" {
		top := f.r.Y + float32(echo.y-f.grid.top)*f.m.lineH
		w.drawRunes(f, []rune(echo.text), echo.x, len(echo.text), top, 0, f.sch.Foreground, false)
		cx = echo.x + len(echo.text)
	}
	snapRow := cy + snap.ViewOffset()
	vy := snapRow - f.grid.top
	key := cursorKey{vy: vy, x: cx, n: 1, shown: shown, focused: focused, comp: vs.comp, compCur: vs.compCur}
	if vy < 0 || snapRow >= rows || f.grid.rows > 0 && (vy >= f.grid.rows || cx >= f.grid.cols) {
		key.vy, key.shown = -1, false
	}
	top := f.r.Y + float32(vy)*f.m.lineH
	var cell vt.Cell
	if key.vy >= 0 {
		line := snap.ViewLine(snapRow)
		cx = min(cx, cols-1)
		if cx > 0 && line.Cells[cx].Width == 0 {
			cx-- // on the right half: the cursor covers the wide character
		}
		cell = line.Cells[cx]
		key.x, key.n = cx, max(int(cell.Width), 1)
	}
	rect := f.cellRect(key.x, key.x+key.n, top)
	if w.ia.Focused() && (w.t.remote == nil || key.vy >= 0) {
		w.c.WantTextInput(rect)
	}
	if key.vy < 0 {
		vs.blinkStart = time.Time{}
		return key
	}
	l := f.l
	if vs.comp != "" && focused {
		vs.blinkStart = time.Time{}
		sh := shapeSeg(segKey{s: vs.comp, single: true}, f.m)
		bg := geom.Rect{X: rect.X, Y: top, W: max(sh.width, f.m.cellW), H: f.m.lineH}
		l.Fill(bg, geom.Radii{}, f.sch.Background)
		l.Glyphs(geom.Pt(rect.X, top), sh.glyphs, f.sch.Foreground)
		l.Fill(geom.Rect{X: bg.X, Y: bg.Bottom() - 1, W: bg.W, H: 1}, geom.Radii{}, f.sch.Foreground)
		return key
	}
	shape, blink := w.cursorAppearance(snap.CursorStyle)
	key.shape = shape
	key.blinkHidden = w.blinkHidden(key, blink)
	if !shown || key.blinkHidden {
		return key
	}
	switch key.shape {
	case CursorBar:
		rect.W = 1 / f.m.scale
		l.Fill(rect, geom.Radii{}, f.sch.Cursor)
		return key
	case CursorUnderline:
		h := 1 / f.m.scale
		rect.Y, rect.H = rect.Bottom()-h, h
		l.Fill(rect, geom.Radii{}, f.sch.Cursor)
		return key
	}
	if !focused {
		l.Stroke(geom.Rect{X: rect.X + 0.5, Y: rect.Y + 0.5, W: rect.W - 1, H: rect.H - 1}, geom.Radii{}, 1, f.sch.Cursor)
		return key
	}
	l.Fill(rect, geom.Radii{}, f.sch.Cursor)
	if cell.Rune != 0 {
		st := f.styles.Get(cell.Style)
		rs := append([]rune{cell.Rune}, snap.ViewLine(snapRow).Combining(cx)...)
		w.drawRunes(f, rs, cx, key.n, top, st.Attr&^(vt.AttrUnderline|vt.AttrStrike|vt.AttrInvisible), f.sch.CursorText, true)
	}
	return key
}

// paintExited draws exitedText on the row below the output (the last
// non-blank row or the cursor's, whichever is lower), or over the last
// row when the output fills the view. v is locked.
func (w *ViewW) paintExited(f *frame, snap *vt.Snapshot) {
	if snap.ViewOffset() > 0 {
		return
	}
	_, rows := snap.Size()
	last := snap.CursorY
	for y := rows - 1; y > last; y-- {
		if !blankLine(snap.ViewLine(y)) {
			last = y
			break
		}
	}
	vy := last + 1 + snap.ViewOffset()
	if vy >= rows {
		if snap.ViewOffset() > 0 {
			return // below the viewport
		}
		vy = rows - 1
	}
	if f.grid.rows > 0 {
		vy -= f.grid.top
		if vy < 0 || vy >= f.grid.rows {
			return
		}
	}
	top := f.r.Y + float32(vy)*f.m.lineH
	f.l.Fill(geom.Rect{X: f.r.X, Y: top, W: f.r.W, H: f.m.lineH}, geom.Radii{}, f.sch.Background)
	sh := w.vs.cache.get(segKey{s: exitedText}, func() *segShape { return shapeSeg(segKey{s: exitedText}, f.m) })
	f.l.Glyphs(geom.Pt(f.r.X, top), sh.glyphs, f.sch.Foreground)
}

func blankLine(l *vt.Line) bool {
	for _, c := range l.Cells {
		if c.Rune != 0 && c.Rune != ' ' {
			return false
		}
	}
	return true
}

// screenText returns the viewport's text for the semantics tree, one line
// per row, trailing blanks dropped. s is locked.
func thumbRectSnapshot(s *vt.Snapshot, r geom.Rect) (geom.Rect, bool) {
	sb := s.ScrollbackLen()
	if sb == 0 {
		return geom.Rect{}, false
	}
	_, rows := s.Size()
	total := float32(sb + rows)
	h := max(r.H*float32(rows)/total, 20)
	top := r.Y + (r.H-h)*float32(sb-s.ViewOffset())/float32(sb)
	return geom.Rect{X: r.Right() - scrollbarWidth, Y: top, W: scrollbarWidth, H: h}, true
}

func snapshotText(s *vt.Snapshot) string {
	cols, rows := s.Size()
	return snapshotTextGrid(s, 0, rows, cols)
}

func snapshotTextGrid(s *vt.Snapshot, top, rows, cols int) string {
	var sb strings.Builder
	for y := range rows {
		var line strings.Builder
		appendLineText(&line, s.ViewLine(top+y), cols)
		if y > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(strings.TrimRight(line.String(), " "))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// rowPad is how far, in logical pixels, a row's damage reaches past its
// line box: some glyphs ("|", "_", descenders of tall fonts) overhang it.
// The editor pads its rows the same way (ui/editor/damage.go).
func rowPad(lh float32) float32 { return max(2, float32(math.Ceil(float64(lh)/4))) }

// declareDamage declares what changed since the last paint: n rows
// scrolled, the dirty rows, or all.
func (w *ViewW) declareDamage(cur damageRec, n int, dirty []int, all bool) {
	c, vs := w.c, w.vs
	prev := vs.dmg
	r, lh := cur.r, cur.m.lineH
	if all || vs.needFull || !prev.ok || prev.r != cur.r || prev.m != cur.m || prev.sch != cur.sch ||
		prev.exited != cur.exited || prev.viewRows != cur.viewRows ||
		prev.selOK != cur.selOK || cur.selOK && (prev.selA != cur.selA || prev.selB != cur.selB) {
		c.Damage(r)
		return
	}
	pad := rowPad(lh)
	// band damages the view between y0 and y1, padded by pad.
	band := func(y0, y1 float32) {
		if d := (geom.Rect{X: r.X, Y: y0 - pad, W: r.W, H: y1 - y0 + 2*pad}).Intersect(r); !d.Empty() {
			c.Damage(d)
		}
	}
	row := func(y int) {
		if y >= 0 && y < cur.viewRows {
			top := r.Y + float32(y)*lh
			band(top, top+lh)
		}
	}
	if n > 0 {
		grid := geom.Rect{X: r.X, Y: r.Y, W: r.W, H: float32(cur.viewRows) * lh}
		w.box.ScrollShift(grid, geom.Pt(0, -float32(n)*lh))
		// The copy moves a row's overhang with it, also the overhang of
		// the rows it moves out of the top, which ends up on row 0. (Below
		// the grid the rows scrolled in are dirty: vt marks them.)
		band(grid.Y, grid.Y)
	}
	for _, y := range dirty {
		row(y)
	}
	if n > 0 || prev.echo != cur.echo {
		if prev.echo.text != "" {
			row(prev.echo.y - n)
		}
		if cur.echo.text != "" {
			row(cur.echo.y)
		}
	}
	if n > 0 || prev.link != cur.link {
		damageLink := func(hit LinkHit, first int) {
			if hit.Target == "" {
				return
			}
			for y := max(0, hit.Range.Start.Row-first); y <= min(cur.viewRows-1, hit.Range.End.Row-first); y++ {
				row(y)
			}
		}
		damageLink(prev.link, prev.firstRow+n)
		damageLink(cur.link, cur.firstRow)
	}
	if n > 0 || prev.cur != cur.cur {
		if prev.cur.vy >= 0 {
			row(prev.cur.vy - n) // where the scroll carried the old cursor
		}
		row(cur.cur.vy)
	}
	if prev.bar != cur.bar || n > 0 && !cur.bar.Empty() {
		c.Damage(geom.Rect{X: r.Right() - scrollbarWidth, Y: r.Y, W: scrollbarWidth, H: r.H})
	}
}
