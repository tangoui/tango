package vt

type MouseTracking uint8

const (
	MouseTrackingOff MouseTracking = iota
	MouseTrackingX10
	MouseTrackingNormal
	MouseTrackingButton
	MouseTrackingAny
)

type MouseFormat uint8

const (
	MouseFormatX10 MouseFormat = iota
	MouseFormatUTF8
	MouseFormatSGR
	MouseFormatURXVT
	MouseFormatSGRPixel
)

var mouseTrackingModes = map[int]MouseTracking{
	9: MouseTrackingX10, 1000: MouseTrackingNormal, 1002: MouseTrackingButton, 1003: MouseTrackingAny,
}

var mouseFormatModes = map[int]MouseFormat{
	1005: MouseFormatUTF8, 1006: MouseFormatSGR, 1015: MouseFormatURXVT, 1016: MouseFormatSGRPixel,
}

func (t *Terminal) mode(n int, dec bool) (bool, bool) {
	if !dec {
		switch n {
		case 4:
			return t.insertMode, true
		case 20:
			return t.newlineMode, true
		}
		return false, false
	}
	switch n {
	case 1:
		return t.modes.AppCursor, true
	case 3:
		return t.columnMode, true
	case 5:
		return t.modes.ReverseVideo, true
	case 6:
		return t.margins.origin, true
	case 7:
		return t.modes.AutoWrap, true
	case 8:
		return !t.modes.NoAutoRepeat, true
	case 12:
		return t.cursorStyle == CursorDefault || t.cursorStyle%2 == 1, true
	case 25:
		return t.modes.ShowCursor, true
	case 40:
		return t.allowColumns, true
	case 45:
		return t.reverseWrap, true
	case 47, 1047, 1049:
		return t.modes.AlternateScreen, true
	case 66:
		return t.modes.AppKeypad, true
	case 67:
		return t.modes.Backarrow, true
	case 69:
		return t.margins.horizontal, true
	case 95:
		return t.keepColumns, true
	case 1004:
		return t.modes.FocusReporting, true
	case 1007:
		return t.modes.AlternateScroll, true
	case 2004:
		return t.modes.BracketedPaste, true
	case 2026:
		return t.modes.SyncOutput, true
	}
	if tracking, ok := mouseTrackingModes[n]; ok {
		return t.modes.MouseTracking == tracking, true
	}
	if format, ok := mouseFormatModes[n]; ok {
		return t.modes.MouseFormat == format, true
	}
	return false, false
}

func (t *Terminal) setMode(n int, dec, on bool) {
	if !dec {
		switch n {
		case 4:
			t.insertMode = on
		case 20:
			t.newlineMode, t.modes.Newline = on, on
		}
		return
	}
	switch n {
	case 1:
		t.modes.AppCursor = on
	case 3:
		if t.allowColumns && t.columnMode != on {
			t.columnMode = on
			cols := 80
			if on {
				cols = 132
			}
			t.Resize(cols, t.rows)
			if !t.keepColumns {
				t.eraseDisplay(2)
			}
			t.address(0, 0)
		}
	case 5:
		if t.modes.ReverseVideo != on {
			t.modes.ReverseVideo = on
			t.markAll()
		}
	case 6:
		t.margins.origin = on
		t.address(0, 0)
	case 7:
		t.modes.AutoWrap = on
	case 8:
		t.modes.NoAutoRepeat = !on
	case 12:
		t.setCursorBlink(on)
	case 25:
		t.modes.ShowCursor = on
	case 40:
		t.allowColumns = on
	case 45:
		t.reverseWrap = on
	case 47, 1047, 1049:
		t.setAlternate(n, on)
	case 66:
		t.modes.AppKeypad = on
	case 67:
		t.modes.Backarrow = on
	case 69:
		t.margins.horizontal = on
		if !on {
			t.margins.left, t.margins.right = 0, t.cols-1
		}
	case 95:
		t.keepColumns = on
	case 1004:
		t.modes.FocusReporting = on
	case 1007:
		t.modes.AlternateScroll = on
	case 1048:
		if on {
			t.saved = t.captureCursor()
		} else {
			t.restoreCursor(t.saved)
		}
	case 2004:
		t.modes.BracketedPaste = on
	case 2026:
		if on {
			t.startSynchronizedOutput()
		} else {
			t.EndSynchronizedOutput()
		}
	default:
		if tracking, ok := mouseTrackingModes[n]; ok {
			if on {
				t.modes.MouseTracking = tracking
			} else if t.modes.MouseTracking == tracking {
				t.modes.MouseTracking = MouseTrackingOff
			}
		}
		if format, ok := mouseFormatModes[n]; ok {
			if on {
				t.modes.MouseFormat = format
			} else if t.modes.MouseFormat == format {
				t.modes.MouseFormat = MouseFormatX10
			}
		}
	}
}

func (t *Terminal) saveModes(p *Params, save bool) {
	for i := range p.Len() {
		n := p.Get(i, 0)
		if save {
			if v, known := t.mode(n, true); known {
				if t.savedModes == nil {
					t.savedModes = make(map[int]bool)
				}
				t.savedModes[n] = v
			}
		} else if value, ok := t.savedModes[n]; ok {
			t.setMode(n, true, value)
		}
	}
}

func (t *Terminal) softReset() {
	t.EndSynchronizedOutput()
	t.modes.AppCursor = false
	t.modes.AppKeypad = false
	t.modes.ShowCursor = true
	t.modes.AutoWrap = true
	t.modes.Backarrow = false
	t.insertMode, t.newlineMode, t.modes.Newline = false, false, false
	t.resetMargins()
	t.charset = charsetState{}
	t.setPen(Style{})
	t.saved = savedCursor{autoWrap: true}
	t.pending = false
}
