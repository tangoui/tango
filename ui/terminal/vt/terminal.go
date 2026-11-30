package vt

// Options configures a [Terminal].
type Options struct {
	Cols, Rows int // size in cells; raised to at least 1
	// Scrollback is the number of lines kept after they scroll off the
	// top. 0 means the default, 10 000; a negative value keeps none.
	Scrollback int
	// Reply receives the bytes the terminal sends back to the program,
	// such as cursor position and device attribute reports. It is called
	// during Write and may be nil. b is only valid during the call.
	Reply func(b []byte)
	// OnEvent runs synchronously during Write. It may be nil. It must
	// return promptly and must not reenter the terminal.
	OnEvent func(Event)
	// Clipboard receives OSC 52 operations during Write. A nil callback
	// ignores OSC 52. The caller owns authorization and clipboard access.
	Clipboard func(ClipboardRequest)
}

// DefaultScrollback is the scrollback length used when
// [Options.Scrollback] is 0.
const DefaultScrollback = 10000

// maxTitle bounds the window title, in bytes.
const maxTitle = 4096

// Modes are the terminal modes a view or input encoder needs to know.
type Modes struct {
	AppCursor       bool // DECCKM (?1): cursor keys send application sequences
	BracketedPaste  bool // ?2004: wrap pasted text in ESC [200~ … ESC [201~
	ShowCursor      bool // DECTCEM (?25): the cursor is visible
	AutoWrap        bool // DECAWM (?7): printing past the last column wraps
	AlternateScreen bool // the alternate screen buffer is active
	AppKeypad       bool
	ReverseVideo    bool
	AlternateScroll bool
	FocusReporting  bool
	Backarrow       bool
	NoAutoRepeat    bool
	Newline         bool
	MouseTracking   MouseTracking
	MouseFormat     MouseFormat
	SyncOutput      bool
	ModifyOtherKeys uint8
	KittyKeys       KittyFlags
}

func defaultModes() Modes { return Modes{ShowCursor: true, AutoWrap: true} }

// savedCursor is the state ESC 7 saves and ESC 8 restores.
type savedCursor struct {
	x, y     int
	pending  bool
	pen      Style
	charset  charsetState
	autoWrap bool
	origin   bool
}

// Terminal is a terminal emulator: it parses the bytes a program writes
// and keeps the resulting screen, cursor and modes.
//
// A Terminal is not safe for concurrent use; the caller serializes Write
// with reads of its state.
type Terminal struct {
	margins            margins
	p                  *Parser
	s                  *Screen
	reply              func([]byte)
	onEvent            func(Event)
	clipboard          func(ClipboardRequest)
	baseColors         *Colors
	colorOverrides     *Colors
	kittyPrimary       kittyState
	kittyAlternate     kittyState
	primary, alternate *Screen
	inactiveCursor     screenCursor
	altSave            savedCursor
	altSaved           bool

	cols, rows        int
	widthPx, heightPx int
	cx, cy            int
	// pending is DECAWM's "wrap on next character" state: the last
	// column was just written and cx stays on it until the next
	// printable character wraps.
	pending bool
	// joinable is set while the last input was a printed character, so
	// a zero-width code point joins it; any control, escape or control
	// sequence clears it, as in xterm.js.
	joinable bool
	grapheme graphemeState

	// generation advances whenever program output or a resize may have
	// changed the snapshot.
	generation    uint64
	layoutVersion uint64
	snapshot      *Snapshot
	snapTGen      uint64
	snapSGen      uint64
	synchronized  *Snapshot
	syncDirty     bool

	// pen is the style new characters get. penIdx caches its index in
	// the style table while penOK is set and the table's generation is
	// penGen.
	pen    Style
	penIdx uint16
	penGen uint32
	penOK  bool
	links  links

	saved                                                                       savedCursor
	modes                                                                       Modes
	title                                                                       string
	directory                                                                   Directory
	cursorStyle                                                                 CursorStyle
	scoX, scoY                                                                  int
	charset                                                                     charsetState
	tabs                                                                        []bool
	savedModes                                                                  map[int]bool
	insertMode, newlineMode, allowColumns, keepColumns, columnMode, reverseWrap bool

	// Rows of the viewport changed since TakeDirty; see TakeDirty and
	// TakeScroll.
	dirty      []bool
	allDirty   bool
	scrolled   int
	lastOffset int // the viewport offset dirty is relative to

	buf    []byte // scratch for replies
	out    []int  // reused result of TakeDirty
	replay *replayReceiver
}

// New returns a terminal with a blank screen and the cursor at the top
// left.
func New(o Options) *Terminal {
	sb := o.Scrollback
	if sb == 0 {
		sb = DefaultScrollback
	}
	t := &Terminal{reply: o.Reply, onEvent: o.OnEvent, clipboard: o.Clipboard, modes: defaultModes()}
	t.s = NewScreen(o.Cols, o.Rows, max(sb, 0))
	t.primary = t.s
	t.saved.autoWrap = true
	t.inactiveCursor.saved.autoWrap = true
	t.cols, t.rows = t.s.Size()
	t.resetMargins()
	t.resizeTabs(t.cols)
	t.dirty = make([]bool, t.rows)
	t.allDirty = true
	t.p = NewParser((*handler)(t))
	return t
}

// Write feeds program output to the terminal. Input may be split across
// calls at any byte, including inside a UTF-8 sequence.
func (t *Terminal) Write(b []byte) {
	if t.replay != nil {
		b = t.consumeReplay(b, false)
		if len(b) == 0 {
			return
		}
	}
	t.generation++
	t.p.Write(b)
}

// Screen returns the active screen. The pointer remains valid for the
// terminal's lifetime and continues to refer to the same buffer.
func (t *Terminal) Screen() *Screen { return t.s }

// Cursor returns the cursor's active-area position and whether it is
// shown (DECTCEM). After the last column is written x stays on it until
// the next character wraps.
func (t *Terminal) Cursor() (x, y int, visible bool) {
	return t.cx, t.cy, t.modes.ShowCursor
}

// Title returns the window title last set with OSC 0 or OSC 2.
func (t *Terminal) Title() string { return t.title }

// Modes returns the current modes.
func (t *Terminal) Modes() Modes { return t.modes }

// LayoutVersion advances when previously obtained grid coordinates expire.
func (t *Terminal) LayoutVersion() uint64 { return t.layoutVersion }

// Resize changes the terminal to cols×rows cells (each at least 1). Lines
// in the primary scrollback and screen reflow when changing width. The
// alternate buffer stays a fixed grid. Losing rows keeps the cursor's
// line on screen by moving lines into scrollback when possible.
func (t *Terminal) Resize(cols, rows int) {
	cols, rows = max(cols, 1), max(rows, 1)
	if cols == t.cols && rows == t.rows {
		return // keep the pending wrap and skip the redraw, as xterm.js
	}
	t.generation++
	t.layoutVersion++
	var altSave *savedCursor
	if t.altSaved {
		altSave = &t.altSave
	}
	if t.modes.AlternateScreen {
		t.loadScreenCursor(resizeScreenCursor(t.alternate, t.cursorOfScreen(), cols, rows))
		t.inactiveCursor = resizePrimary(t.primary, t.inactiveCursor, altSave, cols, rows)
	} else {
		t.loadScreenCursor(resizePrimary(t.primary, t.cursorOfScreen(), nil, cols, rows))
		if t.alternate != nil {
			t.inactiveCursor = resizeScreenCursor(t.alternate, t.inactiveCursor, cols, rows)
		}
	}
	t.cols, t.rows = cols, rows
	t.resizeTabs(cols)
	oldMargins := t.margins
	t.resetMargins()
	t.margins.origin, t.margins.horizontal = oldMargins.origin, oldMargins.horizontal
	t.joinable = false
	if len(t.dirty) != t.rows {
		t.dirty = make([]bool, t.rows)
	}
	t.markAll()
}

// TakeDirty returns the viewport rows that changed since the last call,
// in ascending order, and clears the record. all is true, and rows nil,
// when the whole viewport must be redrawn: after a resize, ED 2, RIS, a
// change of the viewport offset or more scrolling than the viewport has
// rows. The slice is reused by the next call.
//
// Rows are relative to the viewport after the scroll TakeScroll reports:
// a view shifts its old image up by TakeScroll() rows, then repaints rows.
func (t *Terminal) TakeDirty() (rows []int, all bool) {
	if t.modes.SyncOutput {
		dirty := t.syncDirty
		t.syncDirty = false
		return nil, dirty
	}
	if t.allDirty || t.s.ViewOffset() != t.lastOffset {
		t.allDirty = false
		t.scrolled = 0
		t.lastOffset = t.s.ViewOffset()
		clear(t.dirty)
		return nil, true
	}
	t.out = t.out[:0]
	for y, d := range t.dirty {
		if d {
			t.out = append(t.out, y)
		}
	}
	clear(t.dirty)
	return t.out, false
}

// TakeScroll returns how many lines the viewport content moved up since
// the last call and clears the count. It is 0 while a full redraw is
// pending (see TakeDirty), so a view calls it before TakeDirty.
func (t *Terminal) TakeScroll() int {
	if t.modes.SyncOutput || t.allDirty || t.s.ViewOffset() != t.lastOffset {
		return 0
	}
	n := t.scrolled
	t.scrolled = 0
	return n
}

// markRow records that active row y changed.
func (t *Terminal) markRow(y int) {
	if vy := y + t.s.offset; vy < t.rows {
		t.dirty[vy] = true
	}
}

// markRows records that active rows y0 through y1 (inclusive) changed.
func (t *Terminal) markRows(y0, y1 int) {
	for y := max(y0, 0); y <= y1; y++ {
		t.markRow(y)
	}
}

func (t *Terminal) markAll() { t.allDirty = true }

// penIndex returns the pen's style index, interning it if the cached one
// may be stale: after the pen changed, after the table renumbered and
// after the table was full and handed out the default instead.
func (t *Terminal) penIndex() uint16 {
	tb := &t.s.styles
	if t.penOK && t.penGen == tb.gen {
		return t.penIdx
	}
	pen := t.pen
	pen.LinkID = t.links.active
	i := tb.Intern(pen)
	t.penIdx, t.penGen = i, tb.gen
	t.penOK = i != 0 || pen == Style{}
	return i
}

// setPen changes the pen.
func (t *Terminal) setPen(st Style) {
	if st != t.pen {
		t.pen = st
		t.penOK = false
	}
}

// eraseCell is the cell erased and inserted areas are filled with: a
// blank in the pen's background color, as xterm does.
func (t *Terminal) eraseCell() Cell {
	if t.pen.Bg == ColorDefault {
		return BlankCell
	}
	return Cell{Style: t.s.styles.Intern(Style{Bg: t.pen.Bg}), Width: 1}
}

// fillErase fills cells with the erase cell.
func (t *Terminal) fillErase(cells []Cell) {
	if e := t.eraseCell(); e == BlankCell {
		FillBlank(cells)
	} else {
		for i := range cells {
			cells[i] = e
		}
	}
}

// eraseRange erases columns x0 through x1-1 of active row y, blanking
// any wide character cut in half at either end.
func (t *Terminal) eraseRange(y, x0, x1 int) {
	x0, x1 = max(x0, 0), min(x1, t.cols)
	if x0 >= x1 {
		return
	}
	l := t.s.Line(y)
	t.splitWide(l, x0, x1)
	l.clearCombining(x0, x1)
	t.fillErase(l.Cells[x0:x1])
	t.markRow(y)
}

// splitWide prepares cells x0 through x1-1 of l to be overwritten: a wide
// character with only one half inside the range becomes a blank so no
// half-character is left outside it.
func (t *Terminal) splitWide(l *Line, x0, x1 int) {
	c := l.Cells
	if x0 > 0 && x0 < len(c) && c[x0].Width == 0 {
		c[x0-1] = Cell{Style: c[x0-1].Style, Width: 1}
		l.clearCombining(x0-1, x0)
	}
	if x1 > 0 && x1 < len(c) && c[x1].Width == 0 {
		c[x1] = Cell{Style: c[x1].Style, Width: 1}
	}
}

// fixWideAt blanks a broken wide character half at column x of l after
// cells were shifted: a right half without its left, or a left half
// without its right.
func fixWideAt(l *Line, x int) {
	c := l.Cells
	if x < 0 || x >= len(c) {
		return
	}
	switch c[x].Width {
	case 0:
		if x == 0 || c[x-1].Width != 2 {
			c[x] = Cell{Style: c[x].Style, Width: 1}
		}
	case 2:
		if x+1 >= len(c) || c[x+1].Width != 0 {
			c[x] = Cell{Style: c[x].Style, Width: 1}
			l.clearCombining(x, x+1)
		}
	}
}

// index moves the cursor down a line, scrolling the screen up at the
// bottom row (LF, IND).
func (t *Terminal) index() {
	if t.margins.top == 0 && t.margins.bottom == t.rows-1 &&
		t.margins.left == 0 && t.margins.right == t.cols-1 {
		if t.cy == t.rows-1 {
			t.scrollUp()
		} else {
			t.cy++
		}
		return
	}
	if t.cy == t.margins.bottom && t.cx >= t.margins.left && t.cx <= t.margins.right {
		t.shiftRegion(t.margins.top, t.margins.bottom, 1)
		return
	}
	t.cy = min(t.cy+1, t.rows-1)
	t.cx = min(t.cx, t.rowRight())
}

// scrollUp scrolls the whole screen up a line into the scrollback.
func (t *Terminal) scrollUp() {
	s := t.s
	o := s.offset
	s.ScrollUp(0, t.rows-1)
	if e := t.eraseCell(); e != BlankCell {
		cells := s.Line(t.rows - 1).Cells
		for i := range cells {
			cells[i] = e
		}
	}
	switch {
	case o == 0:
		// The viewport shows the active area: its content moved up.
		if t.scrolled++; t.scrolled >= t.rows {
			t.markAll()
		} else {
			copy(t.dirty, t.dirty[1:])
			t.dirty[t.rows-1] = true
		}
	case s.offset == o+1:
		// The viewport kept its lines; the new row is below it.
	default:
		t.markAll() // the viewport's top line was evicted
	}
	if t.lastOffset == o {
		t.lastOffset = s.offset
	}
}

// wrap performs the pending wrap: it marks the current line as continued
// and moves to the start of the next.
func (t *Terminal) wrap() {
	if t.margins.left == 0 && t.printRight() == t.rowRight() {
		t.s.Line(t.cy).Wrapped = true
	}
	t.pending = false
	t.cx = t.carriageColumn()
	t.index()
}

// startPrint resolves a pending wrap before a character of width w is
// printed and reports whether it can be printed.
func (t *Terminal) startPrint(w int) bool {
	t.cx = min(t.cx, t.rowRight())
	if t.pending {
		if t.modes.AutoWrap {
			t.wrap()
		} else {
			t.pending = false
		}
	}
	if w == 2 && t.cx == t.printRight() {
		if !t.modes.AutoWrap || t.cx-t.carriageColumn() < 1 {
			return false // as xterm.js: dropped
		}
		// It does not fit: blank the last column and wrap.
		l := t.s.Line(t.cy)
		t.splitWide(l, t.cx, t.cx+1)
		l.clearCombining(t.cx, t.cx+1)
		l.Cells[t.cx] = Cell{Style: t.penIndex(), Width: 1}
		t.markRow(t.cy)
		t.wrap()
		if t.cx == t.printRight() {
			return false
		}
	}
	return true
}

// printASCII writes a run of printable ASCII at the cursor.
func (t *Terminal) printASCII(b []byte) {
	if len(b) != 0 && t.joinable && t.grapheme.prev == gbPrepend {
		t.print(t.charset.mapGL(b[0]))
		b = b[1:]
	}
	for len(b) != 0 && (t.charset.g[t.charset.gl] != 0 && t.charset.g[t.charset.gl] != 'B' || t.charset.single != 0) {
		t.print(t.charset.mapGL(b[0]))
		b = b[1:]
	}
	for len(b) > 0 {
		if t.pending {
			if t.modes.AutoWrap {
				t.wrap()
			} else {
				t.pending = false
			}
		}
		l := t.s.Line(t.cy)
		right := t.lineRight(l)
		t.cx = min(t.cx, right)
		if !t.modes.AutoWrap && t.cx == right && len(b) > 1 {
			// Without autowrap only the last byte survives in the last
			// column.
			b = b[len(b)-1:]
		}
		st := t.penIndex()
		x := t.cx
		n := min(len(b), right+1-x)
		if t.insertMode {
			t.editChars(t.cy, n, true)
		}
		t.splitWide(l, x, x+n)
		if len(l.combiningMarks()) != 0 {
			l.clearCombining(x, x+n)
		}
		cells := l.Cells[x : x+n]
		for i, c := range b[:n] {
			cells[i] = Cell{Rune: rune(c), Style: st, Width: 1}
		}
		if vy := t.cy + t.s.offset; vy < t.rows {
			t.dirty[vy] = true
		}
		b = b[n:]
		t.joinable = true
		t.grapheme = graphemeState{}
		if x+n > right {
			t.cx = right
			t.pending = true
		} else {
			t.cx = x + n
		}
	}
}

// print writes one non-ASCII code point at the cursor.
func (t *Terminal) print(r rune) {
	if r >= 0x80 && r <= 0x9F {
		t.joinable = false
		return // C1 controls are not printable
	}
	if r == 0xFEFF {
		return // a byte order mark is dropped, as in xterm.js
	}
	w, class := Width(r), classOf(r)
	if t.appendGrapheme(r, class, w) {
		return
	}
	if w == 0 {
		// Nothing to join: as xterm.js, the mark takes a cell of its
		// own, two for the emoji presentation selector.
		w = 1
		if r == 0xFE0F {
			w = 2
		}
	}
	if !t.startPrint(w) {
		t.joinable = false
		return
	}
	t.joinable = true
	t.grapheme = graphemeState{}
	t.grapheme.accept(r, class)
	st := t.penIndex()
	l := t.s.Line(t.cy)
	x := t.cx
	if t.insertMode {
		t.editChars(t.cy, w, true)
	}
	t.splitWide(l, x, x+w)
	l.clearCombining(x, x+w)
	l.Cells[x] = Cell{Rune: r, Style: st, Width: uint8(w)}
	if w == 2 {
		l.Cells[x+1] = Cell{Style: st}
	}
	t.markRow(t.cy)
	if right := t.printRight(); x+w > right {
		t.cx = right
		t.pending = true
	} else {
		t.cx = x + w
	}
}

// sendReply sends b to the program.
func (t *Terminal) sendReply(b []byte) {
	if t.reply != nil {
		t.reply(b)
	}
}

// execute handles a C0 control.
func (t *Terminal) execute(c byte) {
	switch c {
	case 0x07: // BEL
		if t.onEvent != nil {
			t.onEvent(Event{Kind: EventBell})
		}
	case 0x08: // BS
		if t.reverseWrap && t.modes.AutoWrap && t.cx == t.carriageColumn() && t.cy > t.margins.top && t.s.Line(t.cy-1).Wrapped {
			t.cy--
			t.cx = t.rowRight()
			t.pending = false
			return
		}
		t.pending = false
		if t.cx > 0 {
			t.cx--
		}
	case 0x09: // HT: next multiple of 8, stopping at the last column
		t.tab(1, 1)
	case 0x0A, 0x0B, 0x0C: // LF, VT, FF
		t.pending = false
		if t.newlineMode {
			t.cx = t.carriageColumn()
		}
		t.index()
	case 0x0D: // CR
		t.pending = false
		t.cx = t.carriageColumn()
	case 0x0E: // SO
		t.charset.gl = 1
	case 0x0F: // SI
		t.charset.gl = 0
	}
	// BEL and the rest are ignored.
}

// esc handles an escape sequence.
func (t *Terminal) esc(inter []byte, final byte) {
	if len(inter) > 0 {
		if len(inter) == 1 {
			if inter[0] == '#' {
				t.setRowSize(final)
			} else {
				t.charset.designate(inter[0], final)
			}
		}
		return
	}
	switch final {
	case '7': // DECSC
		t.saved = t.captureCursor()
	case '8': // DECRC
		t.restoreCursor(t.saved)
	case '=':
		t.modes.AppKeypad = true
	case '>':
		t.modes.AppKeypad = false
	case 'H':
		t.tabs[t.cx] = true
	case 'N', 'O':
		t.charset.single = final - 'N' + 2
	case 'n', 'o':
		t.charset.gl = final - 'n' + 2
	case '~', '}', '|':
		t.charset.gr = '~' - final + 1
	case 'D': // IND
		t.pending = false
		t.index()
	case 'E': // NEL
		t.pending = false
		t.cx = t.carriageColumn()
		t.index()
	case 'M': // RI
		t.pending = false
		if t.cy == t.margins.top && t.withinMargins() {
			t.shiftRegion(t.margins.top, t.margins.bottom, -1)
		} else {
			t.cy = max(t.cy-1, 0)
			t.cx = min(t.cx, t.rowRight())
		}
	case 'c': // RIS
		t.resetAll()
	}
}

// resetAll is RIS: everything but the title and size back to the state
// New leaves.
func (t *Terminal) resetAll() {
	t.EndSynchronizedOutput()
	t.primary.reset()
	if t.alternate != nil {
		t.alternate.reset()
	}
	t.s = t.primary
	t.inactiveCursor = screenCursor{saved: savedCursor{autoWrap: true}}
	t.loadScreenCursor(t.inactiveCursor)
	t.altSave, t.altSaved = savedCursor{}, false
	t.pen, t.penOK = Style{}, false
	t.links = links{next: t.links.next}
	t.modes = defaultModes()
	t.directory = Directory{}
	t.colorOverrides = nil
	t.kittyPrimary, t.kittyAlternate = kittyState{}, kittyState{}
	t.resetMargins()
	t.cursorStyle = CursorDefault
	t.charset = charsetState{}
	t.tabs = t.tabs[:0]
	t.resizeTabs(t.cols)
	t.savedModes = nil
	t.insertMode, t.newlineMode, t.allowColumns, t.keepColumns, t.columnMode, t.reverseWrap = false, false, false, false, false, false
	t.layoutVersion++
	t.markAll()
}

// handler is the [Handler] the terminal's parser reports to. It is a
// separate type so the Handler methods stay out of Terminal's API.
type handler Terminal

func (h *handler) Print(r rune)        { (*Terminal)(h).print(r) }
func (h *handler) PrintASCII(b []byte) { (*Terminal)(h).printASCII(b) }
func (h *handler) Execute(b byte) {
	h.joinable = false
	(*Terminal)(h).execute(b)
}
func (h *handler) ESC(inter []byte, final byte) {
	h.joinable = false
	(*Terminal)(h).esc(inter, final)
}
func (h *handler) OSC(data []byte) {
	h.joinable = false
	(*Terminal)(h).osc(data)
}
func (h *handler) CSI(p *Params, inter []byte, final, private byte) {
	h.joinable = false
	(*Terminal)(h).csi(p, inter, final, private)
}
func (h *handler) DCS(p *Params, inter []byte, final byte, data []byte) {
	h.joinable = false
	if p.Len() == 0 && string(inter) == "+" && final == 'q' {
		(*Terminal)(h).replyTermcap(data)
	}
}
