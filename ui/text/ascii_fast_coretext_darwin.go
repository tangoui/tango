//go:build darwin && !ios && !tango_gotext

package text

import (
	"math"
	"unicode/utf8"

	"github.com/tangoui/tango/ui/paint"
)

const (
	asciiFirst       = byte(' ')
	asciiLast        = byte('~')
	asciiAlphabetLen = int(asciiLast-asciiFirst) + 1
	asciiTripleSlots = 2048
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
	disabled  bool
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
	key := asciiTripleKey(a, b, c)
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
	key := asciiTripleKey(a, b, c)
	for n, i := 0, asciiTripleSlot(key); n < asciiTripleSlots; n, i = n+1, (i+1)&(asciiTripleSlots-1) {
		e := &l.triples[i]
		if e.state == 0 {
			e.key, e.state = key, state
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
			if !numericReady || !asciiNumericTriple(s[i], s[i+1], s[i+2]) {
				return false
			}
		}
	}
	return true
}

func asciiNumericTriple(a, b, c byte) bool {
	return a >= '0' && a <= '9' && b >= '0' && b <= '9' && c >= '0' && c <= '9'
}

func asciiCMap(face *Face, size float32, s string) ([]uint32, bool) {
	c := face.ctFont(size)
	if c == 0 {
		return nil, false
	}
	defer cfRelease(c)
	var chars [64]uint16
	var glyphs [64]uint16
	for i := range s {
		chars[i] = uint16(s[i])
	}
	if !ctFontGetGlyphsForCharacters(c, &chars[0], &glyphs[0], int64(len(s))) {
		return nil, false
	}
	out := make([]uint32, len(s))
	for i, g := range glyphs[:len(s)] {
		if g == 0 {
			return nil, false
		}
		out[i] = uint32(g)
	}
	return out, true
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
	line := l.Lines[0]
	if len(line.carets) != len(s)+1 {
		for i := range s {
			learn.markBad(s, i)
		}
		return
	}
	needMap := false
	for i := range s {
		if learn.glyph[asciiIndex(s[i])] == 0 {
			needMap = true
			break
		}
	}
	var cmap []uint32
	if needMap {
		var ok bool
		cmap, ok = asciiCMap(f.primary, st.Size, s)
		if !ok {
			for i := range s {
				if learn.glyph[asciiIndex(s[i])] == 0 {
					learn.markBad(s, i)
				}
			}
			return
		}
	}
	for i, g := range l.Glyphs {
		idx := asciiIndex(s[i])
		want := learn.gid[idx]
		if learn.glyph[idx] == 0 {
			want = cmap[i]
		}
		if l.GlyphCluster[i] != int32(i) || l.GlyphRun[i] != 0 || g.Src != f.primary || g.ID != want {
			learn.markBad(s, i)
		}
	}
	for i := range s {
		idx := asciiIndex(s[i])
		if learn.glyph[idx] == 0 {
			learn.gid[idx], learn.glyph[idx] = cmap[i], 1
		}
		adv := line.carets[i+1] - line.carets[i]
		if i == len(s)-1 {
			if learn.baseState[idx] == 1 && math.Abs(float64(learn.baseAdv[idx]-adv)) > 1e-3 {
				learn.baseState[idx] = 2
			} else if learn.baseState[idx] == 0 {
				learn.baseAdv[idx], learn.baseState[idx] = adv, 1
			}
		}
		if i+1 < len(s) {
			p := &learn.pairs[asciiPairIndex(s[i], s[i+1])]
			if p.state == 1 && math.Abs(float64(p.adv-adv)) > 1e-3 {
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
	}
	if learn == nil || !learn.complete(s, numericReady) {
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

func asciiLayout(s string, st Style, f *asciiFont, learn *asciiLearn) *Layout {
	asc, desc := f.primary.Metrics(st.Size)
	l := &Layout{Text: s, Runes: make([]rune, len(s)), Style: st, LineHeight: st.LineHeight, Ascent: asc, Height: st.LineHeight}
	base := (st.LineHeight-(asc+desc))/2 + asc
	l.Glyphs = make([]paint.Glyph, 0, len(s))
	l.GlyphCluster = make([]int32, 0, len(s))
	l.GlyphRun = make([]int32, 0, len(s))
	line := Line{Start: 0, End: len(s), Baseline: base, carets: make([]float32, 0, len(s)+1)}
	pen := float32(0)
	for i := range s {
		l.Runes[i] = rune(s[i])
		line.carets = append(line.carets, pen)
		idx := asciiIndex(s[i])
		l.Glyphs = append(l.Glyphs, paint.Glyph{Src: f.primary, ID: learn.gid[idx], Size: st.Size, X: pen, Y: base})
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
