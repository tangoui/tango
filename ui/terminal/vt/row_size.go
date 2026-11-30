package vt

// RowSize is the DEC line width and height requested by ESC # 3–6.
type RowSize uint8

const (
	RowSingle RowSize = iota
	RowDoubleWidth
	RowDoubleHeightTop
	RowDoubleHeightBottom
)

func (t *Terminal) setRowSize(final byte) {
	l := t.s.Line(t.cy)
	switch final {
	case '3':
		l.Size = RowDoubleHeightTop
	case '4':
		l.Size = RowDoubleHeightBottom
	case '5':
		l.Size = RowSingle
	case '6':
		l.Size = RowDoubleWidth
	case '8':
		t.alignmentPattern()
		return
	default:
		return
	}
	right := t.rowRight()
	t.cx = min(t.cx, right)
	t.pending = false
	t.eraseRange(t.cy, right+1, t.cols)
	t.markRow(t.cy)
}

func (t *Terminal) alignmentPattern() {
	for y := range t.rows {
		l := t.s.Line(y)
		l.clear(t.cols)
		for x := range l.Cells {
			l.Cells[x].Rune = 'E'
		}
	}
	t.address(0, 0)
	t.markAll()
}
