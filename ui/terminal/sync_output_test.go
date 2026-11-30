package terminal

import (
	"io"
	"testing"
	"time"
)

func TestSynchronizedOutputView(t *testing.T) {
	conn := newPipeConn()
	term := New(Options{Conn: conn})
	t.Cleanup(func() { term.Close() })
	updates := make(chan struct{}, 8)
	term.Start(15, 2, func() { updates <- struct{}{} })
	write := func(s string) {
		t.Helper()
		if _, err := io.WriteString(conn.outW, s); err != nil {
			t.Fatal(err)
		}
	}
	await := func() {
		t.Helper()
		select {
		case <-updates:
		case <-time.After(time.Second):
			t.Fatal("missing frame invalidation")
		}
	}
	write("pre\x1b[?2026h\x1b[?5h\r\none\r\ntwo")
	await()
	frozen := term.Snapshot()
	if frozen.Modes.ReverseVideo || frozen.CursorY != 0 || frozen.ViewLine(0).Cells[0].Rune != 'p' {
		t.Fatal("synchronized output changed the presented state")
	}
	write("\x1b[?2026l")
	await()
	shown := term.Snapshot()
	if !shown.Modes.ReverseVideo || shown.CursorY != 1 || shown.ViewLine(0).Cells[0].Rune != 'o' {
		t.Fatal("synchronized output did not appear on commit")
	}
}

func TestSynchronizedOutputTimeout(t *testing.T) {
	conn := newPipeConn()
	term := New(Options{Conn: conn})
	t.Cleanup(func() { term.Close() })
	term.Start(15, 2, nil)
	if _, err := io.WriteString(conn.outW, "\x1b[?2026htext"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, time.Second, "synchronization start", func() bool {
		v := term.Lock()
		defer term.Unlock()
		return v.Modes().SyncOutput
	})
	waitFor(t, 2*time.Second, "presentation timeout", func() bool {
		s := term.Snapshot()
		return s.ViewLine(0).Cells[0].Rune == 't'
	})
	if _, err := io.WriteString(conn.outW, "\x1b[?2026h!"); err != nil {
		t.Fatal(err)
	}
	conn.outW.Close()
	waitFor(t, time.Second, "flush on EOF", func() bool {
		exited, _ := term.Exited()
		s := term.Snapshot()
		return exited && s.ViewLine(0).Cells[4].Rune == '!'
	})
}
