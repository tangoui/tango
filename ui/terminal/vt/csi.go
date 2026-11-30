package vt

import "strconv"

// da1Reply answers primary device attributes like xterm.js: a VT100 with
// advanced video.
const da1Reply = "\x1b[?1;2c"

// csi handles a control sequence. Sequences M1 does not implement are
// ignored.
func (t *Terminal) csi(p *Params, inter []byte, final, private byte) {
	if len(inter) > 0 {
		if len(inter) == 1 && inter[0] == ' ' && private == 0 && final == 'q' {
			t.setCursorStyle(p)
		}
		if len(inter) == 1 && inter[0] == '\'' && private == 0 && t.withinMargins() {
			n := min(p.Get(0, 1), t.cols)
			switch final {
			case '}': // DECIC
				for y := t.margins.top; y <= t.margins.bottom; y++ {
					t.editChars(y, n, true)
				}
			case '~': // DECDC
				for y := t.margins.top; y <= t.margins.bottom; y++ {
					t.editChars(y, n, false)
				}
			}
		}
		return
	}
	switch private {
	case 0:
	case '?':
		switch final {
		case 'h':
			t.setModes(p, true)
		case 'l':
			t.setModes(p, false)
		case 'J': // DECSED: no protected cells yet, so as ED
			t.eraseDisplay(p.Get(0, 0))
		case 'K': // DECSEL
			t.eraseLine(p.Get(0, 0))
		}
		return
	default:
		return
	}

	// The count most sequences take, clamped so that pos+n cannot
	// overflow a 32-bit int; no count does more than the screen size.
	n := min(p.Get(0, 1), max(t.cols, t.rows))
	switch final {
	case 'A': // CUU
		t.relative(t.cx, t.cy-n)
	case 'B', 'e': // CUD, VPR
		t.relative(t.cx, t.cy+n)
	case 'C', 'a': // CUF, HPR
		t.relative(t.cx+n, t.cy)
	case 'D': // CUB
		t.relative(t.cx-n, t.cy)
	case 'E': // CNL
		t.relative(t.cx, t.cy+n)
		t.cx = t.carriageColumn()
	case 'F': // CPL
		t.relative(t.cx, t.cy-n)
		t.cx = t.carriageColumn()
	case 'G', '`': // CHA, HPA
		x := n - 1
		if t.margins.origin {
			x = t.margins.left + min(x, t.margins.right-t.margins.left)
		}
		t.moveTo(x, t.cy)
	case 'H', 'f': // CUP, HVP
		t.address(p.Get(1, 1)-1, n-1)
	case 'd': // VPA
		y := n - 1
		if t.margins.origin {
			y = t.margins.top + min(y, t.margins.bottom-t.margins.top)
		}
		t.moveTo(t.cx, y)
	case 'r': // DECSTBM
		t.setMarginPair(p, false)
	case 'J': // ED
		t.eraseDisplay(p.Get(0, 0))
	case 'K': // EL
		t.eraseLine(p.Get(0, 0))
	case 'X': // ECH
		t.pending = false
		t.eraseRange(t.cy, t.cx, t.cx+min(n, t.printRight()+1-t.cx))
	case 'P': // DCH
		t.editChars(t.cy, n, false)
	case '@': // ICH
		t.editChars(t.cy, n, true)
	case 'L': // IL
		t.editLines(n, true)
	case 'M': // DL
		t.editLines(n, false)
	case 'S': // SU
		t.scrollUpRegion(n)
	case 'T': // SD
		m := t.margins
		t.shiftRegion(m.top, m.bottom, -min(n, m.bottom-m.top+1))
	case 'm':
		t.sgr(p)
	case 's': // SCOSC (DECSLRM when DECLRMM is enabled)
		if t.margins.horizontal {
			t.setMarginPair(p, true)
		} else if p.Len() == 0 || p.Len() == 1 && p.Get(0, 0) == 0 {
			t.scoX, t.scoY = t.cx, t.cy
		}
	case 'u': // SCORC
		if p.Len() == 0 || p.Len() == 1 && p.Get(0, 0) == 0 {
			t.moveTo(t.scoX, t.scoY)
		}
	case 'n': // DSR
		switch p.Get(0, 0) {
		case 5:
			t.sendReply([]byte("\x1b[0n"))
		case 6: // CPR
			x, y := t.cx, t.cy
			if t.margins.origin {
				x -= t.margins.left
				y -= t.margins.top
			}
			b := append(t.buf[:0], "\x1b["...)
			b = strconv.AppendInt(b, int64(y+1), 10)
			b = append(b, ';')
			b = strconv.AppendInt(b, int64(x+1), 10)
			b = append(b, 'R')
			t.buf = b
			t.sendReply(b)
		}
	case 'c': // DA1
		if p.Get(0, 0) == 0 {
			t.sendReply([]byte(da1Reply))
		}
	}
	// SM/RM ('h'/'l') without '?' set ANSI modes M1 does not have.
}

// moveTo puts the cursor at (x, y), clamped to the screen, and cancels a
// pending wrap.
func (t *Terminal) moveTo(x, y int) {
	t.cx = min(max(x, 0), t.cols-1)
	t.cy = min(max(y, 0), t.rows-1)
	t.pending = false
}

// setModes handles DECSET (on) and DECRST.
func (t *Terminal) setModes(p *Params, on bool) {
	for i := range p.Len() {
		switch mode := p.Sub(i)[0]; mode {
		case 47, 1047, 1049:
			t.setAlternate(mode, on)
		case 1048:
			if on {
				t.saved = t.captureCursor()
			} else {
				t.restoreCursor(t.saved)
			}
		case 1:
			t.modes.AppCursor = on
		case 6:
			t.margins.origin = on
			t.address(0, 0)
		case 7:
			t.modes.AutoWrap = on
		case 12:
			t.setCursorBlink(on)
		case 25:
			t.modes.ShowCursor = on
		case 69:
			t.margins.horizontal = on
			if !on {
				t.margins.left, t.margins.right = 0, t.cols-1
			}
		case 2004:
			t.modes.BracketedPaste = on
		}
	}
}

// editX is the column ED and EL erase from: as in xterm.js, a pending
// wrap counts as being past the last column.
func (t *Terminal) editX() int {
	if t.pending {
		return t.cols
	}
	return t.cx
}

// unwrapAbove records that active row y no longer continues the line
// above it, which may be in the scrollback.
func (t *Terminal) unwrapAbove(y int) {
	if i := t.s.sbLen + y - 1; i >= 0 {
		t.s.at(i).Wrapped = false
	}
}

// clearRow erases all of active row y.
func (t *Terminal) clearRow(y int) {
	l := t.s.Line(y)
	l.clear(t.cols)
	if e := t.eraseCell(); e != BlankCell {
		for i := range l.Cells {
			l.Cells[i] = e
		}
	}
	t.markRow(y)
}

// eraseDisplay is ED: 0 from the cursor to the end, 1 from the start to
// the cursor, 2 everything, 3 the scrollback.
func (t *Terminal) eraseDisplay(mode int) {
	x := t.editX()
	switch mode {
	case 0:
		t.eraseRange(t.cy, x, t.cols)
		if x == 0 {
			t.unwrapAbove(t.cy)
		}
		if t.cy < t.rows-1 {
			t.s.Line(t.cy).Wrapped = false
		}
		for y := t.cy + 1; y < t.rows; y++ {
			t.clearRow(y)
		}
	case 1:
		for y := range t.cy {
			t.clearRow(y)
		}
		t.unwrapAbove(0)
		t.eraseRange(t.cy, 0, x+1)
		if x+1 >= t.cols {
			t.s.Line(t.cy).Wrapped = false
		}
	case 2:
		for y := range t.rows {
			t.clearRow(y)
		}
		t.unwrapAbove(0)
		t.s.styles.resetBackoff()
		t.markAll()
	case 3:
		t.s.ClearScrollback()
		t.markAll()
	}
}

// eraseLine is EL: 0 from the cursor to the end of the line, 1 from its
// start to the cursor, 2 the whole line.
func (t *Terminal) eraseLine(mode int) {
	x := t.editX()
	switch mode {
	case 0:
		t.eraseRange(t.cy, x, t.cols)
		if x == 0 {
			t.unwrapAbove(t.cy)
		}
	case 1:
		t.eraseRange(t.cy, 0, x+1)
	case 2:
		t.eraseRange(t.cy, 0, t.cols)
		t.unwrapAbove(t.cy)
	}
}

// editChars implements ICH/DCH in row y, from the cursor column to the
// right margin. DECIC/DECDC call it once per row in the region.
func (t *Terminal) editChars(y, n int, insert bool) {
	t.pending = false
	x, end := t.cx, t.printRight()+1
	n = min(n, end-x)
	l := t.s.Line(y)
	t.splitWide(l, x, end)
	if insert {
		t.splitWide(l, x, x)
		l.moveCombining(x, end, n)
		copy(l.Cells[x+n:end], l.Cells[x:end-n])
		t.fillErase(l.Cells[x : x+n])
		fixWideAt(l, end-1)
	} else {
		t.splitWide(l, x, x+n)
		l.clearCombining(x, x+n)
		l.moveCombining(x+n, end, -n)
		copy(l.Cells[x:end-n], l.Cells[x+n:end])
		t.fillErase(l.Cells[end-n : end])
	}
	t.markRow(y)
}

// fillRowsErase fills active rows y0 through y1-1, freshly blanked by a
// scroll, with the erase cell when it is not the default blank.
func (t *Terminal) fillRowsErase(y0, y1 int) {
	e := t.eraseCell()
	if e == BlankCell {
		return
	}
	for y := y0; y < y1; y++ {
		cells := t.s.Line(y).Cells
		for i := range cells {
			cells[i] = e
		}
	}
}

func (t *Terminal) editLines(n int, insert bool) {
	if !t.withinMargins() {
		return
	}
	n = min(n, t.margins.bottom-t.cy+1)
	if insert {
		n = -n
	}
	t.shiftRegion(t.cy, t.margins.bottom, n)
	t.cx, t.pending = t.margins.left, false
}

// scrollUpRegion is SU: the screen scrolls up n lines. As in xterm.js,
// the lines scrolled off are discarded, not kept in the scrollback.
func (t *Terminal) scrollUpRegion(n int) {
	m := t.margins
	if m.top != 0 || m.bottom != t.rows-1 || m.left != 0 || m.right != t.cols-1 {
		t.shiftRegion(m.top, m.bottom, min(n, m.bottom-m.top+1))
		return
	}
	n = min(n, t.rows)
	t.s.shiftRows(0, t.rows-1, n)
	t.fillRowsErase(t.rows-n, t.rows)
	if t.s.offset > 0 {
		t.markRows(0, t.rows-1)
		return
	}
	if t.scrolled += n; t.scrolled >= t.rows {
		t.markAll()
		return
	}
	copy(t.dirty, t.dirty[n:])
	for y := t.rows - n; y < t.rows; y++ {
		t.dirty[y] = true
	}
}

// sgr is SGR: it sets the pen's colors and attributes.
func (t *Terminal) sgr(p *Params) {
	st := t.pen
	if p.Len() == 0 {
		st = Style{}
	}
	for i := 0; i < p.Len(); i++ {
		sub := p.Sub(i)
		switch v := sub[0]; v {
		case 0:
			st = Style{}
		case 1:
			st.Attr |= AttrBold
		case 2:
			st.Attr |= AttrFaint
		case 3:
			st.Attr |= AttrItalic
		case 4:
			if len(sub) > 1 && sub[1] == 0 { // 4:0 is "no underline"
				st.Attr &^= AttrUnderline
			} else {
				st.Attr |= AttrUnderline
			}
		case 5:
			st.Attr |= AttrBlink
		case 7:
			st.Attr |= AttrInverse
		case 8:
			st.Attr |= AttrInvisible
		case 9:
			st.Attr |= AttrStrike
		case 21: // double underline, drawn single in M1
			st.Attr |= AttrUnderline
		case 22:
			st.Attr &^= AttrBold | AttrFaint
		case 23:
			st.Attr &^= AttrItalic
		case 24:
			st.Attr &^= AttrUnderline
		case 25:
			st.Attr &^= AttrBlink
		case 27:
			st.Attr &^= AttrInverse
		case 28:
			st.Attr &^= AttrInvisible
		case 29:
			st.Attr &^= AttrStrike
		case 39:
			st.Fg = ColorDefault
		case 49:
			st.Bg = ColorDefault
		case 38, 48, 58:
			c, used, ok := extendedColor(p, i)
			i += used
			switch {
			case !ok:
			case v == 38:
				st.Fg = c
			case v == 48:
				st.Bg = c
			}
			// 58 (underline color) is parsed so its arguments are not
			// taken as attributes; it is drawn from M3.
		default:
			switch {
			case v >= 30 && v <= 37:
				st.Fg = IndexedColor(uint8(v - 30))
			case v >= 40 && v <= 47:
				st.Bg = IndexedColor(uint8(v - 40))
			case v >= 90 && v <= 97:
				st.Fg = IndexedColor(uint8(v - 90 + 8))
			case v >= 100 && v <= 107:
				st.Bg = IndexedColor(uint8(v - 100 + 8))
			}
		}
	}
	t.setPen(st)
}

// extendedColor parses the color of SGR 38, 48 or 58 at parameter i,
// given either as sub-parameters (38:5:n, 38:2:r:g:b, 38:2:cs:r:g:b) or
// as the following parameters (38;5;n, 38;2;r;g;b). used is how many
// following parameters it consumed; ok is false for a malformed or out
// of range color.
//
// As in xterm.js, missing values count as 0 (38;5 is color 0, 38;2;1;2
// is 1,2,0), values above 255 wrap modulo 256 (38;5;300 is color 44),
// and an unknown kind in the ';' form skips the kind and the next four
// parameters (38;3;1;2;3;4;5 leaves 5), or the next five for kind 0.
// Unlike xterm.js, 38:2:r:g:b (exactly three values) is read as r:g:b
// rather than as color space r with blue missing; see
// testdata/replay/DIFFERENCES.md.
func extendedColor(p *Params, i int) (c Color, used int, ok bool) {
	var a [4]int // the kind and its values; missing values stay 0
	if sub := p.Sub(i); len(sub) > 1 {
		a[0] = sub[1]
		vals := sub[2:]
		if a[0] == 2 && len(sub) != 5 && len(vals) > 0 {
			// 38:2:cs:r:g:b; the color space id is ignored.
			vals = vals[1:]
		}
		copy(a[1:], vals)
	} else {
		if i+1 >= p.Len() {
			return 0, 0, false
		}
		var want int
		switch a[0] = p.Sub(i + 1)[0]; a[0] {
		case 5:
			want = 2
		case 2:
			want = 4
		case 0:
			return 0, min(6, p.Len()-1-i), false
		default:
			return 0, min(5, p.Len()-1-i), false
		}
		used = min(want, p.Len()-1-i)
		for j := 2; j <= used; j++ {
			a[j-1] = p.Sub(i + j)[0]
		}
	}
	// Parameters are never negative; larger values wrap.
	switch a[0] {
	case 5:
		return IndexedColor(uint8(a[1])), used, true
	case 2:
		return RGBColor(uint8(a[1]), uint8(a[2]), uint8(a[3])), used, true
	}
	return 0, used, false
}
