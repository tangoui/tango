package vt

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func marginRowText(s *Screen, y int) string {
	var b strings.Builder
	for _, c := range s.Line(y).Cells {
		if c.Rune == 0 {
			b.WriteByte(' ')
		} else {
			b.WriteRune(c.Rune)
		}
	}
	return b.String()
}

func borderedScreen() *Terminal {
	term := New(Options{Cols: 8, Rows: 5})
	term.Write([]byte("AaaaaaaB\r\nCccccccD\r\nEeeeeeeF\r\nGggggggH\r\nIiiiiiiJ"))
	term.Write([]byte("\x1b[2;4r\x1b[?69h\x1b[3;7s\x1b[?6h"))
	return term
}

func TestDECMarginsAndOrigin(t *testing.T) {
	term := borderedScreen()
	for _, item := range []struct {
		write string
		x, y  int
	}{
		{"\x1b[1;1H", 2, 1},
		{"\x1b[999;999H", 6, 3},
		{"\x1b[99A\x1b[99D", 2, 1},
		{"\x1b[4;2r\x1b[7;3s\x1b[1;1H", 2, 1},
		{"\x1b[?6l\x1b[5;8H", 7, 4},
		{"\x1bD", 7, 4},
	} {
		term.Write([]byte(item.write))
		x, y, _ := term.Cursor()
		if x != item.x || y != item.y {
			t.Fatalf("%q: cursor %d,%d, want %d,%d", item.write, x, y, item.x, item.y)
		}
	}
}

func TestRectangularScrollAndEdits(t *testing.T) {
	for _, tc := range []struct {
		name, seq string
		want      []string
	}{
		{"IND", "\x1b[3;1H\x1bD", []string{"CceeeeeD", "EegggggF", "Gg     H"}},
		{"RI", "\x1b[1;1H\x1bM", []string{"Cc     D", "EecccccF", "GgeeeeeH"}},
		{"SU", "\x1b[S", []string{"CceeeeeD", "EegggggF", "Gg     H"}},
		{"SD", "\x1b[T", []string{"Cc     D", "EecccccF", "GgeeeeeH"}},
		{"DL", "\x1b[2;2H\x1b[M", []string{"CccccccD", "EegggggF", "Gg     H"}},
		{"IL", "\x1b[2;2H\x1b[L", []string{"CccccccD", "Ee     F", "GgeeeeeH"}},
		{"DCH", "\x1b[2;2H\x1b[P", []string{"CccccccD", "Eeeeee F", "GggggggH"}},
		{"ICH", "\x1b[2;2H\x1b[@", []string{"CccccccD", "Eee eeeF", "GggggggH"}},
		{"ECH", "\x1b[2;2H\x1b[99X", []string{"CccccccD", "Eee    F", "GggggggH"}},
		{"DECIC", "\x1b[2;2H\x1b['}", []string{"Ccc cccD", "Eee eeeF", "Ggg gggH"}},
		{"DECDC", "\x1b[2;2H\x1b['~", []string{"Cccccc D", "Eeeeee F", "Gggggg H"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			term := borderedScreen()
			term.Write([]byte(tc.seq))
			s := term.Screen()
			for y, want := range tc.want {
				if got := marginRowText(s, y+1); got != want {
					t.Errorf("row %d = %q, want %q", y+1, got, want)
				}
			}
			if marginRowText(s, 0) != "AaaaaaaB" || marginRowText(s, 4) != "IiiiiiiJ" || s.ScrollbackLen() != 0 {
				t.Fatal("region scroll changed outside rows or scrollback")
			}
		})
	}
}

func TestMarginWideCellsAndDirty(t *testing.T) {
	term := borderedScreen()
	term.Write([]byte("\x1b[?6l\x1b[3;2H中\x1b[?6h"))
	term.TakeDirty()
	term.Write([]byte("\x1b[3;1H\x1bD"))
	n := term.TakeScroll()
	dirty, all := term.TakeDirty()
	if n != 0 || all || !slices.Equal(dirty, []int{1, 2, 3}) {
		t.Fatalf("rectangular scroll damage = %v, %v, shift %d", dirty, all, n)
	}
	if l := term.Screen().Line(2); l.Cells[1].Width != 1 || l.Cells[1].Rune != 0 {
		t.Fatal("scroll left one half of a wide character at the margin")
	}
}

func TestScrollbackAcrossRingGrowth(t *testing.T) {
	term := New(Options{Cols: 8, Rows: 3, Scrollback: 1050})
	for n := range 2000 {
		term.Write(fmt.Appendf(nil, "%04d\r\n", n))
	}
	s := term.Screen()
	if s.ScrollbackLen() != 1050 || s.Evicted() != 948 {
		t.Fatalf("history length = %d, evicted = %d", s.ScrollbackLen(), s.Evicted())
	}
	if s.BufferLine(0).Cells[0].Rune != '0' || s.BufferLine(0).Cells[3].Rune != '8' || marginRowText(s, 1) != "1999    " {
		t.Fatal("ring growth or wrap lost the first or last line")
	}
}
