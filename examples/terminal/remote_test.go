package main

import (
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/terminal"
)

func TestRemoteDemo(t *testing.T) {
	conn, err := newRemoteDemo()
	if err != nil {
		t.Fatal(err)
	}
	visible := make(chan struct{}, 1)
	term, err := terminal.NewRemote(terminal.Options{Conn: conn}, terminal.RemoteOptions{
		OnReplayError: func(err error) { t.Error(err) },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Start(70, 17, func() {
		select {
		case visible <- struct{}{}:
		default:
		}
	})
	wait := func(text string, cols int) {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			snap := term.Snapshot()
			var found strings.Builder
			for y := 0; y < snap.Height; y++ {
				for _, cell := range snap.ViewLine(y).Cells {
					found.WriteRune(cell.Rune)
				}
			}
			if snap.Cols == cols && strings.Contains(found.String(), text) {
				return
			}
			select {
			case <-visible:
			case <-deadline:
				t.Fatalf("screen %dx%d did not show %q at width %d", snap.Cols, snap.Height, text, cols)
			}
		}
	}
	wait("Type text. Enter toggles", 48)
	wait("Daemon history restored", 48)
	if !term.Snapshot().Modes.BracketedPaste {
		t.Fatal("live output did not enable bracketed paste")
	}
	term.Resize(70, 17, 700, 340)
	term.Send([]byte("echo\r"))
	wait("echo", 120)
	conn.mu.Lock()
	viewport := conn.viewport
	conn.mu.Unlock()
	if viewport != [4]int{70, 17, 700, 340} {
		t.Fatalf("reported viewport %v", viewport)
	}
	closed := make(chan error, 1)
	go func() { closed <- term.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not unblock ReadUpdate")
	}
}
