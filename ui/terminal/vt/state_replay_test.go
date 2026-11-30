package vt

import (
	"bytes"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func stateStream(t testing.TB, src *Terminal, options StateOptions) []byte {
	t.Helper()
	wire, err := src.AppendState([]byte("prefix"), options)
	if err != nil || !bytes.HasPrefix(wire, []byte("prefix")) {
		t.Fatalf("AppendState prefix or error: %v", err)
	}
	return wire[len("prefix"):]
}

func restoreState(t testing.TB, src *Terminal, options Options, wire []byte, chunk int) *Terminal {
	t.Helper()
	options.Cols, options.Rows = src.cols, src.rows
	completed := 0
	dst := NewReplayTarget(options, func(err error) {
		completed++
		if err != nil {
			t.Fatalf("replay rejected: %v", err)
		}
	})
	primary := dst.Screen()
	if chunk <= 0 {
		chunk = len(wire)
	}
	for offset := 0; offset < len(wire); offset += chunk {
		dst.Write(wire[offset:min(offset+chunk, len(wire))])
	}
	if completed != 1 || dst.primary != primary {
		t.Fatalf("replay completed %d times or replaced the original Screen pointer", completed)
	}
	return dst
}

func assertStateEqual(t testing.TB, want, got *Terminal) {
	t.Helper()
	assert := func(field string, a, b any) {
		t.Helper()
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s: want %#v, got %#v", field, a, b)
		}
	}
	assert("dimensions", [2]int{want.cols, want.rows}, [2]int{got.cols, got.rows})
	assert("active modes", want.modes, got.modes)
	assert("active screen matches mode", got.modes.AlternateScreen, got.s == got.alternate)
	assert("live and saved cursor", want.cursorOfScreen(), got.cursorOfScreen())
	assert("inactive and saved cursor", want.inactiveCursor, got.inactiveCursor)
	assert("1049 active", want.altSaved, got.altSaved)
	if want.altSaved {
		assert("1049 saved cursor", want.altSave, got.altSave)
	}
	assert("cursor style", want.cursorStyle, got.cursorStyle)
	assert("margins", want.margins, got.margins)
	assert("pen", want.pen, got.pen)
	assert("charset", want.charset, got.charset)
	assert("tab stops", want.tabs, got.tabs)
	assert("insert/newline/allow-columns/keep-columns/column/reverse-wrap",
		[6]bool{want.insertMode, want.newlineMode, want.allowColumns, want.keepColumns, want.columnMode, want.reverseWrap},
		[6]bool{got.insertMode, got.newlineMode, got.allowColumns, got.keepColumns, got.columnMode, got.reverseWrap})
	if !maps.Equal(want.savedModes, got.savedModes) {
		t.Errorf("saved DEC modes: want %v, got %v", want.savedModes, got.savedModes)
	}
	for i, a := range []kittyState{want.kittyPrimary, want.kittyAlternate} {
		b := []kittyState{got.kittyPrimary, got.kittyAlternate}[i]
		if a.active != b.active || !slices.Equal(a.stack[:a.depth], b.stack[:b.depth]) {
			t.Errorf("kitty buffer %d: want %+v, got %+v", i, a, b)
		}
	}
	assert("title", want.Title(), got.Title())
	assert("directory", want.WorkingDirectory(), got.WorkingDirectory())
	assert("OSC color overrides", want.colorOverrides, got.colorOverrides)
	assert("link active and next", [2]uint64{want.links.active, want.links.next}, [2]uint64{got.links.active, got.links.next})
	if !maps.Equal(want.links.byID, got.links.byID) || !maps.Equal(want.links.byKey, got.links.byKey) {
		t.Error("link registry differs")
	}
	assert("prompt marks", want.PromptMarks(), got.PromptMarks())
	assert("grapheme joinable", want.joinable, got.joinable)
	if want.joinable {
		assert("grapheme continuation", want.grapheme, got.grapheme)
	}
	assertScreenEqual(t, "primary", want.primary, got.primary)
	assertScreenEqual(t, "alternate", want.alternate, got.alternate)
	assertParserEqual(t, want.p, got.p)
	assertFrozenEqual(t, want.synchronized, got.synchronized)
	if t.Failed() {
		t.FailNow()
	}
}

func assertScreenEqual(t testing.TB, name string, want, got *Screen) {
	t.Helper()
	if want == nil || got == nil {
		if want != got {
			t.Errorf("%s screen presence differs", name)
		}
		return
	}
	if want.cols != got.cols || want.rows != got.rows || want.scrollback != got.scrollback ||
		want.sbLen != got.sbLen || want.offset != got.offset || want.dropped != got.dropped {
		t.Errorf("%s screen geometry, scrolling or eviction differs", name)
		return
	}
	a, b := &want.styles, &got.styles
	if !slices.Equal(a.styles, b.styles) || !maps.Equal(a.index, b.index) ||
		a.limit != b.limit || a.backoff != b.backoff || a.refused != b.refused || a.evicted != b.evicted {
		t.Errorf("%s style table or compaction policy differs", name)
	}
	for row := range want.sbLen + want.rows {
		assertReplayLine(t, name, row, want.at(row), got.at(row))
	}
}

func assertReplayLine(t testing.TB, name string, row int, a, b *Line) {
	t.Helper()
	if a.Wrapped != b.Wrapped || a.Size != b.Size ||
		!slices.Equal(a.promptColumns(), b.promptColumns()) {
		t.Errorf("%s row %d: wrapped, size or prompts differ", name, row)
	}
	if len(a.Cells) != len(b.Cells) {
		t.Errorf("%s row %d: cell count differs", name, row)
		return
	}
	for col, c := range a.Cells {
		if c != b.Cells[col] {
			t.Fatalf("%s row %d col %d: want %+v, got %+v", name, row, col, c, b.Cells[col])
		}
	}
	if !slices.EqualFunc(a.combiningMarks(), b.combiningMarks(), func(a, b combMarks) bool {
		return a.x == b.x && slices.Equal(a.r, b.r)
	}) {
		t.Errorf("%s row %d: combining marks differ", name, row)
	}
}

func assertParserEqual(t testing.TB, a, b *Parser) {
	t.Helper()
	if a.state != b.state || a.afterString != b.afterString || !bytes.Equal(a.utf[:a.nUTF], b.utf[:b.nUTF]) {
		t.Fatalf("parser position: want state=%d after=%d utf=%x, got state=%d after=%d utf=%x",
			a.state, a.afterString, a.utf[:a.nUTF], b.state, b.afterString, b.utf[:b.nUTF])
	}
	if a.state == sGround {
		return
	}
	if a.params.k != b.params.k || a.params.skip != b.params.skip || a.private != b.private ||
		a.final != b.final || a.tooLong != b.tooLong || !bytes.Equal(a.inter[:a.nInter], b.inter[:b.nInter]) ||
		!bytes.Equal(a.buf, b.buf) {
		t.Fatal("pending parser metadata differs")
	}
	for i := range a.params.k {
		if !slices.Equal(a.params.Sub(i), b.params.Sub(i)) {
			t.Fatalf("parser parameter %d: want %v, got %v", i, a.params.Sub(i), b.params.Sub(i))
		}
	}
}

func assertFrozenEqual(t testing.TB, a, b *Snapshot) {
	t.Helper()
	if a == nil || b == nil {
		if a != b {
			t.Error("frozen snapshot presence differs")
		}
		return
	}
	if a.Modes != b.Modes || a.Cols != b.Cols || a.Height != b.Height || a.ViewOffsetN != b.ViewOffsetN ||
		a.EvictedN != b.EvictedN || a.Scrollback != b.Scrollback || a.CursorX != b.CursorX ||
		a.CursorY != b.CursorY || a.CursorVisible != b.CursorVisible || a.CursorStyle != b.CursorStyle ||
		a.Title != b.Title || !reflect.DeepEqual(a.Colors, b.Colors) || !slices.Equal(a.StylesData, b.StylesData) {
		t.Error("frozen snapshot metadata differs")
	}
	if len(a.Rows) != len(b.Rows) {
		t.Fatal("frozen snapshot row count differs")
	}
	for row, line := range a.Rows {
		if line.ID != b.Rows[row].ID || line.Version != b.Rows[row].Version {
			t.Errorf("frozen row %d ID or version differs", row)
		}
		assertReplayLine(t, "frozen", row, a.ViewLine(row), b.ViewLine(row))
	}
}

func TestStateReplayRoundTrip(t *testing.T) {
	cases := []struct{ name, input, tail string }{
		{"blank", "", "after"},
		{"buffers and cursor saves", "main\x1b7\x1b[s\x1b[3;9H\x1b[?1049halt\x1b7\x1b[s", "\x1b8\x1b[u!\x1b[?1049l\x1b8\x1b[u!"},
		{"inactive alternate", "\x1b[?47halt\x1b7\x1b[?47lprimary", "\x1b[?47h\x1b8!"},
		{"margin and pending", "\x1b[2;5r\x1b[?69h\x1b[2;5s\x1b[?6h1234", "5\x1b[?6l"},
		{"column and saved modes", "\x1b[?40;95;3;45h\x1b[?1;3;45s\x1b[?1h", "\x1b[?1;3;45r"},
		{"charset and tabs", "\x1b[3g\x1b[1;4H\x1bH\x1b[1;1H\x1b(A\x1b)0\x1b*0\x1b+A\x1b~\x1b}\x1bn\x1bO", "#\tq\x0eqq\x0f#"},
		{"input modes", "\x1b[4;20h\x1b[?1;5;66;67;1003;1016;1004;1007;2004h\x1b[?7;8;25l\x1b[>4;2m\x1b[6 q", "\x1b[?1003;1016l"},
		{"kitty stacks", "\x1b[>1u\x1b[>7u\x1b[?1049h\x1b[>8u\x1b[>31u", "\x1b[<u\x1b[?1049l\x1b[<u"},
		{"row sizes", "\x1b#3top\r\n\x1b#4bottom\r\n\x1b#6wide", "\r\n\x1b#5single"},
		{"grapheme", "a\u0301界🇺", "🇸👩\u200d💻"},
		{"wrap and styled blank", "\x1b[31;48;2;1;2;3;4:5;58:2::4:5:6m12345678901234567890\x1b[3X", "xyz"},
		{"appearance and title", "\x1b]4;4;#123456\x07\x1b]10;#ff0000;#00ff00;#0000ff\x07\x1b]2;你好\x07", "\x1b]104;4\x07"},
		{"links and prompt history", "\x1b]7;file://host/tmp/a%20b\x07\x1b]133;A\x07\x1b]8;id=x;https://example.net\x07x" +
			strings.Repeat("\r\nline", 14), "\x1b]8;;\x07\x1b]633;P;Cwd=/tmp\x07\r\n\x1b]133;A\x07"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := New(Options{Cols: 12, Rows: 5, Scrollback: 4})
			src.Write([]byte(tc.input))
			src.primary.SetViewOffset(3)
			wire := stateStream(t, src, StateOptions{})
			got := restoreState(t, src, Options{}, wire, 17)
			assertStateEqual(t, src, got)
			if again := stateStream(t, src, StateOptions{}); !bytes.Equal(wire, again) {
				t.Fatal("encoding mutated source or produced nondeterministic output")
			}
			src.Write([]byte(tc.tail))
			got.Write([]byte(tc.tail))
			assertStateEqual(t, src, got)
		})
	}
}

func TestStateReplayStyleAndLinkCapacity(t *testing.T) {
	src := New(Options{Cols: 8, Rows: 2, Scrollback: 2})
	src.primary.styles.limit = 2
	src.Write([]byte("\x1b[31mred\x1b[32mgreen"))
	for n := range maxLinks + 2 {
		src.Write(fmt.Appendf(nil, "\x1b]8;id=%d;https://example.net/%d\x07", n, n))
	}
	got := restoreState(t, src, Options{}, stateStream(t, src, StateOptions{}), 0)
	assertStateEqual(t, src, got)
	suffix := []byte("\x1b]8;id=0;https://example.net/0\x07\x1b[34mZ\r\nnext")
	src.Write(suffix)
	got.Write(suffix)
	assertStateEqual(t, src, got)
}

func TestStateReplayAuthorization(t *testing.T) {
	o := Options{Cols: 10, Rows: 4}
	src := New(o)
	src.Write([]byte("\x1b]133;A\x07\x1b]8;id=1;https://example.net\x07live"))
	wire := stateStream(t, src, StateOptions{})
	for _, input := range [][]byte{nil, wire} {
		got := New(o)
		if input != nil {
			got = restoreState(t, src, o, append(bytes.Clone(wire), []byte("!")...), 0)
		}
		before := slices.Clone(got.Screen().Line(0).Cells)
		marks, links := got.PromptMarks(), len(got.links.byID)
		got.Write(wire)
		if !slices.Equal(got.Screen().Line(0).Cells, before) || !slices.Equal(marks, got.PromptMarks()) || len(got.links.byID) != links {
			t.Fatal("private frame replaced live screen, prompt marks or links")
		}
	}
	calls := 0
	o.OnEvent = func(Event) { calls++ }
	o.Clipboard = func(ClipboardRequest) { calls++ }
	o.Reply = func([]byte) { calls++ }
	got := restoreState(t, src, o, append(bytes.Clone(wire), []byte("!\a")...), 0)
	if seen := got.Screen().Line(0).Cells[4].Rune; seen != '!' || calls != 1 {
		t.Fatalf("suffix or historical callbacks: cell %q, callbacks %d", seen, calls)
	}
}

func TestStateReplayInvalidFrames(t *testing.T) {
	src := New(Options{Cols: 10, Rows: 4})
	src.Write([]byte("original"))
	wire := stateStream(t, src, StateOptions{})
	cases := []struct {
		name  string
		cols  int
		wire  []byte
		fails bool
	}{
		{"wrong dimensions", 11, wire, true},
		{"higher version", 10, bytes.Replace(wire, []byte(">1+z"), []byte(">2+z"), 1), true},
		{"bad base64", 10, []byte("\x1bP>1+z***=\x1b\\"), true},
		{"incomplete", 10, wire[:len(wire)-1], false},
		{"short payload", 10, []byte("\x1bP>1+zAg==\x1b\\\x1bP>1+z\x1b\\"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			failures := 0
			dst := NewReplayTarget(Options{Cols: tc.cols, Rows: 4}, func(err error) {
				if err == nil {
					t.Fatal("invalid frame reported success")
				}
				failures++
			})
			for _, b := range tc.wire {
				dst.Write([]byte{b})
			}
			if (failures == 1) != tc.fails || failures > 1 ||
				dst.Screen().Line(0).Cells[0] != BlankCell {
				t.Fatalf("invalid or incomplete prelude changed state, errors=%d", failures)
			}
		})
	}
}

func TestStateReplayHistoryLimit(t *testing.T) {
	src := New(Options{Cols: 20, Rows: 2, Scrollback: 4})
	for row := range 8 {
		src.Write(fmt.Appendf(nil, "\x1b]133;A\x07line%d\r\n", row))
	}
	src.Screen().SetViewOffset(4)
	got := restoreState(t, src, Options{}, stateStream(t, src, StateOptions{MaxHistory: 2}), 0)
	if got.Screen().ScrollbackLen() != 2 || got.Screen().Evicted() != src.Screen().Evicted()+2 ||
		got.Screen().ViewOffset() != 2 || got.Screen().scrollback != 4 {
		t.Fatalf("truncated screen: history %d, evicted %d, offset %d", got.Screen().sbLen, got.Screen().dropped, got.Screen().offset)
	}
	for i := range 4 {
		assertReplayLine(t, "truncated", i, src.Screen().BufferLine(i+2), got.Screen().BufferLine(i))
	}
	if want := []PromptMark{{0, 0}, {1, 0}, {2, 0}}; !slices.Equal(want, got.PromptMarks()) {
		t.Fatalf("truncated prompts: want %v, got %v", want, got.PromptMarks())
	}
	got.Write([]byte("a\r\nb\r\n"))
	if got.Screen().ScrollbackLen() != 4 {
		t.Fatalf("restored history grew to %d, want 4", got.Screen().ScrollbackLen())
	}
}

func TestStateReplayCompressesSparseRows(t *testing.T) {
	src := New(Options{Cols: 200, Rows: 4, Scrollback: 200})
	src.Write([]byte(strings.Repeat("\x1b[32m$\x1b[m git status --short\r\n", 204)))
	wire := stateStream(t, src, StateOptions{})
	if uncompressed := 4 * (200 * 200 * 7 / 3); len(wire) >= uncompressed/5 {
		t.Fatalf("wire length %d, want less than %d", len(wire), uncompressed/5)
	}
	assertStateEqual(t, src, restoreState(t, src, Options{}, wire, 0))
}
