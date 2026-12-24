package text

import (
	"math"
	"strconv"
	"unicode/utf8"

	"github.com/tangoui/tango/ui/paint"
)

const (
	asciiFirst       = byte(' ')
	asciiLast        = byte('~')
	asciiAlphabetLen = int(asciiLast-asciiFirst) + 1
	asciiTripleSlots = 2048
	// asciiTripleMax contexts fill the table: it starts over then, as an
	// application that shows ever new text would otherwise end with a table
	// that learns nothing and is searched to the end on every label. Forgotten
	// contexts are unknown, which is always right; glyphs and pairs found
	// unusable stay so.
	asciiTripleMax = asciiTripleSlots * 3 / 4
)

type asciiPathState struct {
	version int
	fonts   map[asciiFontKey]*asciiFont
}

type asciiFontKey struct {
	family string
	mono   bool
	weight Weight
	italic bool
}

type asciiFont struct {
	fm      *fontmap
	primary *Face
	learn   map[asciiLearnKey]*asciiLearn
}

type asciiLearnKey struct {
	sizeBits uint32
	lang     string
}

type asciiPairLearn struct {
	state uint8
	adv   float32
}

type asciiTripleLearn struct {
	key   uint32
	state uint8
}

type asciiLearn struct {
	gid       [asciiAlphabetLen]uint32
	glyph     [asciiAlphabetLen]uint8
	baseState [asciiAlphabetLen]uint8
	baseAdv   [asciiAlphabetLen]float32
	pairs     [asciiAlphabetLen * asciiAlphabetLen]asciiPairLearn
	triples   [asciiTripleSlots]asciiTripleLearn
	tripleN   int                     // triples in use
	digits    map[uint32]*asciiDigits // contexts of one or two digits, by template
	mapped    bool                    // gid and glyph read (mapGlyphs)
	seeded    bool                    // digits copied from the style's numeric table
	disabled  bool
}

// asciiDigits are the contexts of one template, a triple whose one or two
// digits are abstracted (" DD", "w D"), by the value of its digits: labels
// that count show most of them, which would crowd out asciiLearn.triples.
type asciiDigits struct {
	misses uint8 // up to asciiTemplateMisses: see learnDigits
	state  [100]uint8
}

// asciiTemplatesMax bounds the templates a slot remembers; like the triples
// they start over when there are more.
const asciiTemplatesMax = 256

// asciiTemplateMisses is how many labels miss a template before all its
// values are learned: the line that does costs about a label or two, too
// much for the numbers a page shows once.
const asciiTemplateMisses = 4

// asciiTemplate abstracts the digits of a triple: the template's key, how
// many digits it has and their value.
func asciiTemplate(a, b, c byte) (key uint32, digits, value int) {
	t := [3]byte{a, b, c}
	for i, x := range t {
		if x >= '0' && x <= '9' {
			value = value*10 + int(x-'0')
			t[i] = '0'
			digits++
		}
	}
	return asciiTripleKey(t[0], t[1], t[2]), digits, value
}

// template returns the slot of a digit template.
func (l *asciiLearn) template(key uint32) *asciiDigits {
	d := l.digits[key]
	if d == nil {
		if l.digits == nil || len(l.digits) >= asciiTemplatesMax {
			l.digits = map[uint32]*asciiDigits{}
		}
		d = &asciiDigits{}
		l.digits[key] = d
	}
	return d
}

var asciiPath asciiPathState

func asciiState(version int) *asciiPathState {
	if asciiPath.fonts == nil || asciiPath.version != version {
		asciiPath = asciiPathState{version: version, fonts: map[asciiFontKey]*asciiFont{}}
	}
	return &asciiPath
}

func asciiFontFor(version int, st Style) *asciiFont {
	p := asciiState(version)
	k := asciiFontKey{st.FontFamily, st.Mono, st.Weight, st.Italic}
	if f := p.fonts[k]; f != nil {
		return f
	}
	chain, preferred := reg.chainFor(st)
	fm := &fontmap{chain: chain, preferred: preferred, w: st.Weight, italic: st.Italic}
	if len(chain) > 0 {
		fm.eng = reg.engineFallback()
	}
	f := &asciiFont{fm: fm, primary: fm.primary(), learn: map[asciiLearnKey]*asciiLearn{}}
	if len(p.fonts) >= 32 {
		clear(p.fonts)
	}
	p.fonts[k] = f
	return f
}

func asciiLearnFor(version int, st Style, lang string) (*asciiFont, *asciiLearn) {
	f := asciiFontFor(version, st)
	if f.primary == nil {
		return f, nil
	}
	k := asciiLearnKey{math.Float32bits(st.Size), lang}
	if l := f.learn[k]; l != nil {
		return f, l
	}
	l := &asciiLearn{}
	if len(f.learn) >= 8 {
		clear(f.learn)
	}
	f.learn[k] = l
	return f, l
}

func asciiExistingLearn(version int, st Style, lang string) (*asciiFont, *asciiLearn) {
	p := asciiState(version)
	k := asciiFontKey{st.FontFamily, st.Mono, st.Weight, st.Italic}
	f := p.fonts[k]
	if f == nil {
		return nil, nil
	}
	l := f.learn[asciiLearnKey{math.Float32bits(st.Size), lang}]
	return f, l
}

func asciiCandidate(s string, st Style, opt Options) bool {
	if s == "" || len(s) > 64 || st.LetterSpacing != 0 || opt.Ellipsis || opt.MaxLines != 0 ||
		opt.Direction == DirRTL || !utf8.ValidString(s) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < asciiFirst || s[i] > asciiLast {
			return false
		}
	}
	return true
}

func asciiIndex(b byte) int { return int(b - asciiFirst) }

func asciiPairIndex(a, b byte) int { return asciiIndex(a)*asciiAlphabetLen + asciiIndex(b) }

func asciiTripleKey(a, b, c byte) uint32 {
	return uint32(asciiIndex(a)+1)<<14 | uint32(asciiIndex(b)+1)<<7 | uint32(asciiIndex(c)+1)
}

func asciiTripleSlot(key uint32) int {
	key ^= key >> 13
	key *= 0x9e3779b1
	return int(key & (asciiTripleSlots - 1))
}

func (l *asciiLearn) tripleState(a, b, c byte) uint8 {
	key, digits, value := asciiTemplate(a, b, c)
	if digits == 1 || digits == 2 {
		if d := l.digits[key]; d != nil {
			return d.state[value]
		}
		return 0
	}
	key = asciiTripleKey(a, b, c)
	for n, i := 0, asciiTripleSlot(key); n < asciiTripleSlots; n, i = n+1, (i+1)&(asciiTripleSlots-1) {
		e := &l.triples[i]
		if e.state == 0 {
			return 0
		}
		if e.key == key {
			return e.state
		}
	}
	return 2
}

func (l *asciiLearn) setTriple(a, b, c byte) {
	l.setTripleState(a, b, c, 1)
}

func (l *asciiLearn) setTripleState(a, b, c byte, state uint8) {
	key, digits, value := asciiTemplate(a, b, c)
	if digits == 1 || digits == 2 {
		if d := l.template(key); d.state[value] != 2 {
			d.state[value] = state
		}
		return
	}
	key = asciiTripleKey(a, b, c)
	if l.tripleN >= asciiTripleMax && l.tripleState(a, b, c) == 0 {
		clear(l.triples[:])
		l.tripleN = 0
	}
	for n, i := 0, asciiTripleSlot(key); n < asciiTripleSlots; n, i = n+1, (i+1)&(asciiTripleSlots-1) {
		e := &l.triples[i]
		if e.state == 0 {
			e.key, e.state = key, state
			l.tripleN++
			return
		}
		if e.key == key {
			if e.state != 2 {
				e.state = state
			}
			return
		}
	}
}

func (l *asciiLearn) markBad(s string, pos int) {
	if pos < 0 || pos >= len(s) {
		return
	}
	idx := asciiIndex(s[pos])
	l.glyph[idx] = 2
	if pos == len(s)-1 {
		l.baseState[idx] = 2
	}
	if pos > 0 {
		l.pairs[asciiPairIndex(s[pos-1], s[pos])].state = 2
	}
	if pos+1 < len(s) {
		l.pairs[asciiPairIndex(s[pos], s[pos+1])].state = 2
	}
	for start := max(0, pos-2); start <= min(pos, len(s)-3); start++ {
		l.setTripleState(s[start], s[start+1], s[start+2], 2)
	}
}

func (l *asciiLearn) complete(s string, numericReady bool) bool {
	if l.disabled {
		return false
	}
	for i := 0; i < len(s); i++ {
		idx := asciiIndex(s[i])
		if l.glyph[idx] != 1 || i == len(s)-1 && l.baseState[idx] != 1 {
			return false
		}
		if i+1 < len(s) && l.pairs[asciiPairIndex(s[i], s[i+1])].state != 1 {
			return false
		}
		if i+2 < len(s) && l.tripleState(s[i], s[i+1], s[i+2]) != 1 {
			if !numericReady || !asciiNumericTriple(s[i], s[i+1], s[i+2]) || l.tripleState(s[i], s[i+1], s[i+2]) == 2 {
				return false
			}
		}
	}
	return true
}

func asciiNumericTriple(a, b, c byte) bool {
	return asciiDigit(a) && asciiDigit(b) && asciiDigit(c)
}

// mapGlyphs reads the character map's glyphs of the printable ASCII runes;
// unmapped ones are marked unusable.
func (l *asciiLearn) mapGlyphs(face *Face, size float32) {
	l.mapped = true
	gids, ok := asciiGlyphs(face, size)
	if !ok {
		l.disabled = true
		return
	}
	for i, g := range gids {
		l.gid[i], l.glyph[i] = g, 1
		if g == 0 {
			l.glyph[i] = 2
		}
	}
}

func asciiLearnLayout(version int, s string, st Style, opt Options, l *Layout) {
	if !asciiCandidate(s, st, opt) || len(l.Lines) != 1 || len(l.Glyphs) != len(s) {
		return
	}
	lang := resolveLang(st)
	f, learn := asciiLearnFor(version, st, lang)
	if learn == nil || learn.disabled {
		return
	}
	if !learn.mapped {
		learn.mapGlyphs(f.primary, st.Size)
	}
	line := l.Lines[0]
	skew := f.skew(st)
	if len(line.carets) != len(s)+1 {
		for i := range s {
			learn.markBad(s, i)
		}
		return
	}
	for i, g := range l.Glyphs {
		idx := asciiIndex(s[i])
		if learn.glyph[idx] != 1 {
			continue // unmapped, or unusable already
		}
		if l.GlyphCluster[i] != int32(i) || l.GlyphRun[i] != 0 || g.Src != f.primary || g.ID != learn.gid[idx] ||
			g.Skew != skew || !asciiNear(g.X, line.carets[i]) || !asciiNear(g.Y, line.Baseline) {
			learn.markBad(s, i)
		}
	}
	for i := range s {
		idx := asciiIndex(s[i])
		adv := line.carets[i+1] - line.carets[i]
		if i == len(s)-1 {
			if learn.baseState[idx] == 1 && !asciiNear(learn.baseAdv[idx], adv) {
				learn.baseState[idx] = 2
			} else if learn.baseState[idx] == 0 {
				learn.baseAdv[idx], learn.baseState[idx] = adv, 1
			}
		}
		if i+1 < len(s) {
			p := &learn.pairs[asciiPairIndex(s[i], s[i+1])]
			if p.state == 1 && !asciiNear(p.adv, adv) {
				p.state = 2
			} else if p.state == 0 {
				p.state, p.adv = 1, adv
			}
		}
		if i+2 < len(s) {
			learn.setTriple(s[i], s[i+1], s[i+2])
		}
	}
}

// knownButDigits reports whether digits are all that keeps s off the table.
func (l *asciiLearn) knownButDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if l.glyph[asciiIndex(s[i])] != 1 {
			return false
		}
		if asciiDigit(s[i]) {
			continue
		}
		if i+1 == len(s) {
			return l.baseState[asciiIndex(s[i])] == 1
		}
		if asciiDigit(s[i+1]) {
			continue
		}
		if l.pairs[asciiPairIndex(s[i], s[i+1])].state != 1 {
			return false
		}
		if i+2 < len(s) && !asciiDigit(s[i+2]) && l.tripleState(s[i], s[i+1], s[i+2]) != 1 {
			return false
		}
	}
	return true
}

func asciiDigit(b byte) bool { return b >= '0' && b <= '9' }

// learnDigits learns the contexts of s that hold digits for every digit at
// once: labels that count ("Row 41", "12 ms") would otherwise shape each new
// digit combination. Repeated misses of a context of two digits (" DD")
// shape one line that joins its hundred values, with those of the label's
// contexts of one digit ("w D") that were missed before; ten values do not
// pay for a line of their own. Labels whose other contexts are unknown do not
// count: they would be shaped anyway ("Inbox 3", "Drafts 12"). Only contexts
// the line really holds are learned, those across joins included, and one
// whose glyphs are not the character map's is left to the labels that show
// it. It runs before s is shaped, which the line may make unnecessary, and
// reports whether it learned anything.
func (l *asciiLearn) learnDigits(version int, f *asciiFont, s string, st Style, lang string) bool {
	if l.disabled || !l.knownButDigits(s) {
		return false
	}
	due := false
	var one [3]int // starts of contexts of one digit to learn along
	var oneOf [3]*asciiDigits
	ones := 0
	var rs []rune
	for i := 0; i+2 < len(s); i++ {
		key, digits, value := asciiTemplate(s[i], s[i+1], s[i+2])
		if digits == 3 && st.FontFamily == "" && !l.seeded {
			// Three digits come from the style's numeric table, which
			// labels of digits alone may never have built.
			numericTableFor(st, lang, version)
		}
		if digits == 0 || digits == 3 {
			continue
		}
		d := l.template(key)
		if d.misses >= asciiTemplateMisses || d.state[value] != 0 {
			continue
		}
		if digits == 1 {
			if d.misses > 0 && ones < len(one) {
				one[ones], oneOf[ones] = i, d
				ones++
			}
			d.misses = 1
			continue
		}
		if d.misses++; d.misses == asciiTemplateMisses {
			due = true
			rs = appendTemplate(rs, [3]byte{s[i], s[i+1], s[i+2]}, digits)
		}
	}
	if !due {
		return false
	}
	for k, i := range one[:ones] {
		oneOf[k].misses = asciiTemplateMisses
		rs = appendTemplate(rs, [3]byte{s[i], s[i+1], s[i+2]}, 1)
	}
	l.learnLine(f, rs, st, lang)
	return true
}

// appendTemplate appends every value of the template of t, joined.
func appendTemplate(rs []rune, t [3]byte, digits int) []rune {
	values := 10
	if digits == 2 {
		values = 100
	}
	for v := range values {
		next := []byte(strconv.Itoa(values + v))[1:] // v, zero-padded
		for _, b := range t {
			if b >= '0' && b <= '9' {
				b, next = next[0], next[1:]
			}
			rs = append(rs, rune(b))
		}
	}
	return rs
}

// learnLine shapes rs as one line and learns the contexts it holds.
func (l *asciiLearn) learnLine(f *asciiFont, rs []rune, st Style, lang string) {
	gl := shapeItems(rs, []item{{start: 0, end: len(rs), st: st, lang: lang}}, []*fontmap{f.fm}, make([]float32, len(rs)+1))
	if len(gl) != len(rs) {
		return
	}
	good := func(k int) bool {
		g := gl[k]
		idx := asciiIndex(byte(rs[k]))
		return g.cluster == k && g.face == f.primary && l.glyph[idx] == 1 && g.gid == l.gid[idx] &&
			asciiNear(g.xoff, 0) && asciiNear(g.yoff, 0)
	}
	for k := range rs[:len(rs)-2] {
		if !good(k) || !good(k+1) || !good(k+2) {
			continue
		}
		a, b, c := byte(rs[k]), byte(rs[k+1]), byte(rs[k+2])
		l.learnPair(a, b, gl[k].adv)
		l.learnPair(b, c, gl[k+1].adv)
		l.setTriple(a, b, c)
	}
}

// learnPair records the advance of a before b; one that differs from what
// another context gave makes the pair unusable.
func (l *asciiLearn) learnPair(a, b byte, adv float32) {
	p := &l.pairs[asciiPairIndex(a, b)]
	if p.state == 1 && !asciiNear(p.adv, adv) {
		p.state = 2
	} else if p.state == 0 {
		p.state, p.adv = 1, adv
	}
}

// seedNumeric copies the digits of the style's verified numeric table: their
// glyphs, pair advances and unkerned advances.
func (l *asciiLearn) seedNumeric(face *Face, nf numericFaceValue) {
	l.seeded = true
	if nf.face != face {
		return
	}
	for i := range 10 {
		a := '0' + byte(i)
		idx := asciiIndex(a)
		if l.baseState[idx] == 0 {
			l.baseAdv[idx], l.baseState[idx] = nf.table.adv[i], 1
		}
		for j := range 10 {
			l.learnPair(a, '0'+byte(j), nf.table.pairAdvance(i, j))
		}
	}
}

func asciiTextLayout(version int, s string, st Style, opt Options) *Layout {
	if !asciiCandidate(s, st, opt) {
		return nil
	}
	st = st.norm()
	lang := resolveLang(st)
	f, learn := asciiExistingLearn(version, st, lang)
	numericReady := false
	if nf, ok := numericFaces[numericFaceKey{st, lang, version}]; ok {
		numericReady = nf.table != nil && nf.table.ok
		if numericReady && learn != nil && !learn.seeded {
			learn.seedNumeric(f.primary, nf)
		}
	}
	if learn == nil || !learn.complete(s, numericReady) && !(learn.learnDigits(version, f, s, st, lang) && learn.complete(s, numericReady)) {
		return nil
	}
	if opt.MaxWidth > 0 {
		width := float32(0)
		for i := range s {
			if i+1 < len(s) {
				width += learn.pairs[asciiPairIndex(s[i], s[i+1])].adv
			} else {
				width += learn.baseAdv[asciiIndex(s[i])]
			}
		}
		if width > opt.MaxWidth+1e-3 {
			return nil
		}
	}
	return asciiLayout(s, st, f, learn)
}

func asciiNear(a, b float32) bool { return a-b <= 1e-3 && b-a <= 1e-3 }

// skew is the slant of synthetic italics: st is italic and the face is not.
func (f *asciiFont) skew(st Style) float32 {
	if st.Italic && !f.primary.Italic {
		return ItalicSkew
	}
	return 0
}

func asciiLayout(s string, st Style, f *asciiFont, learn *asciiLearn) *Layout {
	asc, desc := f.primary.Metrics(st.Size)
	l := &Layout{Text: s, Runes: make([]rune, len(s)), Style: st, LineHeight: st.LineHeight, Ascent: asc, Height: st.LineHeight}
	base := (st.LineHeight-(asc+desc))/2 + asc
	l.Glyphs = make([]paint.Glyph, 0, len(s))
	l.GlyphCluster = make([]int32, 0, len(s))
	l.GlyphRun = make([]int32, 0, len(s))
	line := Line{Start: 0, End: len(s), Baseline: base, carets: make([]float32, 0, len(s)+1)}
	pen, skew := float32(0), f.skew(st)
	for i := range s {
		l.Runes[i] = rune(s[i])
		line.carets = append(line.carets, pen)
		idx := asciiIndex(s[i])
		l.Glyphs = append(l.Glyphs, paint.Glyph{Src: f.primary, ID: learn.gid[idx], Size: st.Size, X: pen, Y: base, Skew: skew})
		l.GlyphCluster = append(l.GlyphCluster, int32(i))
		l.GlyphRun = append(l.GlyphRun, 0)
		if i+1 < len(s) {
			pen += learn.pairs[asciiPairIndex(s[i], s[i+1])].adv
		} else {
			pen += learn.baseAdv[idx]
		}
	}
	line.carets = append(line.carets, pen)
	width := pen
	trim := len(s)
	for trim > 0 && s[trim-1] == ' ' {
		trim--
	}
	if trim < len(s) {
		width = line.carets[trim]
	}
	line.Width = width
	l.Width, l.Lines = width, []Line{line}
	return l
}
