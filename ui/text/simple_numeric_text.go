package text

import "unicode/utf8"

// simpleNumericText reports whether s is a short number label (digits, '.',
// '-', '+'), the text simpleNumericLayout handles.
func simpleNumericText(s string) bool {
	if s == "" || len(s) > 31 || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r == '.' || r == '-' || r == '+') {
			return false
		}
	}
	return true
}

// numericFaceKey identifies the numeric face of a style (numericFaces).
type numericFaceKey struct {
	st      Style
	lang    string
	version int
}

// A numeric table costs a few hundred shapings to build and verify, so it is
// built only for a style that keeps shaping new numbers, and a little at a
// time: after numericTableWarmup labels, every further label of the style that
// takes the general path also runs numericTableSteps build steps. A page that
// shows a few numbers never pays for a table, and no single label pays for all
// of it.
// Where a whole table costs about as much as a few labels (CoreText, which
// verifies it with a couple of long lines), numericTableWarmup is low.
const numericTableSteps = 2

// grow counts one label shaped without the table and runs the next build
// steps once the style is warm.
func (t *numericGlyphTable) grow(start func() *numericBuild) {
	if t.done {
		return
	}
	if t.uses < numericTableWarmup {
		t.uses++
		return
	}
	if t.build == nil {
		t.build = start()
	}
	for range numericTableSteps {
		if t.build.step() {
			*t = t.build.t
			t.done, t.build = true, nil
			return
		}
	}
}

// warmNumericTableForTest builds the table of a style now. The caller may
// hold mu.
func warmNumericTableForTest(st Style, lang string, version int) {
	for range 2000 {
		v, ok := numericTableFor(st, lang, version)
		if v.table == nil || v.table.done || !ok && v.face == nil {
			return
		}
	}
	panic("numeric table never finished")
}

// numericChars are the runes simpleNumericText accepts; numericIndex maps a
// rune to its slot in numericGlyphTable.
const numericChars = "0123456789.-+"

func numericIndex(r rune) int {
	switch {
	case r >= '0' && r <= '9':
		return int(r - '0')
	case r == '.':
		return 10
	case r == '-':
		return 11
	case r == '+':
		return 12
	}
	return -1
}
