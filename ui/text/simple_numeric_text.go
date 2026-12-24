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

// Keep table construction out of first frames and short interactive bursts.
// The table is an optional hot-path cache, while ordinary shaping remains
// exact and allocation-bounded for every initial label.
const numericTableWarmup = 1 << 20

func warmNumericTableForTest(st Style, lang string, version int) {
	k := numericFaceKey{st, lang, version}
	v, ok := numericFaceFor(st, lang, version)
	if !ok {
		return
	}
	v.uses = numericTableWarmup
	numericFaces[k] = v
	numericTableFor(st, lang, version)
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
