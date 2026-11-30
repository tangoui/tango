package terminal

import (
	"testing"
	"time"

	"github.com/tangoui/tango/ui/terminal/vt"
)

func TestPromptNavigationAndEventForwarding(t *testing.T) {
	conn := newPipeConn()
	events := make(chan vt.Event, 4)
	term := New(Options{Conn: conn, OnEvent: func(e vt.Event) { events <- e }})
	t.Cleanup(func() { term.Close() })
	term.Start(20, 3, nil)
	_, err := conn.outW.Write([]byte("\x1b]133;A\x07a\r\n\x1b]133;A\x07b\r\n\x1b]133;A\x07c\r\nd\r\ne"))
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, time.Second, "prompt events and scrollback", func() bool {
		v := term.Lock()
		defer term.Unlock()
		return v.Screen().ScrollbackLen() == 2
	})
	for i := 0; i < 3; i++ {
		select {
		case e := <-events:
			if e.Kind != vt.EventPromptStart {
				t.Fatalf("event = %+v", e)
			}
		default:
			t.Fatal("missing prompt event")
		}
	}
	check := func(jump func() bool, want bool, offset int) {
		t.Helper()
		if jump() != want {
			t.Fatalf("jump result != %v", want)
		}
		s := term.Snapshot()
		defer s.Release()
		if s.ViewOffset() != offset {
			t.Fatalf("offset=%d, want %d", s.ViewOffset(), offset)
		}
	}
	check(term.JumpToPreviousPrompt, true, 0)
	check(term.JumpToPreviousPrompt, true, 1)
	check(term.JumpToPreviousPrompt, true, 2)
	check(term.JumpToPreviousPrompt, false, 2)
	check(term.JumpToNextPrompt, true, 1)
	check(term.JumpToNextPrompt, true, 0)
	check(term.JumpToNextPrompt, false, 0)
}
