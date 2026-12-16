package terminal

import (
	"io"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/terminal/vt"
)

func TestOSC52Policies(t *testing.T) {
	for _, tc := range []struct {
		name        string
		policy      ClipboardPolicy
		decide      int
		write, read bool
	}{
		{"default", ClipboardDefault, 0, true, false},
		{"allow", ClipboardAllow, 0, true, true},
		{"deny", ClipboardDeny, 0, false, false},
		{"ask allow", ClipboardAsk, 1, true, true},
		{"ask deny", ClipboardAsk, -1, false, false},
		{"ask no handler", ClipboardAsk, 0, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := newPipeConn()
			o := Options{Conn: conn, ClipboardRead: tc.policy, ClipboardWrite: tc.policy}
			if tc.decide != 0 {
				o.OnClipboardRequest = func(_ vt.ClipboardRequest, decide func(bool)) {
					decide(tc.decide > 0)
					decide(tc.decide < 0)
				}
			}
			term := New(o)
			t.Cleanup(func() { term.Close() })
			d := ui.NewDriver(func(c *ui.Context) { View(c, term) }, ui.DriverOptions{Width: 240, Height: 120})
			d.SetClipboard("old")
			d.Frame()
			if _, err := io.WriteString(conn.outW, "\x1b]52;c;bmV3\x07\x1b]52;c;?\x07done"); err != nil {
				t.Fatal(err)
			}
			waitFor(t, time.Second, "OSC 52 input", func() bool {
				v := term.Lock()
				defer term.Unlock()
				return rowText(v, 0) == "done"
			})
			d.Frame()
			if got := d.Clipboard(); (got == "new") != tc.write {
				t.Fatalf("clipboard=%q, want write=%v", got, tc.write)
			}
			term.qmu.Lock()
			queued := term.rbytes > 0
			term.qmu.Unlock()
			if tc.read {
				read := make(chan string, 1)
				go func() { b := make([]byte, 40); n, _ := conn.inR.Read(b); read <- string(b[:n]) }()
				select {
				case got := <-read:
					if got != "\x1b]52;c;bmV3\x1b\\" {
						t.Fatalf("clipboard reply %q", got)
					}
				case <-time.After(time.Second):
					t.Fatal("missing clipboard reply")
				}
			}
			if !tc.read && queued {
				t.Fatal("unexpected clipboard reply")
			}
		})
	}
}

func TestOSC52ViewLifecycle(t *testing.T) {
	conn := newPipeConn()
	var decide func(bool)
	term := New(Options{Conn: conn, ClipboardWrite: ClipboardAsk,
		OnClipboardRequest: func(_ vt.ClipboardRequest, f func(bool)) { decide = f }})
	t.Cleanup(func() { term.Close() })
	visible := ui.NewSignal(true)
	d := ui.NewDriver(func(c *ui.Context) {
		if visible.Get(c) {
			View(c, term)
		}
	}, ui.DriverOptions{Width: 240, Height: 120})
	d.Frame()
	if _, err := io.WriteString(conn.outW, "\x1b]52;c;bmV3\x07done"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, time.Second, "clipboard request", func() bool {
		v := term.Lock()
		defer term.Unlock()
		return rowText(v, 0) == "done"
	})
	d.Frame()
	if decide == nil {
		t.Fatal("missing decision")
	}
	visible.Set(false)
	d.Frame()
	visible.Set(true)
	d.Frame()
	decide(true)
	d.Frame()
	if got := d.Clipboard(); got != "" {
		t.Fatalf("stale request wrote %q", got)
	}
}
