package vt

import (
	"github.com/tangoui/tango/ui/input"
	"strconv"
	"unicode"
)

// KittyFlags are the keyboard protocol progressive enhancement bits.
type KittyFlags uint8

const (
	KittyDisambiguate KittyFlags = 1 << iota
	KittyReportEvents
	KittyAlternateKeys
	KittyAllKeys
	KittyAssociatedText
)

const kittyMask = KittyDisambiguate | KittyReportEvents | KittyAlternateKeys | KittyAllKeys | KittyAssociatedText

type kittyState struct {
	active KittyFlags
	stack  [16]KittyFlags
	depth  int
}

func (t *Terminal) kittySequence(p *Params, private byte) {
	if p.Len() > 1 && private != '=' || p.Len() > 2 {
		return
	}
	state := &t.kittyPrimary
	if t.modes.AlternateScreen {
		state = &t.kittyAlternate
	}
	flags := KittyFlags(p.Get(0, 0)) & kittyMask
	switch private {
	case '?':
		if p.Len() == 0 {
			t.replyNumbers("\x1b[?", 'u', int(state.active))
		}
	case '>':
		if state.depth == len(state.stack) {
			copy(state.stack[:], state.stack[1:])
			state.depth--
		}
		state.stack[state.depth] = state.active
		state.depth++
		state.active = flags
	case '<':
		pop := p.Get(0, 1)
		if pop > state.depth {
			state.active, state.depth = 0, 0
		} else if state.depth != 0 {
			state.depth -= pop
			state.active = state.stack[state.depth]
		}
	case '=':
		switch p.Get(1, 1) {
		case 1:
			state.active = flags
		case 2:
			state.active |= flags
		case 3:
			state.active &^= flags
		}
	}
	t.modes.KittyKeys = state.active
}

// EncodeKeyWithText encodes a key and its associated committed text.
// Text is included in the escape sequence when the application requested it.
func EncodeKeyWithText(ev input.KeyEvent, text string, m Modes) ([]byte, bool) {
	if ev.Down && ev.Repeat && m.NoAutoRepeat {
		return nil, false
	}
	if m.KittyKeys != 0 {
		return encodeKitty(ev, text, m)
	}
	if m.ModifyOtherKeys != 0 {
		if b, ok := encodeModifyOtherKeys(ev, m.ModifyOtherKeys); ok {
			return b, true
		}
	}
	return encodeLegacyKey(ev, m)
}

func encodeModifyOtherKeys(ev input.KeyEvent, mode uint8) ([]byte, bool) {
	if !ev.Down || ev.Mods == 0 || ev.Mods.Has(input.ModMeta) {
		return nil, false
	}
	code := ev.Key.Rune()
	switch ev.Key {
	case input.KeyEnter:
		code = 13
	case input.KeyTab:
		code = 9
	case input.KeyEscape:
		code = 27
	case input.KeyBackspace:
		code = 127
	}
	if code == 0 || mode == 1 && (ev.Mods == input.ModShift || ev.Mods == input.ModCtrl && code >= 'a' && code <= 'z') {
		return nil, false
	}
	if ev.Mods == input.ModShift && code >= 32 && code < 127 {
		return nil, false
	}
	if ev.Mods.Has(input.ModShift) {
		if shifted := shiftedKey(code); shifted != 0 {
			code = shifted
		}
	}
	b := strconv.AppendInt([]byte("\x1b[27;"), int64(modParam(ev.Mods)), 10)
	b = strconv.AppendInt(append(b, ';'), int64(code), 10)
	return append(b, '~'), true
}

var kittyKeyCodes = map[input.Key]int{
	input.KeyEnter: 13, input.KeyTab: 9, input.KeyBackspace: 127, input.KeyEscape: 27,
	input.KeyNumpadDecimal: 57409, input.KeyNumpadDivide: 57410, input.KeyNumpadMultiply: 57411,
	input.KeyNumpadSubtract: 57412, input.KeyNumpadAdd: 57413, input.KeyNumpadEnter: 57414,
	input.KeyShiftLeft: 57441, input.KeyCtrlLeft: 57442, input.KeyAltLeft: 57443, input.KeyMetaLeft: 57444,
	input.KeyShiftRight: 57447, input.KeyCtrlRight: 57448, input.KeyAltRight: 57449, input.KeyMetaRight: 57450,
}

func encodeKitty(ev input.KeyEvent, text string, m Modes) ([]byte, bool) {
	flags := m.KittyKeys
	all := flags&KittyAllKeys != 0
	events := flags&KittyReportEvents != 0
	if !ev.Down && !events {
		return nil, false
	}
	event := 1
	if !ev.Down {
		event = 3
	} else if ev.Repeat && events {
		event = 2
	}
	if !ev.Down {
		text = ""
	}
	mods := max(modParam(ev.Mods), 1)
	final := byte('u')
	code := kittyKeyCodes[ev.Key]
	if ev.Key >= input.KeyNumpad0 && ev.Key <= input.KeyNumpad9 {
		code = 57399 + int(ev.Key-input.KeyNumpad0)
	}
	if key, ok := csiKeys[ev.Key]; ok {
		if !all && flags&KittyDisambiguate == 0 && event == 1 {
			return encodeLegacyKey(ev, m)
		}
		code, final = key.n, key.final
		if ev.Key == input.KeyF3 {
			code, final = 13, '~'
		}
	} else {
		printable := code == 0
		if printable {
			code = int(ev.Key.Rune())
		}
		if code == 0 || !all && ev.Key.Modifier() != 0 {
			return nil, false
		}
		if !all {
			basic := ev.Key == input.KeyEnter || ev.Key == input.KeyTab || ev.Key == input.KeyBackspace
			if basic && (!ev.Down || ev.Mods == 0) {
				return encodeLegacyKey(ev, m)
			}
			if flags&KittyDisambiguate == 0 {
				return encodeLegacyKey(ev, m)
			}
			if printable && ev.Mods&(input.ModCtrl|input.ModAlt|input.ModMeta) == 0 {
				return nil, false
			}
		}
	}
	b := strconv.AppendInt([]byte("\x1b["), int64(code), 10)
	if final == 'u' && flags&KittyAlternateKeys != 0 && ev.Mods.Has(input.ModShift) {
		if shifted := shiftedKey(rune(code)); shifted != 0 {
			b = strconv.AppendInt(append(b, ':'), int64(shifted), 10)
		}
	}
	var hasText bool
	if all && flags&KittyAssociatedText != 0 {
		for _, r := range text {
			if !unicode.IsControl(r) {
				hasText = true
				break
			}
		}
	}
	if mods != 1 || event != 1 || hasText {
		b = strconv.AppendInt(append(b, ';'), int64(mods), 10)
	}
	if event != 1 {
		b = append(b, ':', byte('0'+event))
	}
	if hasText {
		separator := byte(';')
		for _, r := range text {
			if unicode.IsControl(r) {
				continue
			}
			b = strconv.AppendInt(append(b, separator), int64(r), 10)
			separator = ':'
		}
	}
	return append(b, final), true
}

func shiftedKey(r rune) rune {
	if r >= 'a' && r <= 'z' {
		return r - 'a' + 'A'
	}
	return rune(shiftedUS[r])
}
