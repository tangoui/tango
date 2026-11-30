package vt

import "testing"

func TestReflowHistoryWithSavedCursor(t *testing.T) {
	term := New(Options{Cols: 10, Rows: 3, Scrollback: 10})
	term.Write([]byte("abcdefgh中ijk\r\nend\x1b[2;2H\x1b7\x1b[?1049h"))
	term.Resize(6, 3)
	term.Resize(14, 3)
	term.Write([]byte("\x1b[?1049l"))
	s := term.Screen()
	if got := marginRowText(s, 0); got != "abcdefgh中 ijk " {
		t.Fatalf("reflow lost the logical first line: %q", got)
	}
	if x, y, _ := term.Cursor(); x != 11 || y != 0 {
		t.Fatalf("restored alternate save = %d,%d, want 11,0", x, y)
	}
	term.Write([]byte("\x1b8"))
	if x, y, _ := term.Cursor(); x != 11 || y != 0 {
		t.Fatalf("restored DECSC = %d,%d, want 11,0", x, y)
	}
}

func TestReflowCursorAtNewRightEdge(t *testing.T) {
	term := New(Options{Cols: 10, Rows: 3})
	term.Write([]byte("abcde"))
	term.Resize(5, 3)
	term.Write([]byte("f"))
	if got := marginRowText(term.Screen(), 0); got != "abcde" {
		t.Fatalf("resize caused input to overwrite the previous line: %q", got)
	}
	if got := marginRowText(term.Screen(), 1); got != "f    " {
		t.Fatalf("next line = %q, want f followed by blanks", got)
	}
}

func TestReflowAlternateNoHistory(t *testing.T) {
	term := New(Options{Cols: 10, Rows: 3})
	term.Write([]byte("\x1b[?47habcdefghi"))
	term.Resize(5, 3)
	s := term.Screen()
	if s.ScrollbackLen() != 0 || marginRowText(s, 0) != "abcde" || s.Line(1).Cells[0].Rune != 0 {
		t.Fatal("alternate resize reflowed or retained discarded cells")
	}
	term.Write([]byte("\x1b[?47lmnopqrst"))
	term.Resize(4, 3)
	if got := marginRowText(term.Screen(), 1); got != "qrst" {
		t.Fatalf("primary screen did not reflow: %q", got)
	}
}

func TestReflowViewportAnchorAndTail(t *testing.T) {
	term := New(Options{Cols: 10, Rows: 3, Scrollback: 8})
	term.Write([]byte("one\r\nabcdefghij\r\nthree\r\nfour\r\nfive"))
	s := term.Screen()
	s.SetViewOffset(1)
	term.Resize(5, 3)
	line := s.ViewLine(0)
	if line.Cells[0].Rune != 'a' || s.ViewOffset() != 2 {
		t.Fatalf("viewport starts at %q, offset %d", line.Cells[0].Rune, s.ViewOffset())
	}
	if got := marginRowText(s, 2); got != "five " {
		t.Fatalf("live tail = %q", got)
	}
	term.Resize(1, 3)
	checkInvariants(t, term)
}
