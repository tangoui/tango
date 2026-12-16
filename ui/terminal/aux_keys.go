package terminal

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/internal/scopewake"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/terminal/vt"
)

var auxiliaryKeys = [...]struct {
	label, accessible string
	key               input.Key
}{
	{"Esc", "Esc", input.KeyEscape}, {"Tab", "Tab", input.KeyTab},
	{"Ctrl", "Ctrl", input.KeyCtrlLeft},
	{"←", "Left arrow", input.KeyLeft}, {"↑", "Up arrow", input.KeyUp},
	{"↓", "Down arrow", input.KeyDown}, {"→", "Right arrow", input.KeyRight},
}

// ViewWithAuxKeys adds a row for keys commonly missing from mobile keyboards.
// Ctrl applies to the next supported terminal key or committed character.
func ViewWithAuxKeys(c *ui.Context, t *Terminal) *ViewW {
	var w *ViewW
	ui.Column(c, func() {
		var ctrl *bool
		var pressed input.Key
		ui.Row(c, func() {
			for _, key := range auxiliaryKeys {
				b := ui.Button(c, key.label).Small().A11yLabel(key.accessible)
				if key.key == input.KeyCtrlLeft {
					ctrl = scopewake.State[bool](c, b.ID(), nil)
					states := a11y.Toggleable
					if *ctrl {
						b.Primary()
						states |= a11y.Pressed
					}
					c.Semantics(b.ID(), a11y.RoleButton, key.accessible, states)
				}
				if b.Clicked() {
					pressed = key.key
				}
			}
		}, layout.Gap(4))
		w = View(c, t)
		w.vs.auxCtrl = ctrl
		if pressed == input.KeyUnknown {
			return
		}
		switch pressed {
		case input.KeyCtrlLeft:
			*ctrl = !*ctrl
		default:
			w.sendAuxKey(pressed)
		}
		c.SetFocus(w.Box().ID())
	}, layout.Grow(1))
	return w
}

func (w *ViewW) sendAuxKey(key input.Key) {
	v := w.t.Lock()
	m := v.Modes()
	ev := input.KeyEvent{Key: key, Down: true}
	if *w.vs.auxCtrl {
		ev.Mods = input.ModCtrl
		*w.vs.auxCtrl = false
	}
	if b, ok := vt.EncodeKey(ev, m); ok {
		w.t.sendInputLocked(b, false)
		w.toLive(v.Screen())
		w.vs.sel.clear()
	}
	ev.Down = false
	if b, ok := vt.EncodeKey(ev, m); ok {
		w.t.sendInputLocked(b, false)
	}
	w.t.Unlock()
	scopewake.Touch(w.c)
}
