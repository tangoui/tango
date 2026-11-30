package vt

import (
	"testing"

	"github.com/tangoui/tango/ui/input"
)

func TestDECModeRegistry(t *testing.T) {
	term := New(Options{Cols: 8, Rows: 2})
	term.Write([]byte("abc\x1b[1G\x1b[4hX\x1b[4lY\x1b[?1s\x1b[?1h\x1b[?1r"))
	if got := marginRowText(term.Screen(), 0); got != "XYbc    " || term.Modes().AppCursor {
		t.Fatalf("insert or mode restore went wrong: %q, modes=%+v", got, term.Modes())
	}
	term.Write([]byte("\x1b[?1;6;25h\x1b[20h\x1b[!p"))
	if term.Modes().AppCursor || !term.Modes().ShowCursor {
		t.Fatal("DECSTR did not reset the cursor modes")
	}
	term.Write([]byte("\r\nA\x1b[20h\nB"))
	if got := marginRowText(term.Screen(), 1); got != "B       " {
		t.Fatalf("LNM did not return to first column on LF: %q", got)
	}
}

func TestDECCOLM(t *testing.T) {
	term := New(Options{Cols: 80, Rows: 4})
	term.Write([]byte("text\x1b[?3h"))
	if cols, _ := term.Screen().Size(); cols != 80 {
		t.Fatalf("unpermitted request resized to %d", cols)
	}
	term.Write([]byte("\x1b[?40h\x1b[?3h"))
	if cols, _ := term.Screen().Size(); cols != 132 || term.Screen().Line(0).Cells[0].Rune != 0 {
		t.Fatal("DECCOLM did not resize to 132 columns and clear")
	}
	term.Write([]byte("keep\x1b[?95h\x1b[?3l"))
	if cols, _ := term.Screen().Size(); cols != 80 || term.Screen().Line(0).Cells[0].Rune != 'k' {
		t.Fatal("DECCOLM did not preserve text under DECNCSM")
	}
}

func TestCharsetsAndTabStops(t *testing.T) {
	term := New(Options{Cols: 20, Rows: 3})
	term.Write([]byte("\x1b(0lqk\x1b(B\x1b)A\x0e#\x0f\x1b*0\x1bNx\x1b+0\x1bOmX\tZ"))
	if got := marginRowText(term.Screen(), 0); got != "┌─┐£│└X Z           " {
		t.Fatalf("charset or default stop did not map: %q", got)
	}
	term.Write([]byte("\x1b[3g\x1b[2;6H\x1bH\x1b[2;1H\x1b[IZ\x1b[2ZQ"))
	if got := marginRowText(term.Screen(), 1); got != "Q    Z              " {
		t.Fatalf("custom forward or backwards stop did not map: %q", got)
	}
}

func TestApplicationKeypad(t *testing.T) {
	term := New(Options{Cols: 8, Rows: 2})
	key := input.KeyEvent{Key: input.KeyNumpadEnter, Down: true}
	term.Write([]byte("\x1b="))
	if got, ok := EncodeKey(key, term.Modes()); !ok || string(got) != "\x1bOM" {
		t.Fatalf("application keypad sent %q, %v", got, ok)
	}
	term.Write([]byte("\x1b>\x1b[?67h"))
	if got, _ := EncodeKey(key, term.Modes()); string(got) != "\r" {
		t.Fatalf("numeric keypad Enter sent %q", got)
	}
	if got, _ := EncodeKey(input.KeyEvent{Key: input.KeyBackspace, Down: true}, term.Modes()); string(got) != "\b" {
		t.Fatalf("backarrow mode sent %q", got)
	}
}

func TestDoubleSizedRows(t *testing.T) {
	term := New(Options{Cols: 8, Rows: 4})
	term.Write([]byte("\x1b#6abcde"))
	if got := marginRowText(term.Screen(), 0); got != "abcd    " {
		t.Fatalf("double-width row draws past its four-column edge: %q", got)
	}
	if got := marginRowText(term.Screen(), 1); got != "e       " {
		t.Fatalf("text did not wrap to the next row: %q", got)
	}
}
