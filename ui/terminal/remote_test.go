package terminal

import (
	"errors"
	"io"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/terminal/vt"
)

type remoteStep struct {
	update  Update
	data    []byte
	err     error
	barrier chan struct{}
}

type testRemoteConn struct {
	updates      chan remoteStep
	closed       chan struct{}
	writeBlocked chan struct{}
	once         sync.Once
	mu           sync.Mutex
	resizes      [][4]int
	written      strings.Builder
}

func newTestRemoteConn() *testRemoteConn {
	return &testRemoteConn{updates: make(chan remoteStep, 16), closed: make(chan struct{})}
}

func (c *testRemoteConn) Read([]byte) (int, error) {
	return 0, errors.New("ordinary Read")
}

func (c *testRemoteConn) ReadUpdate(dst []byte) (int, Update, error) {
	select {
	case step, ok := <-c.updates:
		if !ok {
			return 0, Update{}, io.EOF
		}
		if step.barrier != nil {
			close(step.barrier)
		}
		copy(dst, step.data)
		return len(step.data), step.update, step.err
	case <-c.closed:
		return 0, Update{}, io.ErrClosedPipe
	}
}

func (c *testRemoteConn) Write(b []byte) (int, error) {
	if c.writeBlocked != nil {
		close(c.writeBlocked)
		<-c.closed
		return 0, io.ErrClosedPipe
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.written.Write(b)
}

func (c *testRemoteConn) Resize(cols, rows, w, h int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resizes = append(c.resizes, [4]int{cols, rows, w, h})
	return nil
}

func (c *testRemoteConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func (c *testRemoteConn) update(update Update, data ...[]byte) {
	if len(data) == 0 {
		c.updates <- remoteStep{update: update}
		return
	}
	for _, chunk := range data {
		c.updates <- remoteStep{update: update, data: chunk}
	}
}

func (c *testRemoteConn) flush(t *testing.T) {
	t.Helper()
	done := make(chan struct{})
	select {
	case c.updates <- remoteStep{barrier: done}:
	case <-time.After(time.Second):
		t.Fatal("remote reader stalled")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("remote update stalled")
	}
}

func replayBytes(t *testing.T, src *vt.Terminal) []byte {
	t.Helper()
	b, err := src.AppendState(nil, vt.StateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func remoteTerminalForTest(t *testing.T, conn Conn, remote RemoteOptions) (*Terminal, <-chan error) {
	t.Helper()
	exited := make(chan error, 1)
	term, err := NewRemote(Options{
		Conn: conn, ClipboardRead: ClipboardAllow, ClipboardWrite: ClipboardAllow,
		OnExit: func(err error) { exited <- err },
	}, remote)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { term.Close() })
	return term, exited
}

func awaitRemoteExit(t *testing.T, exited <-chan error) error {
	t.Helper()
	select {
	case err := <-exited:
		return err
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for read loop")
		return nil
	}
}

func TestRemoteReplayAndSplitOutput(t *testing.T) {
	src := vt.New(vt.Options{Cols: 9, Rows: 3})
	src.Write([]byte("\x1b[?2004h\x1b[31mé" + "\xe7"))
	prelude := replayBytes(t, src)
	live := []byte("\x95\x8c\x1b[0m\x1b]0;ready\x1b\\!")
	src.Write(live)
	check := func(term *Terminal) {
		v := term.Lock()
		defer term.Unlock()
		if rowText(v, 0) != "é界!" || v.Title() != "ready" || !v.Modes().BracketedPaste {
			t.Fatalf("live state: %q title=%q, modes=%+v", rowText(v, 0), v.Title(), v.Modes())
		}
		want, got := src.Snapshot(), v.Snapshot()
		if !reflect.DeepEqual(want.Rows, got.Rows) || want.CursorX != got.CursorX || want.CursorY != got.CursorY {
			t.Fatal("snapshot differs from the daemon")
		}
	}
	conn := newTestRemoteConn()
	term, exited := remoteTerminalForTest(t, conn, RemoteOptions{OnReplayError: func(err error) { t.Error(err) }})
	term.Start(5, 2, nil)
	for i := 0; i <= len(prelude); i++ {
		conn.update(Update{Kind: UpdateStart, Cols: 9, Rows: 3, Replay: true})
		conn.update(Update{Kind: UpdateReplay}, prelude[:i], prelude[i:])
		conn.update(Update{Kind: UpdateReplayEnd})
		split := i % (len(live) + 1)
		conn.update(Update{Kind: UpdateOutput}, live[:split], live[split:])
		conn.flush(t)
		check(term)
	}
	conn.update(Update{Kind: UpdateStart, Cols: 9, Rows: 3, Replay: true})
	for i := range prelude {
		conn.update(Update{Kind: UpdateReplay}, prelude[i:i+1])
	}
	conn.update(Update{Kind: UpdateReplayEnd})
	for i := range len(live) - 1 {
		conn.update(Update{Kind: UpdateOutput}, live[i:i+1])
	}
	conn.updates <- remoteStep{data: live[len(live)-1:], err: io.EOF}
	if err := awaitRemoteExit(t, exited); err != nil {
		t.Fatal(err)
	}
	check(term)
}

func TestRemoteReplayFallback(t *testing.T) {
	src := vt.New(vt.Options{Cols: 9, Rows: 3})
	src.Write([]byte("old"))
	good := replayBytes(t, src)
	for _, tc := range []struct {
		name string
		data []byte
		end  UpdateKind
		cols int
	}{
		{"invalid", []byte("garbage"), UpdateReplayEnd, 9},
		{"trailing", append(append([]byte(nil), good...), 'x'), UpdateReplayEnd, 9},
		{"wrong size", good, UpdateReplayEnd, 8},
		{"truncated", good[:len(good)-1], UpdateReplayEnd, 9},
		{"missing event", good, UpdateOutput, 9},
		{"interrupted", good, UpdateStart, 9},
		{"eof", good, UpdateReplay, 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := newTestRemoteConn()
			errorsSeen := make(chan error, 4)
			var term *Terminal
			term, exited := remoteTerminalForTest(t, conn, RemoteOptions{OnReplayError: func(err error) {
				v := term.Lock()
				if text := rowText(v, 0); text != "" {
					t.Errorf("fallback starts with %q", text)
				}
				term.Unlock()
				errorsSeen <- err
			}})
			term.Start(5, 2, nil)
			conn.update(Update{Kind: UpdateStart, Replay: true, Cols: tc.cols, Rows: 3})
			conn.update(Update{Kind: UpdateReplay}, tc.data)
			switch tc.end {
			case UpdateStart:
				conn.update(Update{Kind: UpdateStart, Cols: tc.cols, Rows: 3})
			case UpdateReplayEnd:
				conn.update(Update{Kind: UpdateReplayEnd})
				conn.update(Update{Kind: UpdateReplay}, good)
			}
			want := ""
			if tc.end != UpdateReplay {
				want = "live"
				conn.update(Update{Kind: UpdateOutput}, []byte(want))
			}
			close(conn.updates)
			if err := awaitRemoteExit(t, exited); err != nil {
				t.Fatal(err)
			}
			if len(errorsSeen) != 1 || <-errorsSeen == nil {
				t.Fatal("expected one recoverable replay error")
			}
			v := term.Lock()
			defer term.Unlock()
			if cols, rows := v.Screen().Size(); cols != tc.cols || rows != 3 || rowText(v, 0) != want {
				t.Errorf("live fallback: size %dx%d, row %q", cols, rows, rowText(v, 0))
			}
		})
	}
}

func TestRemoteResizeOrdering(t *testing.T) {
	conn := newTestRemoteConn()
	term, exited := remoteTerminalForTest(t, conn, RemoteOptions{})
	term.Start(11, 7, nil)
	term.Resize(10, 6, 90, 96)
	conn.update(Update{Kind: UpdateStart, Cols: 5, Rows: 3})
	conn.update(Update{Kind: UpdateOutput}, []byte("abcde"))
	conn.update(Update{Kind: UpdateResize, Cols: 8, Rows: 2, WidthPx: 72, HeightPx: 32})
	conn.update(Update{Kind: UpdateOutput}, []byte("fg"))
	term.Resize(7, 9, 63, 144)
	conn.update(Update{Kind: UpdateOutput}, []byte("\x1b[?1049h\x1b[?40h\x1b[?3h"))
	conn.update(Update{Kind: UpdateResize, Cols: 6, Rows: 3})
	conn.update(Update{Kind: UpdateOutput}, []byte("\x1b[?1049l!"))
	close(conn.updates)
	if err := awaitRemoteExit(t, exited); err != nil {
		t.Fatal(err)
	}
	want := vt.New(vt.Options{Cols: 5, Rows: 3})
	want.Write([]byte("abcde"))
	want.Resize(8, 2)
	want.Write([]byte("fg\x1b[?1049h\x1b[?40h\x1b[?3h"))
	want.Resize(6, 3)
	want.Write([]byte("\x1b[?1049l!"))
	got := term.Snapshot()
	if cols, rows := got.Size(); cols != 6 || rows != 3 || !reflect.DeepEqual(want.Snapshot().Rows, got.Rows) {
		t.Fatalf("got %dx%d %q, want 6x3 %q", cols, rows, snapshotText(&got), rowText(want, 0))
	}
	if want := [][4]int{{11, 7, 0, 0}, {10, 6, 90, 96}, {7, 9, 63, 144}}; !reflect.DeepEqual(conn.resizes, want) {
		t.Errorf("Resize calls = %v, want %v", conn.resizes, want)
	}
}

func TestRemoteRepliesAndInput(t *testing.T) {
	for _, allow := range []bool{false, true} {
		conn := newTestRemoteConn()
		term, exited := remoteTerminalForTest(t, conn, RemoteOptions{AllowReplies: allow})
		term.Start(9, 3, nil)
		conn.update(Update{Kind: UpdateStart, Cols: 9, Rows: 3})
		conn.update(Update{Kind: UpdateOutput}, []byte("\x1b[c\x1b[6n\x1b]10;?\x07\x1b]52;c;?\x07\x1b]52;c;YQ==\x07\x1b[?2004h"))
		conn.flush(t)
		term.Send([]byte("typed"))
		close(conn.updates)
		if err := awaitRemoteExit(t, exited); err != nil {
			t.Fatal(err)
		}
		term.wg.Wait()
		term.mu.Lock()
		clipboard := len(term.clipboard.queue)
		term.mu.Unlock()
		wire := conn.written.String()
		if !allow && (wire != "typed" || clipboard != 0) {
			t.Errorf("silent observer sent %q and queued %d clipboard operations", wire, clipboard)
		}
		if allow && (!strings.Contains(wire, "\x1b[1;1R") || !strings.Contains(wire, "\x1b[?") || !strings.Contains(wire, "\x1b]10;") || !strings.HasSuffix(wire, "typed") || clipboard != 2) {
			t.Errorf("enabled observer sent %q and queued %d clipboard operations", wire, clipboard)
		}
	}
	conn := newTestRemoteConn()
	exited := make(chan error, 1)
	term := New(Options{Conn: conn, OnExit: func(err error) { exited <- err }})
	defer term.Close()
	term.Start(2, 3, nil)
	if err := awaitRemoteExit(t, exited); err == nil || err.Error() != "ordinary Read" {
		t.Fatalf("ordinary constructor did not use Read: %v", err)
	}
}

func TestRemoteReconnectAndClose(t *testing.T) {
	conn := newTestRemoteConn()
	conn.writeBlocked = make(chan struct{})
	term, exited := remoteTerminalForTest(t, conn, RemoteOptions{OnReplayError: func(err error) {
		t.Errorf("clean Close reported a replay error: %v", err)
	}})
	term.Start(40, 20, nil)
	conn.update(Update{Kind: UpdateStart, Cols: 8, Rows: 3})
	conn.update(Update{Kind: UpdateOutput}, []byte("\x1b[?2026hfirst"))
	conn.flush(t)
	term.mu.Lock()
	oldTimer := term.syncTimer
	term.mu.Unlock()
	if oldTimer == nil {
		t.Fatal("missing first stream's sync timer")
	}
	src := vt.New(vt.Options{Cols: 10, Rows: 2})
	src.Write([]byte("second\x1b[?2026h!"))
	conn.update(Update{Kind: UpdateStart, Cols: 10, Rows: 2, Replay: true})
	conn.update(Update{Kind: UpdateReplay}, replayBytes(t, src))
	conn.flush(t)
	term.mu.Lock()
	before, timer := rowText(term.vt, 0), term.syncTimer
	term.mu.Unlock()
	if before != "" || timer != nil {
		t.Fatalf("before ReplayEnd got %q, timer %v", before, timer)
	}
	conn.update(Update{Kind: UpdateReplayEnd})
	conn.flush(t)
	frozen := term.Snapshot()
	if text := snapshotText(&frozen); text != "second" {
		t.Fatalf("published synchronized snapshot %q, want second", text)
	}
	term.mu.Lock()
	timer = term.syncTimer
	term.mu.Unlock()
	if timer == nil || timer == oldTimer {
		t.Fatal("new stream reused the old synchronized output timer")
	}
	conn.update(Update{Kind: UpdateStart, Cols: 6, Rows: 4})
	conn.update(Update{Kind: UpdateOutput}, []byte("third"))
	conn.flush(t)
	frozen = term.Snapshot()
	if text := snapshotText(&frozen); text != "third" {
		t.Fatalf("third stream = %q", text)
	}
	term.Send([]byte("blocked"))
	select {
	case <-conn.writeBlocked:
	case <-time.After(time.Second):
		t.Fatal("write did not start")
	}
	conn.update(Update{Kind: UpdateStart, Cols: 10, Rows: 2, Replay: true})
	conn.update(Update{Kind: UpdateReplay}, []byte("\x1bP>1+z"))
	conn.flush(t)
	closed := make(chan error, 1)
	go func() { closed <- term.Close() }()
	if err := awaitRemoteExit(t, closed); err != nil {
		t.Fatal(err)
	}
	if err := awaitRemoteExit(t, exited); err != nil {
		t.Fatal(err)
	}
	term.mu.Lock()
	defer term.mu.Unlock()
	if term.remote.candidate != nil {
		t.Fatal("closed terminal retained a partial replay")
	}
}

func TestRemoteProtocolErrors(t *testing.T) {
	conn := newPipeConn()
	defer conn.Close()
	if _, err := NewRemote(Options{Conn: conn}, RemoteOptions{}); err == nil {
		t.Fatal("accepted a plain Conn")
	}
	for _, step := range []remoteStep{
		{update: Update{Kind: UpdateStart, Cols: -1, Rows: 1}},
		{update: Update{Kind: UpdateStart, Cols: 1 << 30, Rows: 1}},
		{update: Update{Kind: UpdateStart, Cols: 1, Rows: 1}, data: []byte("unexpected")},
		{update: Update{Kind: UpdateKind(255)}},
		{data: []byte("before start")},
		{data: make([]byte, readBufSize+1)},
	} {
		conn := newTestRemoteConn()
		term, exited := remoteTerminalForTest(t, conn, RemoteOptions{})
		term.Start(2, 3, nil)
		conn.updates <- step
		if err := awaitRemoteExit(t, exited); err == nil {
			t.Errorf("accepted invalid update %+v, %d bytes", step.update, len(step.data))
		}
	}
}
