package vt

type charsetState struct {
	g      [4]byte
	gl, gr uint8
	single uint8
}

var decGraphics = [...]rune{
	'◆', '▒', '␉', '␌', '␍', '␊', '°', '±', '␤', '␋',
	'┘', '┐', '┌', '└', '┼', '⎺', '⎻', '─', '⎼', '⎽',
	'├', '┤', '┴', '┬', '│', '≤', '≥', 'π', '≠', '£', '·',
}

func (s *charsetState) mapGL(b byte) rune {
	g := s.gl
	if s.single != 0 {
		g, s.single = s.single, 0
	}
	switch s.g[g] {
	case 'A':
		if b == '#' {
			return '£'
		}
	case '0':
		if b == '_' {
			return ' '
		}
		if b >= '`' && b <= '~' {
			return decGraphics[b-'`']
		}
	}
	return rune(b)
}

func (s *charsetState) designate(inter, final byte) {
	switch final {
	case 'A', 'B', '0':
	default:
		return
	}
	switch inter {
	case '(':
		s.g[0] = final
	case ')', '-':
		s.g[1] = final
	case '*', '.':
		s.g[2] = final
	case '+', '/':
		s.g[3] = final
	}
}

func (t *Terminal) resizeTabs(cols int) {
	old := len(t.tabs)
	if cols < old {
		t.tabs = t.tabs[:cols]
		return
	}
	t.tabs = append(t.tabs, make([]bool, cols-old)...)
	for x := max(8, (old+7)/8*8); x < cols; x += 8 {
		t.tabs[x] = true
	}
}

func (t *Terminal) tab(n, direction int) {
	t.pending = false
	t.cx = min(t.cx, t.rowRight())
	edge := t.carriageColumn()
	if direction > 0 {
		edge = t.printRight()
	}
	for t.cx != edge {
		t.cx += direction
		if t.tabs[t.cx] {
			n--
			if n == 0 {
				return
			}
		}
	}
}
