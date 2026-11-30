package vt

import (
	"strconv"
	"unicode/utf8"

	"github.com/tangoui/tango/ui/input"
)

type MouseAction uint8

const (
	MousePress MouseAction = iota
	MouseRelease
	MouseMove
	MouseWheelUp
	MouseWheelDown
	MouseWheelLeft
	MouseWheelRight
)

// MouseEvent uses zero-based grid coordinates and physical pixels
// relative to the terminal content area.
type MouseEvent struct {
	Action         MouseAction
	Button         input.Button
	ButtonDown     bool
	Modifiers      input.Modifiers
	Col, Row       int
	PixelX, PixelY int
}

// EncodeMouse returns the report for an event allowed by the active
// tracking mode and coordinate format.
func EncodeMouse(event MouseEvent, modes Modes) ([]byte, bool) {
	tracking := modes.MouseTracking
	if tracking == MouseTrackingOff || event.Action > MouseWheelRight ||
		tracking == MouseTrackingX10 && event.Action != MousePress {
		return nil, false
	}
	if event.Action == MouseMove && tracking < MouseTrackingAny &&
		(tracking != MouseTrackingButton || !event.ButtonDown) {
		return nil, false
	}
	x, y := event.Col, event.Row
	format := modes.MouseFormat
	if format == MouseFormatSGRPixel {
		x, y = event.PixelX, event.PixelY
	}
	if x < 0 || y < 0 || x >= 1<<31-1 || y >= 1<<31-1 {
		return nil, false
	}
	x, y = x+1, y+1
	code := 0
	switch event.Button {
	case input.ButtonMiddle:
		code = 1
	case input.ButtonRight:
		code = 2
	}
	sgr := format == MouseFormatSGR || format == MouseFormatSGRPixel
	final := byte('M')
	switch event.Action {
	case MouseRelease:
		if sgr {
			final = 'm'
		} else {
			code = 3
		}
	case MouseMove:
		if !event.ButtonDown {
			code = 3
		}
		code |= 32
	case MouseWheelUp, MouseWheelDown, MouseWheelLeft, MouseWheelRight:
		code = 64 + int(event.Action-MouseWheelUp)
	}
	if tracking != MouseTrackingX10 {
		if event.Modifiers.Has(input.ModShift) {
			code |= 4
		}
		if event.Modifiers.Has(input.ModAlt) {
			code |= 8
		}
		if event.Modifiers.Has(input.ModCtrl) {
			code |= 16
		}
	}
	switch format {
	case MouseFormatX10:
		if x > 223 || y > 223 {
			return nil, false
		}
		return []byte{0x1b, '[', 'M', byte(code + 32), byte(x + 32), byte(y + 32)}, true
	case MouseFormatUTF8:
		if x > 2015 || y > 2015 {
			return nil, false
		}
		b := []byte{0x1b, '[', 'M', byte(code + 32)}
		b = utf8.AppendRune(b, rune(x+32))
		return utf8.AppendRune(b, rune(y+32)), true
	case MouseFormatSGR, MouseFormatSGRPixel, MouseFormatURXVT:
		b := []byte{0x1b, '['}
		if sgr {
			b = append(b, '<')
		} else {
			code += 32
		}
		b = strconv.AppendInt(b, int64(code), 10)
		b = strconv.AppendInt(append(b, ';'), int64(x), 10)
		b = strconv.AppendInt(append(b, ';'), int64(y), 10)
		return append(b, final), true
	default:
		return nil, false
	}
}

// EncodeFocus encodes a focus transition when DEC mode 1004 is enabled.
func EncodeFocus(focused bool, modes Modes) []byte {
	if !modes.FocusReporting {
		return nil
	}
	if focused {
		return []byte("\x1b[I")
	}
	return []byte("\x1b[O")
}
