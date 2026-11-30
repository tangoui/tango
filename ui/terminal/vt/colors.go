package vt

import (
	"bytes"
	"strconv"
)

// Colors contains RGB values for the terminal palette and default colors.
// ColorDefault denotes an inherited slot in an override set.
type Colors struct {
	Palette                        [256]Color
	Foreground, Background, Cursor Color
}

// SetBaseColors sets the colors used by OSC queries when a slot has no override.
func (t *Terminal) SetBaseColors(colors Colors) { t.baseColors = &colors }

// ColorOverrides copies the current overrides. Zero slots inherit base values.
func (t *Terminal) ColorOverrides() Colors {
	if t.colorOverrides == nil {
		return Colors{}
	}
	return *t.colorOverrides
}

var defaultColors = func() Colors {
	c := Colors{Foreground: RGBColor(255, 255, 255), Background: RGBColor(0, 0, 0), Cursor: RGBColor(255, 255, 255)}
	ansi := [16]uint32{0x2e3436, 0xcc0000, 0x4e9a06, 0xc4a000, 0x3465a4, 0x75507b, 0x06989a, 0xd3d7cf,
		0x555753, 0xef2929, 0x8ae234, 0xfce94f, 0x729fcf, 0xad7fa8, 0x34e2e2, 0xeeeeec}
	for i, v := range ansi {
		c.Palette[i] = RGBColor(byte(v>>16), byte(v>>8), byte(v))
	}
	level := [6]uint8{0, 95, 135, 175, 215, 255}
	for i := range 216 {
		c.Palette[i+16] = RGBColor(level[i/36], level[i/6%6], level[i%6])
	}
	for i := range 24 {
		g := uint8(8 + i*10)
		c.Palette[i+232] = RGBColor(g, g, g)
	}
	return c
}()

func (c *Colors) dynamic(slot int) *Color {
	switch slot {
	case 10:
		return &c.Foreground
	case 11:
		return &c.Background
	default:
		return &c.Cursor
	}
}

func (t *Terminal) oscColors(command string, arg []byte) {
	c := t.ColorOverrides()
	before := c
	base := t.baseColors
	if base == nil {
		base = &defaultColors
	}
	switch command {
	case "4":
		for len(arg) > 0 {
			index, rest, more := bytes.Cut(arg, []byte(";"))
			if !more {
				break
			}
			value, rest, _ := bytes.Cut(rest, []byte(";"))
			arg = rest
			if i, ok := paletteIndex(index); ok {
				t.oscColorValue(4, i, &c.Palette[i], base.Palette[i], value)
			}
		}
	case "104":
		if len(arg) == 0 {
			clear(c.Palette[:])
		}
		for len(arg) > 0 {
			index, rest, _ := bytes.Cut(arg, []byte(";"))
			arg = rest
			if i, ok := paletteIndex(index); ok {
				c.Palette[i] = 0
			}
		}
	case "10", "11", "12":
		slot := 10 + int(command[1]-'0')
		for ; slot <= 12 && len(arg) > 0; slot++ {
			value, rest, _ := bytes.Cut(arg, []byte(";"))
			t.oscColorValue(slot, -1, c.dynamic(slot), *base.dynamic(slot), value)
			arg = rest
		}
	case "110", "111", "112":
		if len(arg) == 0 {
			*c.dynamic(10 + int(command[2]-'0')) = 0
		}
	}
	if c != before {
		t.colorOverrides = &c
		t.markAll()
	}
}

func paletteIndex(s []byte) (int, bool) {
	if len(s) == 0 || len(s) > 3 {
		return 0, false
	}
	n, err := strconv.ParseUint(string(s), 10, 8)
	return int(n), err == nil
}

func (t *Terminal) oscColorValue(slot, index int, override *Color, base Color, value []byte) {
	if bytes.Equal(value, []byte("?")) {
		if *override != 0 {
			base = *override
		}
		if base.Kind() != ColorRGB || t.reply == nil {
			return
		}
		t.buf = strconv.AppendInt(append(t.buf[:0], "\x1b]"...), int64(slot), 10)
		if index >= 0 {
			t.buf = strconv.AppendInt(append(t.buf, ';'), int64(index), 10)
		}
		t.buf = append(t.buf, ";rgb:"...)
		r, g, b := base.RGB()
		for i, component := range [...]byte{r, g, b} {
			if i > 0 {
				t.buf = append(t.buf, '/')
			}
			const hex = "0123456789abcdef"
			hi, lo := hex[component>>4], hex[component&15]
			t.buf = append(t.buf, hi, lo, hi, lo)
		}
		t.sendReply(append(t.buf, '\x1b', '\\'))
		return
	}
	if c, ok := parseOSCColor(value); ok {
		*override = c
	}
}

func parseOSCColor(s []byte) (Color, bool) {
	var fields [3][]byte
	hex, legacy := bytes.CutPrefix(s, []byte("#"))
	if legacy {
		if len(hex)%3 != 0 || len(hex) < 3 || len(hex) > 12 {
			return 0, false
		}
		n := len(hex) / 3
		fields = [3][]byte{hex[:n], hex[n : 2*n], hex[2*n:]}
	} else if rgb, ok := bytes.CutPrefix(s, []byte("rgb:")); ok {
		r, rest, first := bytes.Cut(rgb, []byte("/"))
		g, b, second := bytes.Cut(rest, []byte("/"))
		if !first || !second {
			return 0, false
		}
		fields = [3][]byte{r, g, b}
	} else {
		return 0, false
	}
	var rgb [3]byte
	for i, field := range fields {
		if len(field) == 0 || len(field) > 4 {
			return 0, false
		}
		n, err := strconv.ParseUint(string(field), 16, 16)
		if err != nil {
			return 0, false
		}
		if legacy {
			// X11's # notation places the digits in the high bits.
			rgb[i] = byte((n << (16 - 4*len(field))) >> 8)
		} else {
			maxValue := uint64(1)<<(4*len(field)) - 1
			rgb[i] = byte((n*255 + maxValue/2) / maxValue)
		}
	}
	return RGBColor(rgb[0], rgb[1], rgb[2]), true
}
