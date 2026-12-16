package terminal

import (
	"io"
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
)

func TestTerminalA11yOutput(t *testing.T) {
	conn := newPipeConn()
	term := New(Options{Conn: conn})
	t.Cleanup(func() { term.Close() })
	announce := ui.NewSignal(true)
	d := ui.NewDriver(func(c *ui.Context) { View(c, term).AnnounceOutput(announce.Get(c)) }, ui.DriverOptions{Width: 250, Height: 120, Accessibility: true})
	d.Frame()
	term.feed([]byte("first"))
	d.Frame()
	node, ok := d.A11yFind(a11y.RoleTextbox, "Terminal")
	if !ok || node.Value != "first" || node.Description != "Cursor line: first" {
		t.Fatalf("terminal node %+v", node)
	}
	if !slices.Contains(d.AccessibilityTree().Announcements, a11y.Announcement{Text: "first", Live: a11y.LivePolite}) {
		t.Fatalf("announcements %+v", d.AccessibilityTree().Announcements)
	}
	term.feed([]byte("\x1b[1D"))
	d.Frame()
	if len(d.AccessibilityTree().Announcements) != 0 {
		t.Fatal("cursor movement was announced")
	}
	announce.Set(false)
	term.feed([]byte("\r\nsecond"))
	d.Frame()
	if len(d.AccessibilityTree().Announcements) != 0 {
		t.Fatal("disabled output announced")
	}
}

func TestAuxKeys(t *testing.T) {
	conn := newPipeConn()
	term := New(Options{Conn: conn})
	t.Cleanup(func() { term.Close() })
	d := ui.NewDriver(func(c *ui.Context) { ViewWithAuxKeys(c, term) }, ui.DriverOptions{Width: 360, Height: 160, Accessibility: true})
	d.Frame()
	got := make(chan string, 1)
	go func() {
		b := make([]byte, 6)
		n, _ := io.ReadFull(conn.inR, b)
		got <- string(b[:n])
	}()
	for _, label := range []string{"Esc", "Tab", "Ctrl"} {
		if err := d.A11yPerform(a11y.RoleButton, label, a11y.Press, ""); err != nil {
			t.Fatal(err)
		}
	}
	d.Type("c")
	if err := d.A11yPerform(a11y.RoleButton, "Left arrow", a11y.Press, ""); err != nil {
		t.Fatal(err)
	}
	select {
	case wire := <-got:
		if wire != "\x1b\t\x03\x1b[D" {
			t.Fatalf("aux input = %q", wire)
		}
	case <-time.After(time.Second):
		t.Fatal("missing aux input")
	}
}
