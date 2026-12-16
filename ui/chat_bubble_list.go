package ui

import (
	"math"
	"math/bits"
	"slices"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

// ---------------------------------------------------------------------------
// BubbleList (Ant Design X Bubble.List)

// blEstimate is the height assumed for a message never laid out.
const blEstimate = 80

type blBuilt struct {
	key string
	id  ID
	idx int
}

type blState struct {
	h         map[string]float32 // measured heights (gap included) by key
	sum       float64            // of all measured heights
	estimate  float32
	init      bool
	follow    bool // stick to the bottom as content grows
	lastOff   float64
	anchorKey string  // first visible message while not following
	anchorOff float64 // viewport top minus that message's top
	built     []blBuilt
	keys      []string  // scratch, cleared after building the viewport
	tops      []float64 // scratch for the unversioned path
	wasTop    bool
	anchorIdx int // index of anchorKey when it was set

	// DataVersion cache: the keys and measured heights by index of version
	// ver with vn messages, and the position index for those measurements.
	vok   bool
	ver   int
	vn    int
	vkeys []string
	vh    []float32 // measured height of message i, or -1
	vpos  blPositions
}

// BubbleListW is a scrolling message stream that only builds the messages
// near the viewport (heights are measured and cached by key), keeps the
// bottom in view while new content streams in, and stops following when
// the user scrolls up, showing a "back to bottom" button instead.
type BubbleListW struct {
	_ [0]func()

	c          *Context
	outer      *Box
	sb         *ScrollBox
	st         *blState
	z          *lazy
	loc        *Locale
	n          int
	key        func(i int) string
	item       func(i int)
	gap, pad   float32
	overscan   float32
	noFollow   bool
	toBottom   bool
	topReached bool
	first, end int
	version    int
	verSet     bool
	appendFrom struct {
		version, count int
		set            bool
	}
}

// BubbleList adds a message list of n items; key(i) must be a stable,
// unique key of message i (heights and widget state are kept by key) and
// item(i) builds it (usually a Bubble). Give the list a bounded height
// (Grow inside a sized parent, or layout.H).
//
//	ui.BubbleList(c, len(msgs), func(i int) string { return msgs[i].ID }, func(i int) {
//		ui.Bubble(c, msgs[i].Role, msgs[i].Text)
//	}, layout.Grow(1))
func BubbleList(c *Context, n int, key func(i int) string, item func(i int), opts ...layout.Option) *BubbleListW {
	w := &BubbleListW{c: c, n: max(0, n), key: key, item: item, gap: 8, pad: 16, overscan: 600, loc: c.Locale()}
	w.outer = c.box("bubble-list", layout.Column, opts)
	w.outer.n.ln.MinH = 0
	w.st = state[blState](c, w.outer.n.id, nil)
	if !w.st.init {
		w.st.init, w.st.follow = true, true
		w.st.h = map[string]float32{}
	}
	c.inlineBody(w.outer.n, func() {
		b := c.box("bubble-scroll", layout.Column, []layout.Option{layout.Grow(1), layout.Basis(0), layout.MinH(0)})
		b.n.ln.ScrollY = true
		b.n.setRole(a11y.RoleList).setName(w.loc.Chat.Messages).fill(w)
		w.sb = c.finishScroll(b, nil)
	})
	w.z = c.lazy(w.sb.n, w.build)
	return w
}

func (w *BubbleListW) semantics(s *a11y.Node) { s.RowCount = w.n }

// A11yLabel sets the accessible name (default Locale.Chat.Messages).
func (w *BubbleListW) A11yLabel(s string) *BubbleListW { w.sb.n.setName(s); return w }

// Gap sets the space between messages (default 8; the action row under
// a message reserves its own space).
func (w *BubbleListW) Gap(px float32) *BubbleListW { w.gap = max(0, px); return w }

// Padding sets the space around the messages (default 16).
func (w *BubbleListW) Padding(px float32) *BubbleListW { w.pad = max(0, px); return w }

// Overscan sets how far beyond the viewport messages are built, in px
// (default 600).
func (w *BubbleListW) Overscan(px float32) *BubbleListW { w.overscan = max(0, px); return w }

// NoAutoScroll stops following new content at the bottom.
func (w *BubbleListW) NoAutoScroll() *BubbleListW { w.noFollow = true; return w }

// DataVersion caches the message keys and positions between frames, so a
// frame calls key only for a new version instead of once per message.
// Change v whenever the messages change: appended, prepended, removed,
// reordered or replaced, or when key(i) would return a different key.
// A change of n also refreshes the cache. Heights measured for the
// messages on screen still update the positions automatically, and item
// is called live for the messages built. The list keeps the keys of the
// current version until it changes.
func (w *BubbleListW) DataVersion(v int) *BubbleListW { w.version, w.verSet = v, true; return w }

// AppendFrom declares that DataVersion(previousVersion+1) solely appends
// messages to the previousCount messages of previousVersion, with all
// previous keys still at the same indexes. Use it only for a tail append.
// For prepends, removals, replacements or reordering, use DataVersion alone.
// If the cached version or count differs, the version is not consecutive,
// or the list did not grow, the new version reads all keys as usual.
func (w *BubbleListW) AppendFrom(previousVersion, previousCount int) *BubbleListW {
	w.appendFrom.version, w.appendFrom.count, w.appendFrom.set = previousVersion, previousCount, true
	return w
}

// ScrollToBottom jumps to the end and resumes following new content.
func (w *BubbleListW) ScrollToBottom() *BubbleListW { w.toBottom = true; return w }

// Following reports whether the list sticks to the bottom.
func (w *BubbleListW) Following() bool { w.z.run(); return w.st.follow && !w.noFollow }

// TopReached reports the frame the user scrolled to the very top (load
// earlier messages then; the view keeps its place when they are
// prepended).
func (w *BubbleListW) TopReached() bool { w.z.run(); return w.topReached }

// Range returns the half-open range of messages built this frame.
func (w *BubbleListW) Range() (first, end int) { w.z.run(); return w.first, w.end }

// ID returns the scroll container's ID.
func (w *BubbleListW) ID() ID { return w.sb.n.id }

func (w *BubbleListW) viewH() float64 {
	if h := w.sb.s.view.H; h > 0 {
		return float64(h)
	}
	if r, ok := w.c.rects[w.outer.n.id]; ok && r.H > 0 {
		return float64(r.H)
	}
	return float64(w.c.Size().H)
}

func (w *BubbleListW) estimate() float32 {
	if k := len(w.st.h); k > 0 {
		return float32(w.st.sum / float64(k))
	}
	return blEstimate
}

func (w *BubbleListW) build() {
	c, st, s := w.c, w.st, w.sb.s
	// Heights of the messages laid out last frame.
	changed := false
	for _, b := range st.built {
		r, ok := c.rects[b.id]
		if !ok {
			continue
		}
		if old, had := st.h[b.key]; !had || math.Abs(float64(old-r.H)) > 0.5 {
			st.sum += float64(r.H - old)
			st.h[b.key] = r.H
			changed = true
		}
	}
	if len(st.h) > 4*max(w.n, 64) { // drop keys of deleted messages
		live := make(map[string]float32, w.n)
		st.sum = 0
		for i := range w.n {
			if h, ok := st.h[w.key(i)]; ok {
				live[w.key(i)] = h
				st.sum += float64(h)
			}
		}
		st.h = live
	}
	off := s.off.Y
	moved := math.Abs(off-st.lastOff) > 0.5 // wheel, scrollbar, keyboard, touch
	est := w.estimate()
	// While reading older messages, keep unmeasured heights stable.
	// A newly measured message below the anchor cannot then move it.
	if !moved && !st.follow && !w.toBottom && st.estimate > 0 {
		est = st.estimate
	}
	st.estimate = est
	var keys []string
	var tops []float64
	anchor := -1
	if w.verSet {
		keys, anchor = w.versionedPositions(changed)
	} else {
		st.vok = false
		st.keys = slices.Grow(st.keys[:0], w.n)[:w.n]
		keys = st.keys
		st.tops = slices.Grow(st.tops[:0], w.n+1)[:w.n+1]
		tops = st.tops
		tops[0] = float64(w.pad) // top padding of the list
		for i := range w.n {
			k := w.key(i)
			keys[i] = k
			h, ok := st.h[k]
			if !ok {
				h = est
			}
			tops[i+1] = tops[i] + float64(h)
			if k == st.anchorKey {
				anchor = i
			}
		}
	}
	top := func(i int) float64 {
		if w.verSet {
			return float64(w.pad) + st.vpos.height(i, float64(est))
		}
		return tops[i]
	}
	upper := func(n int, y float64) int {
		if w.verSet {
			return st.vpos.upper(n, y-float64(w.pad), float64(est))
		}
		return upperIndex(tops[:n], y)
	}
	total := top(w.n) + float64(w.pad)
	view := w.viewH()
	maxOff := max(0, total-view)

	switch {
	case w.toBottom:
		st.follow = true
	case moved && off < st.lastOff:
		st.follow = false
	case moved && off >= maxOff-2:
		st.follow = true
	}
	if w.noFollow {
		st.follow = false
	}
	switch {
	case st.follow:
		off = maxOff
	case !moved && anchor >= 0:
		off = top(anchor) + st.anchorOff // keep the view on its message
	}
	off = max(0, min(off, maxOff))
	if off != s.off.Y {
		s.off.Y = off
	}
	st.lastOff = off
	w.topReached = off <= 1 && !st.wasTop && total > view
	st.wasTop = off <= 1

	// The first message starting at or below the viewport top anchors the
	// view: its top is exact even when the messages above it are only
	// estimated (prepended history), so re-measuring them cannot move it.
	if a := upper(w.n, off-0.5); a < w.n {
		st.anchorKey, st.anchorOff, st.anchorIdx = keys[a], off-top(a), a
	} else if w.n > 0 {
		st.anchorKey, st.anchorOff, st.anchorIdx = keys[w.n-1], off-top(w.n-1), w.n-1
	}
	lo, hi := off-float64(w.overscan), off+view+float64(w.overscan)
	w.first = max(0, upper(w.n+1, lo)-1)
	w.end = min(w.n, upper(w.n+1, hi))
	s.base.Y = top(w.first)
	if w.first == 0 {
		s.base.Y = 0
		Gap(c, w.pad)
	}
	s.extent.Y = total
	st.built = st.built[:0]
	wake := c.wakeScope()
	for i := w.first; i < w.end; i++ {
		keyString(c, keys[i], func() {
			// Every message carries the gap below it, so its measured
			// height does not change when messages are added around it.
			row := c.add("col", "")
			row.ln.Dir = layout.Column
			row.ln.Padding = geom.Insets{Left: w.pad, Right: w.pad, Bottom: w.gap}
			c.body(row, func() { w.item(i) })
			row.setRole(a11y.RoleListItem)
			if c.a11yOn {
				pos, size := i+1, w.n
				row.fill(semFunc(func(s *a11y.Node) { s.PosInSet, s.SetSize = pos, size }))
			}
			st.built = append(st.built, blBuilt{keys[i], row.id, i})
		})
	}
	// Layout records the overscan rows even when the viewport clips away
	// their painters. Measure those rows before the list can go idle.
	rows := st.built
	paintScrollbars := w.sb.n.over
	w.sb.n.over = func(l *paint.List, r geom.Rect) {
		paintScrollbars(l, r)
		for _, row := range rows {
			if now, laidOut := c.nextRects[row.id]; laidOut {
				if old, measured := st.h[row.key]; !measured || math.Abs(float64(old-now.H)) > 0.5 {
					wake()
					c.transitioning = true
					break
				}
			}
		}
	}
	if !w.verSet {
		clear(keys)
	}
	if changed {
		c.animating = true // settle the new heights next frame
	}
	if !st.follow && total-view-off > 1 {
		c.body(w.outer.n, w.bottomButton)
	}
}

// versionedPositions updates the measured entries of the position index.
// The estimate is supplied at lookup time, so it never invalidates the index.
func (w *BubbleListW) versionedPositions(changed bool) ([]string, int) {
	st := w.st
	fresh := !st.vok || st.ver != w.version || st.vn != w.n
	from := w.appendFrom
	appending := fresh && from.set && st.vok && st.ver == from.version && st.vn == from.count &&
		w.version > st.ver && w.version-1 == st.ver && w.n > st.vn
	if changed && (!fresh || appending) {
		// The built indexes still refer to the cached prefix. Update before
		// extending so the new index entries include the latest measurements.
		for _, b := range st.built {
			if h, ok := st.h[b.key]; ok && b.idx < st.vn && st.vkeys[b.idx] == b.key && st.vh[b.idx] != h {
				st.vpos.measure(b.idx, st.vh[b.idx], h)
				st.vh[b.idx] = h
			}
		}
	}
	if fresh {
		start := 0
		if appending {
			start = st.vn
		} else if w.n < len(st.vkeys) {
			clear(st.vkeys[w.n:])
		}
		st.vkeys = slices.Grow(st.vkeys[:start], w.n-start)[:w.n]
		st.vh = slices.Grow(st.vh[:start], w.n-start)[:w.n]
		for i := start; i < w.n; i++ {
			k := w.key(i)
			st.vkeys[i] = k
			st.vh[i] = -1
			if h, ok := st.h[k]; ok {
				st.vh[i] = h
			}
		}
		if appending {
			st.vpos.extend(st.vh[start:])
		} else {
			st.vpos.reset(st.vh)
		}
		st.vok, st.ver, st.vn = true, w.version, w.n
	}
	anchor := -1
	if i := st.anchorIdx; st.anchorKey != "" && i >= 0 && i < w.n && st.vkeys[i] == st.anchorKey {
		anchor = i
	} else if fresh && !appending && st.anchorKey != "" {
		anchor = slices.Index(st.vkeys, st.anchorKey)
	}
	return st.vkeys, anchor
}

type blMeasured struct {
	height float64
	count  int
}

// blPositions is a Fenwick tree of measured height sums and row counts.
// A prefix of i messages has i-count estimated heights. Point updates and
// position queries are O(log n), and a new data version is built in O(n).
type blPositions []blMeasured

func (p *blPositions) reset(heights []float32) {
	tree := slices.Grow((*p)[:0], len(heights)+1)[:len(heights)+1]
	clear(tree)
	for i, h := range heights {
		j := i + 1
		if h >= 0 {
			tree[j].height += float64(h)
			tree[j].count++
		}
		if parent := j + (j & -j); parent < len(tree) {
			tree[parent].height += tree[j].height
			tree[parent].count += tree[j].count
		}
	}
	*p = tree
}

func (p *blPositions) extend(heights []float32) {
	start := len(*p)
	tree := slices.Grow(*p, len(heights))[:start+len(heights)]
	for i, h := range heights {
		j := start + i
		var entry blMeasured
		if h >= 0 {
			entry = blMeasured{height: float64(h), count: 1}
		}
		// The new entry spans (j-lowbit(j), j]. Existing entries
		// cover that interval up to j-1 without including other rows.
		first := j - (j & -j)
		for k := j - 1; k > first; k -= k & -k {
			entry.height += tree[k].height
			entry.count += tree[k].count
		}
		tree[j] = entry
	}
	*p = tree
}

func (p blPositions) measure(i int, old, height float32) {
	delta := float64(height)
	count := 1
	if old >= 0 {
		delta -= float64(old)
		count = 0
	}
	for j := i + 1; j < len(p); j += j & -j {
		p[j].height += delta
		p[j].count += count
	}
}

func (p blPositions) height(i int, est float64) float64 {
	var measured blMeasured
	for j := i; j > 0; j -= j & -j {
		measured.height += p[j].height
		measured.count += p[j].count
	}
	return measured.height + float64(i-measured.count)*est
}

// upper is upperIndex on the first n positions (excluding the top pad).
func (p blPositions) upper(n int, y, est float64) int {
	if n == 0 || y < 0 {
		return 0
	}
	var i int
	var measured blMeasured
	for step := 1 << (bits.Len(uint(n)) - 1); step > 0; step >>= 1 {
		j := i + step
		if j >= n {
			continue
		}
		h, count := measured.height+p[j].height, measured.count+p[j].count
		if h+float64(j-count)*est <= y {
			i, measured = j, blMeasured{h, count}
		}
	}
	return i + 1
}

// upperIndex returns the first i with tops[i] > y (len(tops) if none).
func upperIndex(tops []float64, y float64) int {
	lo, hi := 0, len(tops)
	for lo < hi {
		m := (lo + hi) / 2
		if tops[m] > y {
			hi = m
		} else {
			lo = m + 1
		}
	}
	return lo
}

// bottomButton is the floating "back to bottom" button over the list end.
func (w *BubbleListW) bottomButton() {
	c := w.c
	th := c.ThemeFor(theme.CompChat)
	tk := &th.Components.Chat
	inlineRow(c, func() {
		Tooltip(c, w.loc.Chat.ScrollToBottom, func() {
			const size = 32
			b := Row(c, nil, layout.Size(size, size))
			b.Bg(tk.ScrollButtonBg).Radius(size / 2).Shadow(tk.ScrollButtonShadow)
			if tk.ScrollButtonBorder.A > 0 {
				b.Border(1, tk.ScrollButtonBorder)
			}
			b.n.setRole(a11y.RoleButton).setName(w.loc.Chat.ScrollToBottom)
			ia := c.interact(b.n, true, input.CursorPointer)
			b.Opacity(c.AnimFrom(b.n.id, "in", 0, 1, th.DurationMid))
			b.n.over = func(l *paint.List, r geom.Rect) {
				col := th.TextSecondary
				if ia.Hovered() {
					col = th.Text
				}
				c.paintIcon(l, icon.ArrowDown, geom.Rect{X: r.X + 8, Y: r.Y + 8, W: 16, H: 16}, col, 0)
				if ia.FocusVisible() {
					drawFocusRing(l, th, r, geom.Rad(size/2))
				}
			}
			if ia.Clicked {
				w.st.follow = true
				c.touch()
			}
		})
	}, layout.Abs(0, layout.Unset, 0, 12), layout.Center())
}
