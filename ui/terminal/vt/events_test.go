package vt

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestM3StringCompletion(t *testing.T) {
	v := New(Options{Cols: 20, Rows: 3})
	v.Write([]byte("\x1b]2;discard\x1b[0mok"))
	if v.Title() != "" || v.Screen().Line(0).Cells[0].Rune != 'o' {
		t.Fatalf("unterminated OSC dispatched or swallowed subsequent text: %q", v.Title())
	}
	v.Write([]byte("\x1b]2;valid\x1b"))
	if v.Title() != "" {
		t.Fatal("OSC dispatched before ST")
	}
	v.Write([]byte("\\"))
	if v.Title() != "valid" {
		t.Fatalf("title = %q", v.Title())
	}
	v.Write([]byte("\x1b]2;canceled\x18\x1b]2;" + strings.Repeat("x", 1<<20) + "\x07"))
	if v.Title() != "valid" {
		t.Fatalf("invalid sequence changed title to %q", v.Title())
	}
}

func TestTitleSafety(t *testing.T) {
	var replies []byte
	v := New(Options{Reply: func(b []byte) { replies = append(replies, b...) }})
	v.Write([]byte("\x1b]0;first\x07\x1b]2;" + strings.Repeat("中", 2000) + "\x07\x1b[21t"))
	if len(v.Title()) != 4095 || !utf8.ValidString(v.Title()) || len(replies) != 0 {
		t.Fatalf("title bytes=%d, valid=%v, replies=%q", len(v.Title()), utf8.ValidString(v.Title()), replies)
	}
}

func TestM3Events(t *testing.T) {
	var got []Event
	v := New(Options{Cols: 20, Rows: 3, OnEvent: func(e Event) { got = append(got, e) }})
	seq := "\x07\x1b]133;D;0\x07\x1b]133;A;cl=line\x1b\\\x1b]133;B\x07" +
		"\x1b]633;E;echo\\x3b\\x20hello\\\\world;nonce\x07\x1b]633;C\x07" +
		"\x1b]133;C\x07\x1b]133;D\x07\x1b[?1049h\x1b]133;A\x07\x1b]133;D;7\x07\x1b[?1049l" +
		"\x1b]7;file://dev/tmp/a%20b\x1b\\\x1b]7;file://user@dev/tmp/rejected\x07" +
		"\x1b]9;4;1;50\x07\x1b]9;notice\x07\x1b]777;notify;title;a;b\x1b\\"
	for i := range len(seq) {
		v.Write([]byte{seq[i]})
	}
	dir := Directory{URI: "file://dev/tmp/a%20b", Host: "dev", Path: "/tmp/a b"}
	want := []Event{
		{Kind: EventBell}, {Kind: EventCommandEnd, HasExitCode: true}, {Kind: EventPromptStart},
		{Kind: EventCommandInput}, {Kind: EventCommandLine, CommandLine: "echo; hello\\world"},
		{Kind: EventCommandStart}, {Kind: EventCommandStart}, {Kind: EventCommandEnd},
		{Kind: EventPromptStart}, {Kind: EventCommandEnd, ExitCode: 7, HasExitCode: true},
		{Kind: EventDirectory, Directory: dir}, {Kind: EventNotification, Body: "notice"},
		{Kind: EventNotification, Title: "title", Body: "a;b"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("events = %#v\nwant %#v", got, want)
	}
	if v.WorkingDirectory() != dir || len(v.PromptMarks()) != 1 {
		t.Fatalf("directory=%+v marks=%+v", v.WorkingDirectory(), v.PromptMarks())
	}
	v.Write([]byte("\x1b]633;P;Cwd=/tmp/a\\x3bb\x07\x1b]633;E;" + strings.Repeat("中", 2000) + "\x07"))
	if v.WorkingDirectory().Path != "/tmp/a;b" || len(got[len(got)-1].CommandLine) != 4095 {
		t.Fatalf("Cwd=%+v, command bytes=%d", v.WorkingDirectory(), len(got[len(got)-1].CommandLine))
	}
}

func TestPromptMarksFollowBuffer(t *testing.T) {
	v := New(Options{Cols: 8, Rows: 3, Scrollback: 2})
	v.Write([]byte("abcdef\x1b]133;A\x07XY\r\nnext\r\nlast"))
	v.Resize(4, 3)
	if got := v.PromptMarks(); !slices.Equal(got, []PromptMark{{Row: 1, Column: 2}}) {
		t.Fatalf("reflow marks=%v", got)
	}
	v.Write([]byte("\r\nmore\r\nmore\r\nmore"))
	if got := v.PromptMarks(); len(got) != 0 {
		t.Fatalf("evicted marks=%v", got)
	}

	v = New(Options{Cols: 8, Rows: 4, Scrollback: 2})
	v.Write([]byte("\x1b[2;2H\x1b]133;A\x07\x1b[2;2H\x1b[L"))
	if got := v.PromptMarks(); !slices.Equal(got, []PromptMark{{Row: 2, Column: 1}}) {
		t.Fatalf("inserted row marks=%v", got)
	}
	v.Write([]byte("\x1b[3;1H\x1b[M"))
	if got := v.PromptMarks(); len(got) != 0 {
		t.Fatalf("deleted row marks=%v", got)
	}
}
