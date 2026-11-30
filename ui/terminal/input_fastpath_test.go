package terminal

import (
	"bytes"
	"testing"

	"github.com/tangoui/tango/ui/input"
)

func TestTerminalEventsSendsKeyBeforeNextFrame(t *testing.T) {
	g := newViewRig(t, 600, 300, nil)
	g.focus()
	g.d.Inject(input.KeyEvent{Key: input.KeyEnter, Down: true})
	g.waitInput("\r")
	g.d.Frame()
}

func TestTerminalEventsCompositionCommitEnterOrder(t *testing.T) {
	g := newViewRig(t, 600, 300, nil)
	g.focus()
	g.d.Inject(input.Composition{Text: "你", Cursor: 1})
	g.d.Inject(input.TextInput{Text: "你"})
	g.d.Inject(input.KeyEvent{Key: input.KeyEnter, Down: true})
	g.d.Frame()
	g.waitInput("你\r")
}

func TestCompositionAcrossTerminalModes(t *testing.T) {
	for _, tc := range []struct {
		name        string
		modes       string
		focusReport string
	}{
		{name: "zsh", modes: "\x1b[?2004h"},
		{name: "vim", modes: "\x1b[?1049h\x1b[?1h\x1b=\x1b[?2004h\x1b[?1004h", focusReport: "\x1b[I"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newViewRig(t, 600, 300, nil)
			g.term.feed([]byte(tc.modes))
			g.focus()
			if on, _ := g.d.TextInputActive(); !on {
				t.Fatal("text input disabled")
			}

			g.d.Inject(input.Composition{Text: "nihao", Cursor: 5})
			g.d.Frame()
			if len(findText(g.d.Runner().List(), "nihao")) == 0 {
				t.Fatal("preedit not painted")
			}

			g.d.Inject(input.KeyEvent{Key: input.KeySpace, Down: true})
			g.d.Inject(input.TextInput{Text: "你好"})
			g.d.Inject(input.KeyEvent{Key: input.KeyEnter, Down: true})
			g.d.Frame()
			want := tc.focusReport + "你好\r"
			g.waitInput(want)

			g.d.Inject(input.TextInput{Text: "x"})
			g.waitInput(want + "x") // before the next frame
			g.d.Frame()
			g.d.Inject(input.TextInput{Text: "y"})
			g.waitInput(want + "xy") // also catches duplicate writes from the frame
		})
	}
}

func TestTerminalEventsBuildTwiceDoesNotDuplicate(t *testing.T) {
	g := newViewRig(t, 600, 300, nil)
	g.focus()
	g.d.Inject(input.KeyEvent{Key: input.KeyEnter, Down: true})
	g.waitInput("\r")
	g.d.Frame()
	g.d.Frame()
}

func TestSendInputReservesInteractiveAllowance(t *testing.T) {
	term := New(Options{Conn: newPipeConn()})
	t.Cleanup(func() { term.Close() })
	term.qlimit = 8
	term.Send(bytes.Repeat([]byte{'x'}, 8))
	result := term.SendInput([]byte("\r"))
	if result.AcceptedBytes != 1 || result.Truncated {
		t.Fatalf("SendInput result = %+v, want one accepted byte", result)
	}
}

func TestSendInputReportsBulkTruncation(t *testing.T) {
	term := New(Options{Conn: newPipeConn()})
	t.Cleanup(func() { term.Close() })
	term.qlimit = 8
	result := term.SendInput(bytes.Repeat([]byte{'x'}, 65<<10))
	if result.AcceptedBytes != 0 || !result.Truncated {
		t.Fatalf("SendInput result = %+v, want truncated bulk input", result)
	}
}

func TestFastControlKeyWithoutTextDoesNotSwallowNextText(t *testing.T) {
	g := newViewRig(t, 600, 300, nil)
	g.focus()
	g.inject(input.KeyEvent{Key: input.KeyA, Down: true, Mods: input.ModCtrl}, input.KeyEvent{Key: input.KeyA, Mods: input.ModCtrl})
	g.d.Type("x")
	g.waitInput("\x01x")
}
