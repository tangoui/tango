package vt

import (
	"testing"

	"github.com/tangoui/tango/ui/input"
)

func TestModifyOtherKeys(t *testing.T) {
	v := New(Options{})
	v.Write([]byte("\x1b[>4;2m"))
	enter := input.KeyEvent{Key: input.KeyEnter, Down: true, Mods: input.ModShift}
	b, _ := EncodeKey(enter, v.Modes())
	if string(b) != "\x1b[27;2;13~" {
		t.Fatalf("Shift+Enter = %q", b)
	}
	v.Write([]byte("\x1b[>4m"))
	b, _ = EncodeKey(enter, v.Modes())
	if string(b) != "\r" {
		t.Fatalf("reset Shift+Enter = %q", b)
	}
}

func TestKittyKeyboardState(t *testing.T) {
	var reply string
	v := New(Options{Cols: 12, Rows: 3, Reply: func(b []byte) { reply += string(b) }})
	v.Write([]byte("\x1b[?u\x1b[>1u\x1b[=6;2u\x1b[?u\x1b[?1049h\x1b[?u\x1b[>8u\x1b[?u\x1b[?1049l\x1b[?u\x1b[<u\x1b[?u"))
	if reply != "\x1b[?0u\x1b[?7u\x1b[?0u\x1b[?8u\x1b[?7u\x1b[?0u" {
		t.Fatalf("negotiation replies = %q", reply)
	}
	for i := 0; i < 40; i++ {
		v.Write([]byte("\x1b[>31u"))
	}
	v.Write([]byte("\x1b[<99u"))
	if v.Modes().KittyKeys != 0 {
		t.Fatal("stack did not reset when emptied")
	}
}

func TestKittyEncodingMatrix(t *testing.T) {
	for _, tc := range []struct {
		key          input.Key
		mods         input.Modifiers
		flags        KittyFlags
		down, repeat bool
		text, want   string
	}{
		{input.KeyEnter, 0, 1, true, false, "", "\r"},
		{input.KeyEnter, input.ModShift, 1, true, false, "", "\x1b[13;2u"},
		{input.KeyI, input.ModCtrl, 1, true, false, "", "\x1b[105;5u"},
		{input.KeyTab, 0, 1, true, false, "", "\t"},
		{input.KeyBracketLeft, input.ModCtrl, 1, true, false, "", "\x1b[91;5u"},
		{input.KeyEscape, 0, 1, true, false, "", "\x1b[27u"},
		{input.KeyUp, 0, 3, true, true, "", "\x1b[1;1:2A"},
		{input.KeyUp, 0, 3, false, false, "", "\x1b[1;1:3A"},
		{input.KeyEnter, 0, 3, false, false, "", ""},
		{input.KeyEnter, 0, 11, false, false, "", "\x1b[13;1:3u"},
		{input.KeyA, input.ModShift, 29, true, false, "A", "\x1b[97:65;2;65u"},
		{input.KeyNumpadEnter, 0, 1, true, false, "", "\x1b[57414u"},
		{input.KeyCtrlLeft, input.ModCtrl, 8, true, false, "", "\x1b[57442;5u"},
	} {
		got, ok := EncodeKeyWithText(input.KeyEvent{Key: tc.key, Mods: tc.mods, Down: tc.down, Repeat: tc.repeat}, tc.text, Modes{KittyKeys: tc.flags})
		if string(got) != tc.want || ok != (tc.want != "") {
			t.Errorf("key=%v mods=%v flags=%v: = %q/%v, want %q", tc.key, tc.mods, tc.flags, got, ok, tc.want)
		}
	}
}
