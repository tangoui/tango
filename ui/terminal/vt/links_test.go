package vt

import "testing"

func TestOSC8LifetimeAndErase(t *testing.T) {
	term := New(Options{Cols: 10, Rows: 3})
	term.Write([]byte("\x1b]8;id=one;https://exa"))
	term.Write([]byte("mple.test/one\x1b\\A\x1b[0mB\x1b]8;;\x07C"))
	line, styles := term.Screen().Line(0), term.Screen().Styles()
	uri := func(x int) string { return term.LinkURL(styles.Get(line.Cells[x].Style).LinkID) }
	if a, b, c := uri(0), uri(1), uri(2); a != "https://example.test/one" || a != b || c != "" {
		t.Fatalf("links = %q, %q, %q", a, b, c)
	}
	term.Write([]byte("\x1b[1;1H\x1b[X"))
	if uri(0) != "" || uri(1) == "" {
		t.Fatal("erase changed the wrong link")
	}
}
