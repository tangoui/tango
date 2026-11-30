package vt

type margins struct {
	left, right int
	top, bottom int
	horizontal  bool
	origin      bool
}

func (t *Terminal) resetMargins() {
	t.margins = margins{right: t.cols - 1, bottom: t.rows - 1}
}

func (t *Terminal) address(x, y int) {
	if t.margins.origin {
		m := t.margins
		x = m.left + min(x, m.right-m.left)
		y = m.top + min(y, m.bottom-m.top)
	}
	t.moveTo(x, y)
}

func (t *Terminal) relative(x, y int) {
	m := t.margins
	if t.cy >= m.top && t.cy <= m.bottom {
		y = min(max(y, m.top), m.bottom)
	}
	if t.cx >= m.left && t.cx <= m.right {
		x = min(max(x, m.left), m.right)
	}
	t.moveTo(x, y)
}

func (t *Terminal) setMarginPair(p *Params, horizontal bool) {
	extent := t.rows
	if horizontal {
		extent = t.cols
	}
	first, last := p.Get(0, 1)-1, p.Get(1, extent)-1
	if p.Len() > 2 || first >= last || last >= extent {
		return
	}
	if horizontal {
		t.margins.left, t.margins.right = first, last
	} else {
		t.margins.top, t.margins.bottom = first, last
	}
	t.address(0, 0)
}

func (t *Terminal) rowRight() int {
	if t.s.Line(t.cy).Size != RowSingle {
		return max(t.cols/2, 1) - 1
	}
	return t.cols - 1
}

func (t *Terminal) printRight() int {
	return t.lineRight(t.s.Line(t.cy))
}

func (t *Terminal) lineRight(l *Line) int {
	end := t.cols - 1
	if l.Size != RowSingle {
		end = max(t.cols/2, 1) - 1
	}
	if t.cx <= t.margins.right {
		return min(end, t.margins.right)
	}
	return end
}

func (t *Terminal) carriageColumn() int {
	if t.cx >= t.margins.left {
		return min(t.margins.left, t.rowRight())
	}
	return 0
}

func (t *Terminal) withinMargins() bool {
	m := t.margins
	return t.cy >= m.top && t.cy <= m.bottom && t.cx >= m.left && t.cx <= m.right
}

// shiftRegion moves the rectangle up n rows (down for negative n).
// A full-screen Index handles history through the ring-buffer path.
func (t *Terminal) shiftRegion(top, bottom, n int) {
	left, end := t.margins.left, t.margins.right+1
	if left == 0 && end == t.cols {
		t.s.shiftRows(top, bottom, n)
		if n > 0 {
			t.fillRowsErase(bottom-n+1, bottom+1)
		} else {
			t.fillRowsErase(top, top-n)
			t.s.Line(bottom).Wrapped = false
		}
	} else {
		t.shiftColumnsBetweenRows(top, bottom, n, left, end)
	}
	t.unwrapAbove(top)
	t.markRows(top, bottom)
}

func (t *Terminal) shiftColumnsBetweenRows(top, bottom, n, left, end int) {
	for y := top; y <= bottom; y++ {
		line := t.s.Line(y)
		t.splitWide(line, left, end)
		line.Wrapped = false
	}
	first, last, step := top, bottom, 1
	if n < 0 {
		first, last, step = bottom, top, -1
	}
	erase := t.eraseCell()
	for y := first; ; y += step {
		dst := t.s.Line(y)
		dst.clearCombining(left, end)
		if from := y + n; from >= top && from <= bottom {
			src := t.s.Line(from)
			copy(dst.Cells[left:end], src.Cells[left:end])
			for _, marks := range src.combiningMarks() {
				if marks.x >= left && marks.x < end {
					for _, r := range marks.r {
						dst.addCombining(marks.x, r)
					}
				}
			}
		} else {
			for x := left; x < end; x++ {
				dst.Cells[x] = erase
			}
		}
		dst.Dirty = true
		if y == last {
			break
		}
	}
}
