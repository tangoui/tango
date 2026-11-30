package vt

import (
	"encoding/binary"
	"slices"
	"unicode/utf8"
)

type replayWriter struct {
	buf     []byte
	cells   int
	invalid bool
}

func (w *replayWriter) number(v uint64) {
	w.buf = binary.AppendUvarint(w.buf, v)
}

func (w *replayWriter) count(v int) { w.number(uint64(v)) }

func (w *replayWriter) octets(v ...byte) { w.buf = append(w.buf, v...) }

func (w *replayWriter) str(s string) {
	w.count(len(s))
	w.buf = append(w.buf, s...)
}

func (w *replayWriter) word(v uint32) { w.buf = binary.LittleEndian.AppendUint32(w.buf, v) }

func (w *replayWriter) flags(values ...bool) {
	var mask uint64
	for i, value := range values {
		if value {
			mask |= 1 << i
		}
	}
	w.number(mask)
}

type replayFlags uint64

func (f replayFlags) has(i int) bool { return f&(1<<i) != 0 }

type replayReader struct {
	buf     []byte
	cells   int
	invalid bool
}

func (r *replayReader) take(n int) []byte {
	if r.invalid || n < 0 || n > len(r.buf) {
		r.invalid = true
		return nil
	}
	b := r.buf[:n]
	r.buf = r.buf[n:]
	return b
}

func (r *replayReader) number() uint64 {
	if r.invalid {
		return 0
	}
	v, n := binary.Uvarint(r.buf)
	if n <= 0 {
		r.invalid = true
		return 0
	}
	r.buf = r.buf[n:]
	return v
}

func (r *replayReader) count(maximum int) int {
	v := r.number()
	if maximum < 0 || v > uint64(maximum) {
		r.invalid = true
		return 0
	}
	return int(v)
}

func (r *replayReader) octet(maximum byte) byte {
	b := r.take(1)
	if b == nil {
		return 0
	}
	if b[0] > maximum {
		r.invalid = true
		return 0
	}
	return b[0]
}

func (r *replayReader) flags(n int) replayFlags {
	return replayFlags(r.count(1<<n - 1))
}

func (r *replayReader) str(maxLen int) string {
	return string(r.take(r.count(maxLen)))
}

func (r *replayReader) word() uint32 {
	if b := r.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

func (w *replayWriter) geometry(cols, rows int) {
	if cols < 1 || rows < 1 || rows > (replayCells-w.cells)/cols {
		w.invalid = true
		return
	}
	w.cells += rows * cols
}

func (r *replayReader) geometry(cols, rows int) {
	if cols < 1 || rows < 1 || rows > (replayCells-r.cells)/cols {
		r.invalid = true
		return
	}
	r.cells += rows * cols
}

const replayMaxInt = int(^uint(0) >> 1)

func (t *Terminal) encodeReplay(options StateOptions) []byte {
	w := replayWriter{}
	w.count(t.cols)
	w.count(t.rows)
	w.modes(t.modes)
	w.cursor(t.cursorOfScreen())
	w.cursor(t.inactiveCursor)
	w.flags(t.altSaved, t.insertMode, t.newlineMode, t.allowColumns,
		t.keepColumns, t.columnMode, t.reverseWrap, t.joinable, t.alternate != nil)
	if t.altSaved {
		w.savedCursor(t.altSave)
	}
	w.style(t.pen)
	w.charset(t.charset)
	m := t.margins
	w.count(m.top)
	w.count(m.bottom)
	w.count(m.left)
	w.count(m.right)
	w.flags(m.origin, m.horizontal)
	w.octets(byte(t.cursorStyle))
	if t.joinable {
		g := t.grapheme
		w.octets(byte(g.prev))
		w.flags(g.riOdd, g.pictograph, g.pictographZWJ, g.indic, g.indicLink)
	}
	for _, tab := range t.tabs {
		w.flags(tab)
	}
	w.count(len(t.savedModes))
	keys := make([]int, 0, len(t.savedModes))
	for key := range t.savedModes {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		w.count(key)
		w.flags(t.savedModes[key])
	}
	w.kitty(t.kittyPrimary)
	w.kitty(t.kittyAlternate)
	w.str(t.title)
	w.str(t.directory.URI)
	w.str(t.directory.Host)
	w.str(t.directory.Path)
	w.colors(t.colorOverrides)
	w.links(t.links)
	omit := 0
	if options.MaxHistory != 0 {
		omit = max(0, t.primary.sbLen-max(0, options.MaxHistory))
	}
	w.screen(t.primary, omit)
	if t.alternate != nil {
		w.screen(t.alternate, 0)
	}
	if t.synchronized != nil {
		w.frozen(t.synchronized)
	}
	w.parser(t.p)
	if w.invalid || len(w.buf) > replayBytes {
		return nil
	}
	return w.buf
}

func decodeReplay(data []byte, cols, rows int) *Terminal {
	r := replayReader{buf: data}
	if r.count(replayCells) != cols || r.count(replayCells) != rows ||
		cols < 1 || rows < 1 || rows > replayCells/cols {
		return nil
	}
	t := &Terminal{cols: cols, rows: rows, modes: r.modes()}
	t.loadScreenCursor(r.cursor(cols, rows))
	t.inactiveCursor = r.cursor(cols, rows)
	f := r.flags(9)
	t.altSaved, t.insertMode, t.newlineMode = f.has(0), f.has(1), f.has(2)
	t.allowColumns, t.keepColumns, t.columnMode = f.has(3), f.has(4), f.has(5)
	t.reverseWrap, t.joinable = f.has(6), f.has(7)
	if t.altSaved {
		t.altSave = r.savedCursor(cols, rows)
	}
	t.pen, t.charset = r.style(), r.charset()
	t.margins.top, t.margins.bottom = r.count(rows-1), r.count(rows-1)
	t.margins.left, t.margins.right = r.count(cols-1), r.count(cols-1)
	mf := r.flags(2)
	t.margins.origin, t.margins.horizontal = mf.has(0), mf.has(1)
	t.cursorStyle = CursorStyle(r.octet(byte(CursorSteadyBar)))
	if t.joinable {
		t.grapheme.prev = graphemeClass(r.octet(byte(gbLVT)))
		g := r.flags(5)
		t.grapheme.riOdd, t.grapheme.pictograph, t.grapheme.pictographZWJ = g.has(0), g.has(1), g.has(2)
		t.grapheme.indic, t.grapheme.indicLink = g.has(3), g.has(4)
	}
	if cols > len(r.buf) {
		return nil
	}
	t.tabs = make([]bool, cols)
	for i := range t.tabs {
		t.tabs[i] = r.flags(1).has(0)
	}
	if n := r.count(64); n != 0 {
		t.savedModes = make(map[int]bool, n)
		for range n {
			key := r.count(maxParamVal)
			if _, known := t.mode(key, true); !known {
				r.invalid = true
			}
			t.savedModes[key] = r.flags(1).has(0)
		}
	}
	t.kittyPrimary, t.kittyAlternate = r.kitty(), r.kitty()
	t.title = r.text(maxTitle)
	t.directory = Directory{URI: r.text(maxTitle), Host: r.text(maxTitle), Path: r.text(maxTitle)}
	t.colorOverrides = r.colors()
	t.links = r.links()
	t.primary = r.screen(cols, rows, false)
	if f.has(8) {
		t.alternate = r.screen(cols, rows, true)
	}
	if t.modes.SyncOutput {
		t.synchronized = r.frozen()
	}
	t.p = r.parser()
	if r.invalid || len(r.buf) != 0 || t.modes.AlternateScreen && t.alternate == nil ||
		t.margins.top > t.margins.bottom || t.margins.left > t.margins.right {
		return nil
	}
	return t
}

func (r *replayReader) text(maxLen int) string {
	s := r.str(maxLen)
	if !utf8.ValidString(s) {
		r.invalid = true
	}
	return s
}

func (w *replayWriter) modes(m Modes) {
	w.flags(m.AppCursor, m.BracketedPaste, m.ShowCursor, m.AutoWrap, m.AlternateScreen,
		m.AppKeypad, m.ReverseVideo, m.AlternateScroll, m.FocusReporting, m.Backarrow,
		m.NoAutoRepeat, m.Newline, m.SyncOutput)
	w.octets(byte(m.MouseTracking), byte(m.MouseFormat), m.ModifyOtherKeys, byte(m.KittyKeys))
}

func (r *replayReader) modes() Modes {
	f := r.flags(13)
	return Modes{
		AppCursor: f.has(0), BracketedPaste: f.has(1), ShowCursor: f.has(2),
		AutoWrap: f.has(3), AlternateScreen: f.has(4), AppKeypad: f.has(5),
		ReverseVideo: f.has(6), AlternateScroll: f.has(7), FocusReporting: f.has(8),
		Backarrow: f.has(9), NoAutoRepeat: f.has(10), Newline: f.has(11), SyncOutput: f.has(12),
		MouseTracking:   MouseTracking(r.octet(byte(MouseTrackingAny))),
		MouseFormat:     MouseFormat(r.octet(byte(MouseFormatSGRPixel))),
		ModifyOtherKeys: r.octet(2), KittyKeys: KittyFlags(r.octet(byte(kittyMask))),
	}
}

func (w *replayWriter) charset(c charsetState) {
	w.octets(c.g[:]...)
	w.octets(c.gl, c.gr, c.single)
}

func (r *replayReader) charset() charsetState {
	var c charsetState
	copy(c.g[:], r.take(len(c.g)))
	c.gl, c.gr, c.single = r.octet(3), r.octet(3), r.octet(3)
	return c
}

func (w *replayWriter) savedCursor(c savedCursor) {
	w.count(c.x)
	w.count(c.y)
	w.flags(c.pending, c.autoWrap, c.origin)
	w.style(c.pen)
	w.charset(c.charset)
}

func (r *replayReader) savedCursor(cols, rows int) savedCursor {
	x, y, f := r.count(cols-1), r.count(rows-1), r.flags(3)
	return savedCursor{x: x, y: y, pending: f.has(0), autoWrap: f.has(1), origin: f.has(2),
		pen: r.style(), charset: r.charset()}
}

func (w *replayWriter) cursor(c screenCursor) {
	w.count(c.x)
	w.count(c.y)
	w.flags(c.pending)
	w.savedCursor(c.saved)
	w.count(c.scoX)
	w.count(c.scoY)
}

func (r *replayReader) cursor(cols, rows int) screenCursor {
	return screenCursor{x: r.count(cols - 1), y: r.count(rows - 1), pending: r.flags(1).has(0),
		saved: r.savedCursor(cols, rows), scoX: r.count(cols - 1), scoY: r.count(rows - 1)}
}

func (w *replayWriter) style(s Style) {
	w.word(uint32(s.Fg))
	w.word(uint32(s.Bg))
	w.count(int(s.Attr))
	w.octets(byte(s.Underline))
	w.word(uint32(s.UnderlineColor))
	w.number(s.LinkID)
}

func (r *replayReader) style() Style {
	return Style{Fg: Color(r.word()), Bg: Color(r.word()), Attr: Attr(r.count(0xffff)),
		Underline: UnderlineStyle(r.octet(255)), UnderlineColor: Color(r.word()), LinkID: r.number()}
}

func (w *replayWriter) kitty(k kittyState) {
	w.octets(byte(k.active), byte(k.depth))
	for _, value := range k.stack[:k.depth] {
		w.octets(byte(value))
	}
}

func (r *replayReader) kitty() kittyState {
	var k kittyState
	k.active, k.depth = KittyFlags(r.octet(byte(kittyMask))), int(r.octet(byte(len(k.stack))))
	for i := range k.depth {
		k.stack[i] = KittyFlags(r.octet(byte(kittyMask)))
	}
	return k
}

func (w *replayWriter) colors(c *Colors) {
	w.flags(c != nil)
	if c != nil {
		for _, color := range c.Palette {
			w.word(uint32(color))
		}
		w.word(uint32(c.Foreground))
		w.word(uint32(c.Background))
		w.word(uint32(c.Cursor))
	}
}

func (r *replayReader) colors() *Colors {
	if !r.flags(1).has(0) {
		return nil
	}
	var c Colors
	for i := range c.Palette {
		c.Palette[i] = Color(r.word())
	}
	c.Foreground, c.Background, c.Cursor = Color(r.word()), Color(r.word()), Color(r.word())
	return &c
}

func (w *replayWriter) links(l links) {
	w.number(l.active)
	w.number(l.next)
	w.count(len(l.byID))
	ids := make([]uint64, 0, len(l.byID))
	for id := range l.byID {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		key := l.byID[id]
		w.number(id)
		w.str(key.params)
		w.str(key.url)
	}
}

func (r *replayReader) links() links {
	l := links{active: r.number(), next: r.number()}
	if n := r.count(maxLinks); n > 0 {
		l.byID = make(map[uint64]linkKey, n)
		l.byKey = make(map[linkKey]uint64, n)
		for range n {
			id := r.number()
			key := linkKey{params: r.str(256), url: r.text(maxLinkURL)}
			if id == 0 || id > l.next || key.url == "" || l.byID[id] != (linkKey{}) || l.byKey[key] != 0 {
				r.invalid = true
				break
			}
			l.byID[id], l.byKey[key] = key, id
		}
	}
	if l.active != 0 && l.byID[l.active].url == "" {
		r.invalid = true
	}
	return l
}

func (w *replayWriter) parser(p *Parser) {
	w.octets(byte(p.state), byte(p.nUTF))
	w.octets(p.utf[:p.nUTF]...)
	if p.state == sGround {
		return
	}
	w.octets(byte(p.afterString), p.private, p.final, byte(p.nInter))
	w.octets(p.inter[:p.nInter]...)
	w.flags(p.tooLong, p.params.skip)
	w.octets(byte(p.params.k))
	for i := range p.params.k {
		sub := p.params.Sub(i)
		w.octets(byte(len(sub)))
		for _, n := range sub {
			w.count(n)
		}
	}
	w.count(len(p.buf))
	w.octets(p.buf...)
}

func (r *replayReader) parser() *Parser {
	p := &Parser{state: state(r.octet(byte(numStates - 1)))}
	p.nUTF = int(r.octet(utf8.UTFMax - 1))
	copy(p.utf[:], r.take(p.nUTF))
	if p.nUTF != 0 && (p.state != sGround || utf8.FullRune(p.utf[:p.nUTF])) {
		r.invalid = true
	}
	if p.state == sGround {
		return p
	}
	p.afterString = action(r.octet(byte(aStringEnd)))
	switch p.afterString {
	case aNone:
	case aOSCEnd, aDCSEnd, aStringEnd:
		if p.state != sEscape {
			r.invalid = true
		}
	default:
		r.invalid = true
	}
	p.private, p.final = r.octet(255), r.octet(255)
	p.nInter = int(r.octet(maxInter))
	copy(p.inter[:], r.take(p.nInter))
	f := r.flags(2)
	p.tooLong, p.params.skip = f.has(0), f.has(1)
	p.params.k = int(r.octet(maxParams))
	for i := range p.params.k {
		n := r.octet(maxSubParams)
		if n == 0 {
			r.invalid = true
			break
		}
		p.params.n[i] = n
		for j := range int(n) {
			p.params.v[i][j] = r.count(maxParamVal)
		}
	}
	p.buf = slices.Clone(r.take(r.count(maxStringLen)))
	return p
}
