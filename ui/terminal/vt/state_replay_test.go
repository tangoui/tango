package vt

import (
	"bytes"
	"fmt"
	"maps"
	"math/rand"
	"path/filepath"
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

func TestWriteReplayRejectsTrailingOutput(t *testing.T) {
	src := New(Options{Cols: 8, Rows: 3})
	src.Write([]byte("state"))
	wire := stateStream(t, src, StateOptions{})
	var completed, events, replies int
	var reported error
	dst := NewReplayTarget(Options{
		Cols: 8, Rows: 3,
		OnEvent: func(Event) { events++ },
		Reply:   func([]byte) { replies++ },
	}, func(err error) {
		completed++
		reported = err
	})
	data := append(wire, []byte("\x1b]0;unexpected\x07\x1b[6nprint")...)
	if err := dst.WriteReplay(data); err == nil || err != reported {
		t.Fatalf("WriteReplay error %v, callback error %v", err, reported)
	}
	if completed != 1 || events != 0 || replies != 0 || dst.Title() != "" || dst.Screen().ViewLine(0).Cells[0].Rune != 0 {
		t.Fatalf("rejected prelude changed state: callbacks=%d, events=%d, replies=%d", completed, events, replies)
	}
}

func TestWriteReplayAfterCompletion(t *testing.T) {
	src := New(Options{Cols: 8, Rows: 3})
	src.Write([]byte("before"))
	wire := stateStream(t, src, StateOptions{})
	var completed int
	dst := NewReplayTarget(Options{Cols: 8, Rows: 3}, func(err error) {
		if err != nil {
			t.Fatalf("replay rejected: %v", err)
		}
		completed++
	})
	for i := range wire {
		if err := dst.WriteReplay(wire[i : i+1]); err != nil {
			t.Fatalf("byte %d: %v", i, err)
		}
	}
	if completed != 1 {
		t.Fatalf("completion calls = %d, want 1", completed)
	}
	if err := dst.WriteReplay([]byte("X")); err == nil {
		t.Fatal("accepted a prelude fragment after completion")
	}
	dst.Write([]byte("Y"))
	if c := dst.Screen().ViewLine(0).Cells[6].Rune; c != 'Y' {
		t.Fatalf("first live cell = %q, want Y", c)
	}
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

func TestStateReplayPublishesNewSnapshotVersion(t *testing.T) {
	for _, frozen := range []bool{false, true} {
		src := New(Options{Cols: 12, Rows: 5})
		src.Write([]byte("ready"))
		if frozen {
			src.startSynchronizedOutput()
		}
		dst := NewReplayTarget(Options{Cols: 12, Rows: 5}, nil)
		before := dst.Snapshot().Version
		dst.Write(stateStream(t, src, StateOptions{}))
		after := dst.Snapshot()
		if after.Version <= before || after.Rows[0].Cells[0].Rune != 'r' {
			t.Errorf("frozen=%v: version %d -> %d, first cell %q", frozen, before, after.Version, after.Rows[0].Cells[0].Rune)
		}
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

func TestStateReplayEveryByteBoundary(t *testing.T) {
	cases := []struct{ name, input string }{
		{"UTF8 and grapheme", "a\u0301👩\u200d💻🇦🇺\xe2\x82X\x80"},
		{"CSI with executed C0", "hello\x1b[2;\a3H\x1b[4:3;58:2::1:2:3mX"},
		{"parameter overflow", "\x1b[999999999999999999999999;2mX\x1b[" + strings.Repeat("1;", 35) + "2H"},
		{"escape intermediates", "text\x1b#3\r\n\x1b(0q\x1b(BX\x1b!!!!!!!q"},
		{"OSC BEL and ST", "\x1b]2;héllo\x07\x1b]7;file:///tmp/a\x1b\\\x1b]133;A\x1b\\"},
		{"DCS ST", "\x1bP+q5463\x1b\\\x1bP0~ignored\x1b\\"},
		{"after ST escape", "\x1b]2;abandoned\x1b[31mX\x1bP+q5463\x1b[0m"},
		{"ignored and aborted", "\x1b_Pa\x1b\\\x1b[1??q\x1bP1??q\x1b\\\x1b]2;x\x18\x1bPqzzz\x1aZ"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for cut := 0; cut <= len(tc.input); cut++ {
				t.Run(fmt.Sprint(cut), func(t *testing.T) {
					testReplayCut(t, tc.input, cut, 1)
				})
			}
		})
	}
	for _, prefix := range []string{"\x1b]2;", "\x1bP+q"} {
		input := prefix + strings.Repeat("x", maxStringLen+1) + "\x1b\\done"
		for delta := -1; delta <= 3; delta++ {
			testReplayCut(t, input, len(prefix)+maxStringLen+delta, 4093)
		}
	}
}

func testReplayCut(t *testing.T, input string, cut, chunk int) {
	t.Helper()
	var srcEvents, gotEvents []Event
	var srcReplies, gotReplies []byte
	src := New(Options{Cols: 12, Rows: 4, Scrollback: 10,
		OnEvent: func(event Event) { srcEvents = append(srcEvents, event) },
		Reply:   func(reply []byte) { srcReplies = append(srcReplies, reply...) },
	})
	src.Write([]byte(input[:cut]))
	srcEvents, srcReplies = nil, nil
	wire := stateStream(t, src, StateOptions{})
	got := restoreState(t, src, Options{
		OnEvent: func(event Event) { gotEvents = append(gotEvents, event) },
		Reply:   func(reply []byte) { gotReplies = append(gotReplies, reply...) },
	}, wire, chunk)
	assertStateEqual(t, src, got)
	src.Write([]byte(input[cut:]))
	got.Write([]byte(input[cut:]))
	assertStateEqual(t, src, got)
	if !slices.Equal(srcEvents, gotEvents) || !bytes.Equal(srcReplies, gotReplies) {
		t.Fatalf("cut %d: events %v vs %v, replies %q vs %q", cut, srcEvents, gotEvents, srcReplies, gotReplies)
	}
}

func TestStateReplaySynchronizedOutput(t *testing.T) {
	src := New(Options{Cols: 12, Rows: 3, Scrollback: 10})
	src.Write([]byte("older\r\nolder\r\nfrozen\r\n\x1b]2;before\x07\x1b[31mframe\u0301"))
	src.Screen().SetViewOffset(1)
	src.Write([]byte("\x1b[?2026h"))
	src.Write([]byte("\x1b[?1049h\x1b]2;after\x07\x1b[32mlive"))
	src.Resize(16, 5)
	got := restoreState(t, src, Options{}, stateStream(t, src, StateOptions{}), 11)
	assertStateEqual(t, src, got)
	old, live := got.Snapshot(), got.Screen()
	if old.Title != "before" || old.Cols != 12 || old.Height != 3 || old.ViewOffset() != 1 ||
		live.Line(0).Cells[0].Rune != 'l' || got.Title() != "after" {
		t.Fatal("did not preserve both frozen and live state")
	}
	if _, all := got.TakeDirty(); !all {
		t.Fatal("restored frozen viewport needs its initial redraw")
	}
	for _, p := range []*Terminal{src, got} {
		p.Write([]byte("!\x1b[?2026l"))
	}
	assertStateEqual(t, src, got)
	current := got.Snapshot()
	if current.Title != "after" || current.Cols != 16 || current.Height != 5 ||
		current.ViewLine(0).Cells[4].Rune != '!' || got.Modes().SyncOutput {
		t.Fatal("sync end did not publish the continued live state")
	}
}

func TestStateReplayRecordings(t *testing.T) {
	dir := filepath.Join("testdata", "replay")
	var files []string
	for _, ext := range []string{"*.vt", "*.ops"} {
		matches, err := filepath.Glob(filepath.Join(dir, ext))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, matches...)
	}
	if len(files) == 0 {
		t.Fatal("no replay recordings")
	}
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			cols, rows := readSize(t, path[:len(path)-len(filepath.Ext(path))]+".size")
			steps := readSteps(t, path)
			type operation struct {
				data   []byte
				resize []int
			}
			var ops []operation
			var length int
			for _, step := range steps {
				if step.Resize != nil {
					ops = append(ops, operation{resize: step.Resize})
					length++
				}
				data := step.WriteBase64
				if step.Write != nil {
					data = []byte(*step.Write)
				}
				if len(data) != 0 {
					ops = append(ops, operation{data: data})
					length += len(data)
				}
			}
			// Count each resize as one position alongside the byte stream.
			rng := rand.New(rand.NewSource(8))
			for trial := range 10 {
				cut := length
				switch trial {
				case 0:
					cut = 0
				case 1:
				default:
					cut = rng.Intn(length + 1)
				}
				t.Run(fmt.Sprint(cut), func(t *testing.T) {
					var srcReplies, gotReplies bytes.Buffer
					src := New(Options{Cols: cols, Rows: rows, Reply: func(b []byte) { srcReplies.Write(b) }})
					var target *Terminal
					attach := func() {
						srcReplies.Reset()
						target = restoreState(t, src, Options{Reply: func(b []byte) { gotReplies.Write(b) }},
							stateStream(t, src, StateOptions{}), 241)
						assertStateEqual(t, src, target)
					}
					pos := 0
					for _, op := range ops {
						if target == nil && cut == pos {
							attach()
						}
						if op.resize != nil {
							src.Resize(op.resize[0], op.resize[1])
							if target != nil {
								target.Resize(op.resize[0], op.resize[1])
							}
							pos++
							continue
						}
						data := op.data
						if target == nil && cut < pos+len(data) {
							n := cut - pos
							src.Write(data[:n])
							data = data[n:]
							attach()
						}
						src.Write(data)
						if target != nil {
							target.Write(data)
						}
						pos += len(op.data)
					}
					if target == nil {
						attach()
					}
					assertStateEqual(t, src, target)
					if !bytes.Equal(srcReplies.Bytes(), gotReplies.Bytes()) {
						t.Fatalf("suffix replies: want %q, got %q", srcReplies.Bytes(), gotReplies.Bytes())
					}
				})
			}
		})
	}
}

func FuzzStateReplay(f *testing.F) {
	for i, s := range []string{
		"abc\u0301👩\u200d💻🇦🇺\xe2\x82X", "\x1b[2;\a3H\x1b[?1;25s",
		"\x1b]2;test\x1b\\\x1bP+q5463\x1b\\", "\x1b[?2026htext\x1b[?2026l",
		"\x1b[?1049hwide界\x1b[?1049l", "\x1b[?40;3h\x1b#3hello",
	} {
		f.Add([]byte(s), uint32(i+3), uint32(0x85127e9a+i))
	}
	f.Fuzz(func(t *testing.T, data []byte, split, sizes uint32) {
		if len(data) > 16384 {
			return
		}
		cut := int(split % uint32(len(data)+1))
		dim := func(shift uint) (int, int) {
			v := sizes >> shift
			return 1 + int(v&15), 1 + int(v>>4&7)
		}
		var sourceReplies, targetReplies []byte
		cols, rows := dim(0)
		src := New(Options{Cols: cols, Rows: rows, Scrollback: 12,
			Reply: func(b []byte) { sourceReplies = append(sourceReplies, b...) }})
		src.Write(data[:cut/2])
		src.Resize(dim(8))
		src.Write(data[cut/2 : cut])
		sourceReplies = nil
		got := restoreState(t, src, Options{Reply: func(b []byte) { targetReplies = append(targetReplies, b...) }},
			stateStream(t, src, StateOptions{}), 1+int(sizes%511))
		assertStateEqual(t, src, got)
		tail := data[cut:]
		for _, term := range []*Terminal{src, got} {
			term.Write(tail[:len(tail)/2])
			term.Resize(dim(16))
			term.Write(tail[len(tail)/2:])
		}
		assertStateEqual(t, src, got)
		if !bytes.Equal(sourceReplies, targetReplies) {
			t.Fatalf("suffix replies: want %q, got %q", sourceReplies, targetReplies)
		}
	})
}

func FuzzStateReplayFrames(f *testing.F) {
	src := New(Options{Cols: 12, Rows: 4})
	src.Write([]byte("e\u0301\x1b[?2026h\x1b]133;A\x07\x1b[?45"))
	f.Add(src.encodeReplay(StateOptions{}), true)
	f.Add([]byte("\x1bP>2+zAA==\x1b\\"), false)
	f.Add([]byte{12, 4, 0xff}, true)
	f.Fuzz(func(t *testing.T, input []byte, pack bool) {
		if len(input) > 4096 {
			return
		}
		if pack {
			frame := append([]byte(nil), replayPrefix...)
			frame = replayBase64.AppendEncode(frame, input)
			frame = append(frame, replayEnd...)
			frame = append(frame, replayPrefix...)
			input = append(frame, replayEnd...)
		}
		calls, events := 0, 0
		var rejected error
		dst := NewReplayTarget(Options{Cols: 12, Rows: 4, OnEvent: func(Event) { events++ }}, func(err error) {
			calls++
			rejected = err
		})
		for i := 0; i < len(input); i += 13 {
			dst.Write(input[i:min(i+13, len(input))])
		}
		if calls > 1 || pack && events != 0 {
			t.Fatal("prelude emitted callbacks more than once or replayed historical events")
		}
		if calls == 0 || rejected != nil {
			if dst.Screen().Line(0).Cells[0] != BlankCell || dst.Title() != "" {
				t.Fatal("invalid or incomplete prelude installed terminal state")
			}
		}
	})
}
