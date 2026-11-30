package vt

import "sort"

type graphemeClass uint8

const (
	gbOther graphemeClass = iota
	gbCR
	gbLF
	gbControl
	gbExtend
	gbZWJ
	gbRegionalIndicator
	gbPrepend
	gbSpacingMark
	gbL
	gbV
	gbT
	gbLV
	gbLVT
)

type graphemeRange struct {
	lo, hi rune
	class  graphemeClass
}

func classOf(r rune) graphemeClass {
	if r < 0x7f {
		return gbOther // The parser already separated C0 controls.
	}
	if r >= 0xac00 && r <= 0xd7a3 {
		if (r-0xac00)%28 == 0 {
			return gbLV
		}
		return gbLVT
	}
	i := sort.Search(len(graphemeClasses), func(i int) bool { return graphemeClasses[i].hi >= r })
	if i < len(graphemeClasses) && r >= graphemeClasses[i].lo {
		return graphemeClasses[i].class
	}
	return gbOther
}

type graphemeState struct {
	prev                             graphemeClass
	riOdd, pictograph, pictographZWJ bool
	indic, indicLink                 bool
}

func (g graphemeState) joins(r rune, next graphemeClass, width int) bool {
	switch {
	case g.prev == gbL && (next == gbL || next == gbV || next == gbLV || next == gbLVT):
		return true
	case (g.prev == gbLV || g.prev == gbV) && (next == gbV || next == gbT):
		return true
	case (g.prev == gbLVT || g.prev == gbT) && next == gbT:
		return true
	case next == gbExtend || next == gbZWJ || next == gbSpacingMark || g.prev == gbPrepend:
		return true
	case g.indicLink && inTable(indicConsonant, r):
		return true
	case g.pictographZWJ && inTable(extendedPictographic, r):
		return true
	case next == gbRegionalIndicator && g.prev == gbRegionalIndicator && g.riOdd:
		return true
	default:
		// Preserve Tango's width-zero format control behavior.
		return width == 0
	}
}

func (g *graphemeState) accept(r rune, class graphemeClass) {
	g.riOdd = class == gbRegionalIndicator && !g.riOdd
	g.prev = class
	g.pictographZWJ = class == gbZWJ && g.pictograph
	g.pictograph = inTable(extendedPictographic, r) || class == gbExtend && g.pictograph
	switch {
	case inTable(indicConsonant, r):
		g.indic, g.indicLink = true, false
	case g.indic && inTable(indicLinker, r):
		g.indicLink = true
	case !inTable(indicExtend, r):
		g.indic, g.indicLink = false, false
	}
}

// appendGrapheme joins a rune to the last printed cell, expanding or
// moving the cell if its presentation requires a different width.
func (t *Terminal) appendGrapheme(r rune, class graphemeClass, width int) bool {
	if !t.joinable || !t.grapheme.joins(r, class, width) {
		return false
	}
	line := t.s.Line(t.cy)
	x := t.cx - 1
	if t.pending {
		x = t.cx
	}
	if x >= 0 && line.Cells[x].Width == 0 {
		x--
	}
	if x < 0 || line.Cells[x].Rune == 0 {
		return false
	}
	cell := line.Cells[x]
	newWidth := int(cell.Width)
	switch {
	case r == 0xfe0f && inTable(extendedPictographic, cell.Rune), r == 0x20e3, class == gbRegionalIndicator:
		newWidth = 2
	case r == 0xfe0e && inTable(extendedPictographic, cell.Rune):
		newWidth = 1
	}
	right := t.printRight()
	if newWidth == 2 && x == right {
		if !t.modes.AutoWrap || right == t.carriageColumn() {
			newWidth = 1
		} else {
			var marks [maxCombining]rune
			n := copy(marks[:], line.Combining(x))
			line.clearCombining(x, x+1)
			line.Cells[x] = Cell{Width: 1, Style: cell.Style}
			t.markRow(t.cy)
			t.wrap()
			line, x = t.s.Line(t.cy), t.cx
			right = t.printRight()
			if x == right {
				newWidth = 1
			}
			t.splitWide(line, x, x+newWidth)
			line.clearCombining(x, x+newWidth)
			for _, mark := range marks[:n] {
				line.addCombining(x, mark)
			}
		}
	}
	if newWidth != int(cell.Width) || line.Cells[x] != cell {
		line.Cells[x] = Cell{Rune: cell.Rune, Width: uint8(newWidth), Style: cell.Style}
		switch {
		case newWidth == 2:
			t.splitWide(line, x+2, x+2)
			line.clearCombining(x+1, x+2)
			line.Cells[x+1] = Cell{Style: cell.Style}
		case cell.Width == 2:
			line.Cells[x+1] = t.eraseCell()
		}
		t.pending = x+newWidth > right
		t.cx = min(x+newWidth, right)
	}
	line.addCombining(x, r)
	t.grapheme.accept(r, class)
	t.markRow(t.cy)
	return true
}
