package vt

import "testing"

func TestAlternateScreenModes(t *testing.T) {
	term := New(Options{Cols: 5, Rows: 2, Scrollback: 4})
	term.Write([]byte("one\r\ntwo\r\nthree"))
	main := term.Screen()
	main.SetViewOffset(1)
	term.Write([]byte("\x1b[?47hA\r\nB\r\nC"))
	alt := term.Screen()
	if alt == main || alt.ScrollbackLen() != 0 || alt.Line(0).Cells[0].Rune != 'B' {
		t.Fatal("mode 47 did not switch to a separate screen without history")
	}
	term.Write([]byte("\x1b[?47l"))
	if term.Screen() != main || main.ViewOffset() != 1 || main.ScrollbackLen() != 1 {
		t.Fatal("mode 47 did not restore the original screen and viewport")
	}
	term.Write([]byte("\x1b[?1047h"))
	if term.Screen() != alt || alt.Line(0).Cells[0].Rune != 'B' {
		t.Fatal("mode 1047 did not preserve the retained alternate contents on entry")
	}
	term.Write([]byte("\x1b[?1047l\x1b[?47h"))
	if alt.Line(0).Cells[0].Rune != 0 {
		t.Fatal("mode 1047 reset did not clear the alternate contents")
	}
	term.Write([]byte("\x1b[?1049l"))
	if term.Screen() != main {
		t.Fatal("mode 1049 reset did not leave the alternate screen")
	}
}

func TestAlternateRSTAndSnapshot(t *testing.T) {
	term := New(Options{Cols: 5, Rows: 2})
	term.Write([]byte("a\xcc\x81"))
	before := term.Snapshot()
	term.Write([]byte("\xcc\x88"))
	combined := term.Snapshot()
	if got := string(combined.ViewLine(0).Combining(0)); got != "\u0301\u0308" {
		t.Fatalf("snapshot lost appended combining mark: %q", got)
	}
	term.Write([]byte("\x1b[?1049h\x1b[31mred"))
	alt := term.Snapshot()
	if alt.Rows[0].ID == before.Rows[0].ID || alt.ViewLine(0).Cells[0].Rune != 'r' {
		t.Fatal("alternate snapshot reused the main screen's row")
	}
	term.Write([]byte("\x1bc"))
	reset := term.Snapshot()
	if reset.ViewLine(0).Cells[0].Rune != 0 || string(before.ViewLine(0).Combining(0)) != "\u0301" || alt.ViewLine(0).Cells[0].Rune != 'r' {
		t.Fatal("RIS from alternate failed to reset the live screen or corrupted an earlier snapshot")
	}
}

func TestCursorSaveRestorePerBuffer(t *testing.T) {
	term := New(Options{Cols: 8, Rows: 4})
	term.Write([]byte("\x1b[31m\x1b[2;3H\x1b7\x1b[3;4H\x1b[?1049h"))
	term.Write([]byte("\x1b[32m\x1b[2;2H\x1b[?1048h\x1b[1;1H\x1b[?1048lA"))
	if c := term.Screen().Line(1).Cells[1]; c.Rune != 'A' || term.Screen().Styles().Get(c.Style).Fg != IndexedColor(2) {
		t.Fatal("mode 1048 did not restore the alternate cursor and pen")
	}
	term.Write([]byte("\x1b[s\x1b[1;1H\x1b[uB"))
	if term.Screen().Line(1).Cells[2].Rune != 'B' {
		t.Fatal("SCO save and restore did not return to the saved position")
	}
	term.Write([]byte("\x1b[?1049h\x1b[?1049lC\x1b8D"))
	screen := term.Screen()
	for _, c := range []Cell{screen.Line(2).Cells[3], screen.Line(1).Cells[2]} {
		if screen.Styles().Get(c.Style).Fg != IndexedColor(1) {
			t.Fatal("restore did not recover the main screen's red pen")
		}
	}
	if screen.Line(2).Cells[3].Rune != 'C' || screen.Line(1).Cells[2].Rune != 'D' {
		t.Fatal("1049 and DECSC did not preserve separate main screen save points")
	}
}

func TestCursorStyleModes(t *testing.T) {
	term := New(Options{Cols: 8, Rows: 3})
	term.Write([]byte("\x1b[6 q\x1b[?12h"))
	if got := term.Snapshot().CursorStyle; got != CursorBlinkBar {
		t.Fatalf("mode 12 set gives %v, want blinking bar", got)
	}
	term.Write([]byte("\x1b[?12l\x1b[?25l"))
	snap := term.Snapshot()
	if snap.CursorStyle != CursorSteadyBar || snap.CursorVisible {
		t.Fatalf("mode 12/25 reset gives style=%v visible=%v", snap.CursorStyle, snap.CursorVisible)
	}
}
