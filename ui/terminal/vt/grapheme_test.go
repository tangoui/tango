package vt

import "testing"

func TestGraphemeStreamingColumns(t *testing.T) {
	for _, tc := range []struct {
		text  string
		width int
	}{{"é", 1}, {"👨‍👩‍👧", 2}, {"👍🏽", 2}, {"❤️", 2}, {"🇨🇳", 2}, {"각", 2}, {"कि", 1}, {"क्ष", 1}} {
		for _, chunk := range []int{1, 3, 64} {
			term := New(Options{Cols: 20, Rows: 2})
			b := []byte(tc.text + "X")
			for len(b) > 0 {
				n := min(len(b), chunk)
				term.Write(b[:n])
				b = b[n:]
			}
			l := term.Screen().Line(0)
			if string(l.Cells[0].Rune)+string(l.Combining(0)) != tc.text || int(l.Cells[0].Width) != tc.width || l.Cells[tc.width].Rune != 'X' {
				t.Errorf("%q chunk %d: first cells = %+v, combining %q", tc.text, chunk, l.Cells[:4], string(l.Combining(0)))
			}
		}
	}
}

func TestGraphemeRightMarginAndEdits(t *testing.T) {
	term := New(Options{Cols: 3, Rows: 3})
	term.Write([]byte("ab❤"))
	term.Write([]byte("\ufe0fX"))
	s := term.Screen()
	if s.Line(0).Cells[2].Rune != 0 || s.Line(1).Cells[0].Rune != '❤' || s.Line(1).Cells[0].Width != 2 || s.Line(1).Cells[2].Rune != 'X' {
		t.Fatal("VS16 did not move the widened cluster across the margin")
	}
	term.Write([]byte("\x1b[2;2H\x1b[P"))
	if base := s.Line(1).Cells[0]; base.Rune != 0 || base.Width != 1 || len(s.Line(1).Combining(0)) != 0 {
		t.Fatal("deleting the continuation left a broken cluster")
	}
	term.Resize(1, 3)
	term.Write([]byte("\x1b[1;1H❤\ufe0fZ"))
	if x, y, _ := term.Cursor(); x != 0 || y != 1 {
		t.Fatalf("one-column cursor after attempted widen = %d,%d", x, y)
	}
}

func TestSnapshotChangedGrapheme(t *testing.T) {
	term := New(Options{Cols: 10, Rows: 3})
	term.Write([]byte("👍"))
	before := term.Snapshot()
	term.Write([]byte("🏽"))
	after := term.Snapshot()
	if len(before.ViewLine(0).Combining(0)) != 0 || string(after.ViewLine(0).Combining(0)) != "🏽" || before.Rows[0].Version == after.Rows[0].Version {
		t.Fatal("snapshot did not isolate the change to appended emoji modifier")
	}
}
