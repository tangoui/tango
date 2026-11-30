package vt

import "testing"

func TestOSCColors(t *testing.T) {
	var reply string
	v := New(Options{Cols: 12, Rows: 2, Reply: func(b []byte) { reply += string(b) }})
	v.Write([]byte("\x1b]4;200;#f80;1;rgb:f/0/8;200;?\x07\x1b]10;#123456;#000;#fff\x07\x1b]10;?;?;?\x1b\\"))
	c := v.ColorOverrides()
	if c.Palette[200] != RGBColor(240, 128, 0) || c.Palette[1] != RGBColor(255, 0, 136) ||
		c.Foreground != RGBColor(18, 52, 86) || c.Background != RGBColor(0, 0, 0) || c.Cursor != RGBColor(240, 240, 240) {
		t.Fatalf("colors %+v", c)
	}
	const want = "\x1b]4;200;rgb:f0f0/8080/0000\x1b\\\x1b]10;rgb:1212/3434/5656\x1b\\" +
		"\x1b]11;rgb:0000/0000/0000\x1b\\\x1b]12;rgb:f0f0/f0f0/f0f0\x1b\\"
	if reply != want {
		t.Fatalf("reply = %q", reply)
	}
	v.Write([]byte("\x1b]104;200\x07\x1b]110\x07\x1b]111\x07\x1b]112\x07"))
	c = v.ColorOverrides()
	if c.Palette[200] != 0 || c.Palette[1] == 0 || c.Foreground != 0 || c.Background != 0 || c.Cursor != 0 {
		t.Fatal("color resets did not affect the selected slots")
	}
}

func TestExtendedUnderline(t *testing.T) {
	v := New(Options{Cols: 12, Rows: 2})
	v.Write([]byte("\x1b[4:3;58:2::1:2:3mA\x1b[4:4;59mB\x1b[4:5;58;5;200mC\x1b[21mD\x1b[24mE\x1b[mF"))
	want := []struct {
		style UnderlineStyle
		color Color
	}{
		{UnderlineCurly, RGBColor(1, 2, 3)}, {UnderlineDotted, 0}, {UnderlineDashed, IndexedColor(200)},
		{UnderlineDouble, IndexedColor(200)}, {UnderlineNone, IndexedColor(200)}, {UnderlineNone, 0},
	}
	for i, w := range want {
		st := v.Screen().Styles().Get(v.Screen().Line(0).Cells[i].Style)
		if st.Underline != w.style || st.UnderlineColor != w.color || (st.Attr&AttrUnderline != 0) != (w.style != 0) {
			t.Fatalf("column %d style %+v, expected %+v", i, st, w)
		}
	}
}

func TestXTermVersionAndTermcap(t *testing.T) {
	var reply string
	v := New(Options{Reply: func(b []byte) { reply += string(b) }})
	v.Write([]byte("\x1b[>q\x1bP+q436f;524742;7a7a\x1b\\\x1bP+qGG\x1b\\\x1bP$qfoo\x1b\\"))
	const wanted = "\x1bP>|Tango\x1b\\\x1bP1+r436f=323536\x1b\\\x1bP1+r524742\x1b\\\x1bP0+r7a7a\x1b\\"
	if reply != wanted {
		t.Fatalf("replies %q", reply)
	}
}
