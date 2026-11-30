package vt

import "testing"

func TestSynchronizedOutputMode(t *testing.T) {
	var replies string
	v := New(Options{Cols: 10, Rows: 3, Reply: func(b []byte) { replies += string(b) }})
	v.TakeDirty()
	v.Write([]byte("a\x1b[?2026hbc\x1b[?2026$p"))
	locked := v.Snapshot()
	if !v.Modes().SyncOutput || locked.ViewLine(0).Cells[1].Rune != 0 || v.Screen().Line(0).Cells[1].Rune != 'b' {
		t.Fatal("sync did not freeze the presentation with a live grid")
	}
	if _, all := v.TakeDirty(); !all {
		t.Fatal("presentation before sync start lacks damage")
	}
	if rows, all := v.TakeDirty(); len(rows) != 0 || all {
		t.Fatal("unpublished writes leaked damage")
	}
	v.Write([]byte("\x1b[?2026h"))
	if v.Snapshot().Version != locked.Version {
		t.Fatal("repeated start replaced presentation")
	}
	v.Write([]byte("\x1b[?2026l\x1b[?2026$p"))
	committed := v.Snapshot()
	if v.Modes().SyncOutput || committed.ViewLine(0).Cells[2].Rune != 'c' ||
		replies != "\x1b[?2026;1$y\x1b[?2026;2$y" {
		t.Fatalf("sync commit failed, modes=%+v, replies=%q", v.Modes(), replies)
	}
	v.Write([]byte("\x1b[?2026h\x1b[!p"))
	if v.Modes().SyncOutput {
		t.Fatal("DECSTR left synchronized output set")
	}
	v.Write([]byte("\x1b[?2026h\x1bc"))
	if v.Modes().SyncOutput {
		t.Fatal("RIS left synchronized output set")
	}
}
