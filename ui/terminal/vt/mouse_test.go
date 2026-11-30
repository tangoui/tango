package vt

import (
	"testing"

	"github.com/tangoui/tango/ui/input"
)

func TestMouseModeFormatMatrix(t *testing.T) {
	event := MouseEvent{Action: MousePress, Button: input.ButtonLeft, Col: 1, Row: 2, PixelX: 18, PixelY: 30}
	for _, tc := range []struct {
		format MouseFormat
		want   string
	}{
		{MouseFormatX10, "\x1b[M !#"},
		{MouseFormatUTF8, "\x1b[M !#"},
		{MouseFormatSGR, "\x1b[<0;2;3M"},
		{MouseFormatURXVT, "\x1b[32;2;3M"},
		{MouseFormatSGRPixel, "\x1b[<0;19;31M"},
	} {
		if tc.format == MouseFormatX10 || tc.format == MouseFormatUTF8 {
			tc.want = "\x1b[M \"#"
		}
		b, ok := EncodeMouse(event, Modes{MouseTracking: MouseTrackingNormal, MouseFormat: tc.format})
		if !ok || string(b) != tc.want {
			t.Errorf("format %d gave %q, want %q", tc.format, b, tc.want)
		}
	}
	event.Action, event.Button = MouseRelease, input.ButtonRight
	if b, _ := EncodeMouse(event, Modes{MouseTracking: MouseTrackingNormal, MouseFormat: MouseFormatSGR}); string(b) != "\x1b[<2;2;3m" {
		t.Fatalf("release = %q", b)
	}
	if _, ok := EncodeMouse(event, Modes{MouseTracking: MouseTrackingX10}); ok {
		t.Fatal("X10 reported release")
	}
	event.Action = MouseMove
	for _, tc := range []struct {
		mode       MouseTracking
		down, want bool
	}{{MouseTrackingNormal, true, false}, {MouseTrackingButton, false, false}, {MouseTrackingButton, true, true}, {MouseTrackingAny, false, true}} {
		event.ButtonDown = tc.down
		if _, ok := EncodeMouse(event, Modes{MouseTracking: tc.mode}); ok != tc.want {
			t.Errorf("motion mode %d down %v = %v", tc.mode, tc.down, ok)
		}
	}
}

func TestMouseRangeAndArbitration(t *testing.T) {
	term := New(Options{Cols: 400, Rows: 10})
	term.Write([]byte("\x1b[?1000h\x1b[?1003h\x1b[?1000l\x1b[?1005h"))
	event := MouseEvent{Action: MousePress, Col: 299}
	b, ok := EncodeMouse(event, term.Modes())
	if !ok || string(b) != "\x1b[M Ō!" || term.Modes().MouseTracking != MouseTrackingAny {
		t.Fatalf("UTF-8 event/mode = %q %v %+v", b, ok, term.Modes())
	}
	term.Write([]byte("\x1b[?1005l"))
	if _, ok := EncodeMouse(event, term.Modes()); ok {
		t.Fatal("legacy encoding accepted a coordinate outside 223 columns")
	}
}

func TestPasteStripsEmbeddedTerminators(t *testing.T) {
	got := string(EncodePaste("a\x1b[20\x1b[201~1~b\nc", Modes{BracketedPaste: true}))
	if want := "\x1b[200~ab\rc\x1b[201~"; got != want {
		t.Fatalf("paste = %q, want %q", got, want)
	}
}
