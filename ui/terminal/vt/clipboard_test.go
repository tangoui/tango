package vt

import (
	"slices"
	"strings"
	"testing"
)

func TestOSC52Protocol(t *testing.T) {
	var got []ClipboardRequest
	v := New(Options{Clipboard: func(r ClipboardRequest) { got = append(got, r) }})
	v.Write([]byte("\x1b]52;c;5L2g5aW9\x07\x1b]52;;?\x1b\\\x1b]52;c;\x07"))
	v.Write([]byte("\x1b]52;c;!!!!\x07\x1b]52;c;/w==\x07\x1b]52;p;?\x07"))
	v.Write([]byte("\x1b]52;c;" + strings.Repeat("A", 1<<20) + "\x07"))
	want := []ClipboardRequest{{Selection: "c", Text: "你好"}, {Selection: "c", Read: true}, {Selection: "c"}}
	if !slices.Equal(got, want) {
		t.Fatalf("requests = %+v, want %+v", got, want)
	}
	if got := string(EncodeClipboardReply("c", "你好")); got != "\x1b]52;c;5L2g5aW9\x1b\\" {
		t.Fatalf("reply = %q", got)
	}
	if EncodeClipboardReply("c;\x1b", "s") != nil || EncodeClipboardReply("c", strings.Repeat("x", 1<<20)) != nil {
		t.Fatal("accepted unsafe reply")
	}
}
