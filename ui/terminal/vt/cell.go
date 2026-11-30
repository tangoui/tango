package vt

import "slices"

// Color is a foreground or background color. The high 8 bits hold the
// kind ([ColorKindDefault], [ColorIndexed] or [ColorRGB]); an indexed
// color keeps its palette index in the low 8 bits and an RGB color its
// 0xRRGGBB value in the low 24 bits. The zero Color is the default.
type Color uint32

// Color kinds, as returned by [Color.Kind].
const (
	ColorKindDefault = 0
	ColorIndexed     = 1
	ColorRGB         = 2
)

// ColorDefault is the terminal's default foreground or background.
const ColorDefault Color = 0

// IndexedColor returns palette color n (0–15 the ANSI colors, 16–255 the
// xterm 256-color cube and grays).
func IndexedColor(n uint8) Color { return Color(ColorIndexed<<24 | uint32(n)) }

// RGBColor returns a direct 24-bit color.
func RGBColor(r, g, b uint8) Color {
	return Color(ColorRGB<<24 | uint32(r)<<16 | uint32(g)<<8 | uint32(b))
}

// Kind returns the color's kind.
func (c Color) Kind() int { return int(c >> 24) }

// Index returns an indexed color's palette index.
func (c Color) Index() uint8 { return uint8(c) }

// RGB returns an RGB color's components.
func (c Color) RGB() (r, g, b uint8) { return uint8(c >> 16), uint8(c >> 8), uint8(c) }

// Attr is a set of character attributes.
type Attr uint16

// Character attributes.
const (
	AttrBold Attr = 1 << iota
	AttrFaint
	AttrItalic
	AttrUnderline
	AttrBlink
	AttrInverse
	AttrInvisible
	AttrStrike
)

// Style is how a cell is drawn. Cells refer to styles by their index in
// the screen's [StyleTable]; the zero Style (index 0) is the default.
type Style struct {
	Fg, Bg         Color
	Attr           Attr
	Underline      UnderlineStyle
	UnderlineColor Color
	LinkID         uint64
}

// UnderlineStyle selects the stroke of an SGR underline.
type UnderlineStyle uint8

const (
	UnderlineNone UnderlineStyle = iota
	UnderlineSingle
	UnderlineDouble
	UnderlineCurly
	UnderlineDotted
	UnderlineDashed
)

func (s *Style) setUnderline(underline UnderlineStyle) {
	s.Underline = underline
	if underline == UnderlineNone {
		s.Attr &^= AttrUnderline
	} else {
		s.Attr |= AttrUnderline
	}
}

// Cell is one character cell.
//
// The zero Cell is NOT a blank: Cell{} (Width 0) is the right half of a
// wide character. A blank cell is [BlankCell], Cell{Width: 1}; pad and
// erase with it (or with Cell{Style: s, Width: 1} for a styled blank).
//
// A wide character takes two cells: the left one holds the character with
// Width 2, the right one has Rune 0 and Width 0. For a grapheme with
// combining marks, Rune is the base character.
type Cell struct {
	Rune  rune   // 0 is a blank (drawn as a space)
	Style uint16 // index into the screen's StyleTable
	Width uint8  // 1 or 2; 0 for the right half of a wide character
}

// BlankCell is an empty cell in the default style. Note that the zero
// Cell is not blank; see [Cell].
var BlankCell = Cell{Width: 1}

// Line is one row of cells.
type Line struct {
	Cells   []Cell
	Wrapped bool // the line continues on the next row (soft wrap)
	Dirty   bool // changed since the flag was last cleared
	Size    RowSize

	extra *lineExtra
}

// Most rows have neither combining marks nor prompt starts.
type lineExtra struct {
	comb    []combMarks
	prompts []int
}

func (l *Line) ensureExtra() *lineExtra {
	if l.extra == nil {
		l.extra = &lineExtra{}
	}
	return l.extra
}

func (l *Line) combiningMarks() []combMarks {
	if l.extra == nil {
		return nil
	}
	return l.extra.comb
}

func (l *Line) appendCombining(m combMarks) {
	extra := l.ensureExtra()
	extra.comb = append(extra.comb, m)
}

// combMarks are the combining marks that follow the base character in
// column x.
type combMarks struct {
	x int
	r []rune
}

// maxCombining bounds the marks kept per cell; further marks are dropped
// so a stream of them cannot grow a line without limit.
const maxCombining = 16

// Combining returns the combining marks drawn on the character in column
// x, in the order they arrived, or nil if there are none. The slice is
// valid until the line next changes.
func (l *Line) Combining(x int) []rune {
	for _, m := range l.combiningMarks() {
		if m.x == x {
			return m.r
		}
	}
	return nil
}

// addCombining appends mark r to the character in column x.
func (l *Line) addCombining(x int, r rune) {
	extra := l.ensureExtra()
	marks := extra.comb
	i := 0
	for i < len(marks) && marks[i].x < x {
		i++
	}
	if i < len(marks) && marks[i].x == x {
		if len(marks[i].r) < maxCombining {
			marks[i].r = append(marks[i].r, r)
		}
		return
	}
	extra.comb = slices.Insert(marks, i, combMarks{x: x, r: []rune{r}})
}

// clearCombining drops the marks of columns x0 through x1-1.
func (l *Line) clearCombining(x0, x1 int) {
	marks := l.combiningMarks()
	if len(marks) == 0 {
		return
	}
	l.extra.comb = slices.DeleteFunc(marks, func(m combMarks) bool { return m.x >= x0 && m.x < x1 })
}

// shiftCombining moves the marks of columns x and beyond by d columns,
// dropping those that end up outside [0, cols).
func (l *Line) shiftCombining(x, d, cols int) {
	marks := l.combiningMarks()
	if len(marks) == 0 {
		return
	}
	for i := range marks {
		if marks[i].x >= x {
			marks[i].x += d
		}
	}
	l.extra.comb = slices.DeleteFunc(marks, func(m combMarks) bool { return m.x < 0 || m.x >= cols })
}

// moveCombining shifts marks in [first,end), leaving marks outside that
// region untouched. A right shift discards marks that cross end.
func (l *Line) moveCombining(first, end, distance int) {
	if distance > 0 {
		l.clearCombining(max(first, end-distance), end)
	}
	marks := l.combiningMarks()
	for i := range marks {
		m := &marks[i]
		if m.x >= first && m.x < end {
			m.x += distance
		}
	}
}

// resize sets the line's width to cols, truncating or padding with
// blanks. A wide character cut in half at the new edge becomes a blank.
func (l *Line) resize(cols int) {
	n := len(l.Cells)
	switch {
	case cols < n:
		l.Cells = l.Cells[:cols]
		if l.Cells[cols-1].Width == 2 {
			l.Cells[cols-1] = Cell{Style: l.Cells[cols-1].Style, Width: 1}
			l.clearCombining(cols-1, cols)
		}
		l.clearCombining(cols, n)
	case cols > n:
		l.Cells = slices.Grow(l.Cells, cols-n)[:cols]
		FillBlank(l.Cells[n:])
	}
}

// clear blanks l's cells (resizing them to cols, reusing the backing
// array when it is large enough) and resets its flags, marking it dirty.
func (l *Line) clear(cols int) {
	if cap(l.Cells) >= cols {
		l.Cells = l.Cells[:cols]
	} else {
		l.Cells = make([]Cell, cols)
	}
	FillBlank(l.Cells)
	if l.extra != nil {
		clear(l.extra.comb)
		l.extra.comb = l.extra.comb[:0]
		l.extra.prompts = l.extra.prompts[:0]
	}
	l.Wrapped = false
	l.Size = RowSingle
	l.Dirty = true
}

// FillBlank sets every cell of cells to [BlankCell].
func FillBlank(cells []Cell) {
	// Copy a doubling run instead of storing cell by cell.
	if len(cells) == 0 {
		return
	}
	cells[0] = BlankCell
	for n := 1; n < len(cells); n *= 2 {
		copy(cells[n:], cells[:n])
	}
}
