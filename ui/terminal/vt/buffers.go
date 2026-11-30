package vt

// screenCursor is the live cursor and the save slots of an inactive screen.
type screenCursor struct {
	x, y       int
	pending    bool
	saved      savedCursor
	scoX, scoY int
}

func (t *Terminal) cursorOfScreen() screenCursor {
	return screenCursor{
		x: t.cx, y: t.cy, pending: t.pending, saved: t.saved,
		scoX: t.scoX, scoY: t.scoY,
	}
}

func (t *Terminal) loadScreenCursor(c screenCursor) {
	t.cx, t.cy, t.pending, t.saved = c.x, c.y, c.pending, c.saved
	t.scoX, t.scoY = c.scoX, c.scoY
}

func (t *Terminal) captureCursor() savedCursor {
	return savedCursor{
		x: t.cx, y: t.cy, pending: t.pending, pen: t.pen, charset: t.charset,
		autoWrap: t.modes.AutoWrap, origin: t.margins.origin,
	}
}

func (t *Terminal) restoreCursor(c savedCursor) {
	t.cy = min(c.y, t.rows-1)
	t.cx = min(c.x, t.rowRight())
	t.pending = c.pending && c.x == t.printRight()
	t.setPen(c.pen)
	t.charset = c.charset
	t.modes.AutoWrap = c.autoWrap
	t.margins.origin = c.origin
}

func (t *Terminal) setAlternate(mode int, on bool) {
	if t.modes.AlternateScreen == on {
		// Repeated entry neither clears the live screen nor overwrites the
		// original save point. Resetting on the main screen is idempotent.
		return
	}
	if on {
		if t.alternate == nil {
			t.alternate = NewScreen(t.cols, t.rows, 0)
		}
		if mode == 1049 {
			t.altSave = t.captureCursor()
			t.altSaved = true
			t.alternate.reset()
			t.inactiveCursor = screenCursor{saved: savedCursor{autoWrap: true}}
		}
		t.s = t.alternate
	} else {
		if mode == 1047 {
			t.alternate.reset()
		}
		t.s = t.primary
	}
	prev := t.cursorOfScreen()
	t.loadScreenCursor(t.inactiveCursor)
	t.inactiveCursor = prev
	if !on {
		if mode == 1049 && t.altSaved {
			t.restoreCursor(t.altSave)
		}
		t.altSaved = false
	}
	t.modes.AlternateScreen = on
	t.modes.KittyKeys = t.kittyPrimary.active
	if on {
		t.modes.KittyKeys = t.kittyAlternate.active
	}
	t.penOK = false
	t.joinable = false
	t.layoutVersion++
	t.markAll()
}

func resizeScreenCursor(s *Screen, cursor screenCursor, cols, rows int) screenCursor {
	if cursor.pending {
		cursor.x++
	}
	if cursor.saved.pending {
		cursor.saved.x++
	}
	cursor.y = s.resize(cols, rows, cursor.y)
	cursor.x, cursor.pending = min(cursor.x, cols-1), false
	cursor.saved.x, cursor.saved.y = min(cursor.saved.x, cols-1), min(cursor.saved.y, rows-1)
	cursor.saved.pending = false
	cursor.scoX, cursor.scoY = min(cursor.scoX, cols-1), min(cursor.scoY, rows-1)
	return cursor
}
