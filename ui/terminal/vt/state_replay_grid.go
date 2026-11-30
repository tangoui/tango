package vt

import "unicode/utf8"

func (w *replayWriter) screen(s *Screen, omit int) {
	rows := s.sbLen + s.rows - omit
	w.geometry(s.cols, rows)
	w.count(s.scrollback)
	w.count(s.sbLen - omit)
	w.count(min(s.offset, s.sbLen-omit))
	w.number(s.dropped + uint64(omit))
	w.styles(s.styles.styles)
	w.count(s.styles.limit)
	w.flags(s.styles.backoff)
	w.count(s.styles.refused)
	w.count(s.styles.evicted)
	for i := 0; i < rows && !w.invalid; i++ {
		w.line(s.at(i + omit))
	}
}

func (r *replayReader) screen(cols, rows int, alternate bool) *Screen {
	s := &Screen{cols: cols, rows: rows}
	s.scrollback = r.count(replayMaxInt - rows)
	s.sbLen = r.count(min(s.scrollback, replayCells-rows))
	s.offset = r.count(s.sbLen)
	s.dropped = r.number()
	s.styles.styles = r.styles()
	s.styles.limit = r.count(maxStyles)
	s.styles.backoff = r.flags(1).has(0)
	s.styles.refused, s.styles.evicted = r.count(replayMaxInt), r.count(replayMaxInt)
	total := s.sbLen + rows
	r.geometry(cols, total)
	if r.invalid || total > len(r.buf)/4 || s.styles.limit < len(s.styles.styles) ||
		len(s.styles.styles) == 0 || s.styles.styles[0] != (Style{}) || alternate && s.scrollback != 0 {
		r.invalid = true
		return nil
	}
	s.styles.screen = s
	s.styles.index = make(map[Style]uint16, len(s.styles.styles))
	for i, style := range s.styles.styles {
		if _, exists := s.styles.index[style]; exists {
			r.invalid = true
			return nil
		}
		s.styles.index[style] = uint16(i)
	}
	s.ring = make([]Line, total, max(total, rows+min(s.scrollback, 1024)))
	for i := range s.ring {
		s.ring[i] = r.line(cols, len(s.styles.styles))
		if r.invalid {
			break
		}
	}
	return s
}

func (w *replayWriter) styles(styles []Style) {
	w.count(len(styles))
	for _, st := range styles {
		w.style(st)
	}
}

func (r *replayReader) styles() []Style {
	n := r.count(maxStyles)
	if n == 0 || n > len(r.buf)/15 {
		r.invalid = true
		return nil
	}
	styles := make([]Style, n)
	for i := range styles {
		styles[i] = r.style()
	}
	return styles
}

// A line keeps its attributes even when every cell is an implicit blank.
// Each run stores a shared style and cell width followed by its runes.
func (w *replayWriter) line(line *Line) {
	if len(w.buf) > replayBytes {
		w.invalid = true
		return
	}
	w.octets(byte(line.Size))
	w.flags(line.Wrapped)
	cells := line.Cells
	for len(cells) != 0 && cells[len(cells)-1] == BlankCell {
		cells = cells[:len(cells)-1]
	}
	w.count(len(cells))
	for i := 0; i < len(cells); {
		first := cells[i]
		end := i + 1
		for end < len(cells) && cells[end].Width == first.Width && cells[end].Style == first.Style {
			end++
		}
		w.count(end - i)
		w.count(int(first.Style))
		w.octets(first.Width)
		for _, c := range cells[i:end] {
			v := uint32(c.Rune)
			if v < 0x80 {
				w.octets(byte(v))
			} else {
				w.number(uint64(v))
			}
		}
		i = end
	}
	marks := line.combiningMarks()
	w.count(len(marks))
	for _, m := range marks {
		w.count(m.x)
		w.count(len(m.r))
		for _, ch := range m.r {
			w.number(uint64(uint32(ch)))
		}
	}
	prompts := line.promptColumns()
	w.count(len(prompts))
	for _, col := range prompts {
		w.count(col)
	}
}

func (r *replayReader) line(cols, styleCount int) Line {
	l := Line{Size: RowSize(r.octet(byte(RowDoubleHeightBottom))), Wrapped: r.flags(1).has(0), Dirty: true}
	n := r.count(cols)
	if r.invalid || n > len(r.buf) {
		r.invalid = true
		return l
	}
	l.Cells = make([]Cell, cols)
	for i := 0; i < n; {
		size := r.count(n - i)
		st := uint16(r.count(styleCount - 1))
		width := r.octet(2)
		if size == 0 || size > len(r.buf) || r.invalid {
			r.invalid = true
			return l
		}
		end := i + size
		for x := i; x < end; x++ {
			v := r.number()
			if v > uint64(^uint32(0)) {
				r.invalid = true
				return l
			}
			l.Cells[x] = Cell{Rune: rune(v), Style: st, Width: width}
		}
		i = end
	}
	for i := n; i < cols; i++ {
		l.Cells[i] = BlankCell
	}
	last := -1
	for range r.count(min(cols, len(r.buf))) {
		x := r.count(cols - 1)
		n := r.count(maxCombining)
		if x <= last || n == 0 || r.invalid {
			r.invalid = true
			return l
		}
		m := combMarks{x: x, r: make([]rune, n)}
		for i := range m.r {
			m.r[i] = rune(r.count(utf8.MaxRune))
		}
		l.appendCombining(m)
		last = x
	}
	last = -1
	for range r.count(min(cols, len(r.buf))) {
		x := r.count(cols - 1)
		if x <= last || r.invalid {
			r.invalid = true
			return l
		}
		l.ensureExtra().prompts = append(l.extra.prompts, x)
		last = x
	}
	return l
}

func (w *replayWriter) frozen(s *Snapshot) {
	w.geometry(s.Cols, s.Height)
	w.count(s.Cols)
	w.count(s.Height)
	w.count(s.Scrollback)
	w.count(s.ViewOffsetN)
	w.number(s.EvictedN)
	w.count(s.CursorX)
	w.count(s.CursorY)
	w.flags(s.CursorVisible)
	w.octets(byte(s.CursorStyle))
	w.modes(s.Modes)
	w.str(s.Title)
	w.colors(s.Colors)
	w.styles(s.StylesData)
	for y := range s.Rows {
		if w.invalid {
			return
		}
		w.number(s.Rows[y].ID)
		w.line(s.ViewLine(y))
	}
}

func (r *replayReader) frozen() *Snapshot {
	s := &Snapshot{Cols: r.count(replayCells), Height: r.count(replayCells)}
	r.geometry(s.Cols, s.Height)
	if r.invalid {
		return nil
	}
	s.Scrollback = r.count(replayMaxInt - s.Height)
	s.ViewOffsetN = r.count(s.Scrollback)
	s.EvictedN = r.number()
	s.CursorX, s.CursorY = r.count(s.Cols-1), r.count(s.Height-1)
	s.CursorVisible = r.flags(1).has(0)
	s.CursorStyle = CursorStyle(r.octet(byte(CursorSteadyBar)))
	s.Modes = r.modes()
	s.Title, s.Colors = r.text(maxTitle), r.colors()
	s.StylesData = r.styles()
	if r.invalid || s.Height > len(r.buf)/6 {
		r.invalid = true
		return nil
	}
	s.styles.styles = s.StylesData
	s.Rows = make([]SnapshotRow, s.Height)
	s.rowIndex = make(map[uint64]int, s.Height)
	for y := range s.Rows {
		id := r.number()
		line := r.line(s.Cols, len(s.StylesData))
		if r.invalid {
			return nil
		}
		s.Rows[y] = snapshotRow(&line, id)
		s.rowIndex[id] = y
	}
	return s
}
