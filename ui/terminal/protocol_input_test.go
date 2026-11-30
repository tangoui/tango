package terminal

import (
	"testing"

	"github.com/tangoui/tango/ui/input"
)

func TestProtocolInputRouting(t *testing.T) {
	g := newViewRig(t, 250, 120, nil)
	g.term.feed([]byte("\x1b[>31u"))
	v := g.term.Lock()
	events := []input.Event{
		input.KeyEvent{Key: input.KeyA, Down: true, Mods: input.ModShift},
		input.TextInput{Text: "A"},
		input.KeyEvent{Key: input.KeyA, Down: false, Mods: input.ModShift},
		input.KeyEvent{Key: input.KeyTab, Down: true, Mods: input.ModCtrl},
		input.KeyEvent{Key: input.KeyTab, Down: false, Mods: input.ModCtrl},
		input.KeyEvent{Key: input.KeyE, Down: true, Mods: input.ModCtrl | input.ModAlt},
		input.TextInput{Text: "€"},
		input.TextInput{Text: "中文"},
	}
	out := g.vw.keyInput(v, events)
	g.term.Unlock()
	var wire string
	for _, effect := range out {
		wire += string(effect.send)
	}
	if wire != "\x1b[97:65;2;65u\x1b[97:65;2:3u€中文" {
		t.Fatalf("wire input = %q", wire)
	}
}
