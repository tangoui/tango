package vt

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDeviceReplies(t *testing.T) {
	var b bytes.Buffer
	term := New(Options{Cols: 8, Rows: 4, Reply: func(p []byte) { b.Write(p) }})
	term.Write([]byte("\x1b[c\x1b[>c\x1b[=c\x1b[5n\x1b[?15n\x1b[?6n\x1b[?1$p\x1b[?1h\x1b[?1$p\x1b[?999$p\x1b[4$p"))
	want := "\x1b[?1;2c\x1b[>0;276;0c\x1bP!|00000000\x1b\\\x1b[0n\x1b[?13n\x1b[?1;1R\x1b[?1;2$y\x1b[?1;1$y\x1b[?999;0$y\x1b[4;2$y"
	if got := b.String(); got != want {
		t.Fatalf("replies = %q, want %q", got, want)
	}
}

func TestQueryOriginAndPixels(t *testing.T) {
	var b bytes.Buffer
	term := New(Options{Cols: 8, Rows: 4, Reply: func(p []byte) { b.Write(p) }})
	term.Write([]byte("\x1b[2;4r\x1b[?69h\x1b[3;6s\x1b[?6h\x1b[2;4H!\x1b[?6n\x1b[18t"))
	if want := "\x1b[?2;4R\x1b[8;4;8t"; b.String() != want {
		t.Fatalf("origin and cells = %q, want %q", b.String(), want)
	}
}

func TestReplySafety(t *testing.T) {
	var b bytes.Buffer
	term := New(Options{Cols: 8, Rows: 4, Reply: func(p []byte) { b.Write(p) }})
	term.Write([]byte("\x1b]2;arbitrary title\x07\x1b[21t\x1b[>32c\x1b[=8c"))
	if b.Len() != 0 {
		t.Fatalf("unsupported requests produced %q", b.String())
	}
}

func TestTitleBoundAfterInvalidUTF8(t *testing.T) {
	term := New(Options{Cols: 8, Rows: 4})
	term.Write([]byte("\x1b]2;" + strings.Repeat("\xffx", 4096) + "\x07"))
	if title := term.Title(); len(title) > 4096 || !utf8.ValidString(title) {
		t.Fatalf("title is %d bytes, valid UTF-8 %v", len(title), utf8.ValidString(title))
	}
}
