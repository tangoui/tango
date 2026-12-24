//go:build !darwin || ios || tango_gotext

package text

import (
	"slices"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/language"
	"github.com/tangoui/tango/internal/gotext/shaping"
	"github.com/tangoui/tango/ui/paint"
	"golang.org/x/image/math/fixed"
)

type numericFaceValue struct {
	face  *Face
	feats []shaping.FontFeature
	table *numericGlyphTable
}

// numericGlyphTable lays out numeric labels without shaping each one, yet
// exactly as HarfBuzz would: it is built by shaping, once per style, every
// numeric rune alone (its glyph and 26.6-rounded advance) and every ordered
// pair (the pair kerning added to the first glyph's advance), and is only
// used when a probe set laid out from it matches full shaping glyph for
// glyph (numericProbes). A numeric label thus measures and places the same
// on the fast path, through HarfBuzz, and in either base direction.
type numericGlyphTable struct {
	ok   bool
	gid  [len(numericChars)]uint32
	adv  [len(numericChars)]float32                    // px, as shaped alone
	kern [len(numericChars)][len(numericChars)]float32 // px added to the first glyph's advance

	done  bool // built, or found unusable
	uses  int
	build *numericBuild
}

// numericProbes check a table against full shaping: kerning around the dot
// and signs, repeated digits, and longer runs.
var numericProbes = []string{"12.34", "1.1", "-0.5", "+7", "100.00", "-123.45", "99.99", "7.7.7", "1-1", "+-0", "0123456789", "452.79"}

// shapeNumeric shapes runes as the general path does for a feature-free
// numeric face.
func shapeNumeric(face *Face, runes []rune, st Style, lang string) []sg {
	in := shaping.Input{Text: runes, RunEnd: len(runes), Direction: di.DirectionLTR, Script: language.Latin, Language: language.NewLanguage(lang), Face: face.gt(), Size: fixed.Int26_6(st.Size * 64)}
	return advanceShaper.append(nil, in, face, 0)
}

// numericBuild builds a numericGlyphTable one shaping at a time (step).
type numericBuild struct {
	t    numericGlyphTable
	face *Face
	st   Style
	lang string
	k    int // the next step
}

// step runs the next shaping and reports whether the build is over; t.ok then
// tells whether the table is usable.
func (b *numericBuild) step() bool {
	const n = len(numericChars)
	t, k := &b.t, b.k
	b.k++
	switch {
	case b.face.gt() == nil:
		return true
	case k < n: // every rune alone
		gl := shapeNumeric(b.face, []rune{rune(numericChars[k])}, b.st, b.lang)
		if len(gl) != 1 || gl[0].face != b.face || gl[0].xoff != 0 || gl[0].yoff != 0 {
			return true
		}
		t.gid[k], t.adv[k] = gl[0].gid, gl[0].adv
		return false
	case k < n+n*n: // every ordered pair
		i, j := (k-n)/n, (k-n)%n
		gl := shapeNumeric(b.face, []rune{rune(numericChars[i]), rune(numericChars[j])}, b.st, b.lang)
		if len(gl) != 2 || gl[0].gid != t.gid[i] || gl[1].gid != t.gid[j] || gl[1].xoff != 0 || gl[1].yoff != 0 {
			return true
		}
		t.kern[i][j] = gl[0].adv - t.adv[i]
		return false
	}
	probe := k - n - n*n
	if !b.probe(numericProbes[probe]) {
		return true
	}
	t.ok = probe == len(numericProbes)-1
	return t.ok
}

// probe reports whether the table lays p out as full shaping does.
func (b *numericBuild) probe(p string) bool {
	t, runes := &b.t, []rune(p)
	gl := shapeNumeric(b.face, runes, b.st, b.lang)
	if len(gl) != len(runes) {
		return false
	}
	x, want := float32(0), float32(0)
	for k, r := range runes {
		i := numericIndex(r)
		if gl[k].gid != t.gid[i] || gl[k].xoff != 0 || x != want {
			return false
		}
		x += t.adv[i]
		if k+1 < len(runes) {
			x += t.kern[i][numericIndex(runes[k+1])]
		}
		want += gl[k].adv
	}
	return x == want
}

// numericTableWarmup is how many labels of a style are shaped before its
// table is built (see numericTableSteps).
const numericTableWarmup = 64

var numericFaces = map[numericFaceKey]numericFaceValue{}

func clearNumericFaces() { numericFaces = map[numericFaceKey]numericFaceValue{} }

// numericLabel reports text ShapeInto lays out with the numeric path.
func numericLabel(s string) bool { return simpleNumericText(s) }

const numericLabelCanWrap = false

func numericFaceFor(st Style, lang string, version int) (numericFaceValue, bool) {
	k := numericFaceKey{st, lang, version}
	if v, ok := numericFaces[k]; ok {
		return v, true
	}
	chain := reg.chain(st.Mono)
	var buf [1]*fontmap
	fm := newFontmaps([]runStyle{{st: st, chain: chain, lang: lang}}, Options{NoWrap: true}, &buf)[0]
	var face *Face
	for _, r := range "0123456789.-+" {
		f, _ := fm.resolve(r)
		if f == nil {
			return numericFaceValue{}, false
		}
		if face == nil {
			face = f
		} else if face != f {
			return numericFaceValue{}, false
		}
	}
	v := numericFaceValue{face: face, feats: append([]shaping.FontFeature(nil), fm.features()...), table: &numericGlyphTable{}}
	numericFaces[k] = v
	return v, true
}

// numericTableFor returns the style's numeric face and its table, growing a
// table that is not built yet; true when the face is usable.
func numericTableFor(st Style, lang string, version int) (numericFaceValue, bool) {
	v, ok := numericFaceFor(st, lang, version)
	if ok && len(v.feats) == 0 {
		v.table.grow(func() *numericBuild { return &numericBuild{face: v.face, st: st, lang: lang} })
	}
	return v, ok
}

func directNumericLayout(s string, st Style, opt Options, version int) *Layout {
	return directNumericLayoutInto(nil, s, st, opt, version)
}

func directNumericLayoutInto(dst *Layout, s string, st Style, opt Options, version int) *Layout {
	return directNumericLayoutFor(dst, s, st, opt, version, false)
}

func directNumericLayoutFor(dst *Layout, s string, st Style, opt Options, version int, paintOnly bool) *Layout {
	st = st.norm()
	if !simpleNumericText(s) || !opt.NoWrap || opt.Ellipsis || opt.MaxLines != 0 || opt.Direction == DirRTL {
		return nil
	}
	nf, ok := numericTableFor(st, resolveLang(st), version)
	if !ok || len(nf.feats) != 0 {
		return nil // preserve feature-bearing shaping semantics
	}
	face := nf.face
	if face == nil || !nf.table.ok {
		return nil
	}
	if dst == nil {
		dst = &Layout{}
	}
	l := dst
	old := *l
	*l = Layout{Text: s, Style: st, LineHeight: st.LineHeight}
	l.Glyphs = slices.Grow(old.Glyphs[:0], len(s))
	asc, desc := face.Metrics(st.Size)
	l.Ascent, l.Height = asc, st.LineHeight
	base := (st.LineHeight-(asc+desc))/2 + asc
	pen, prev := float32(0), -1
	for _, r := range s {
		i := numericIndex(r)
		if prev >= 0 {
			pen += nf.table.kern[prev][i]
		}
		l.Glyphs = append(l.Glyphs, paint.Glyph{Src: face, ID: nf.table.gid[i], Size: st.Size, X: pen, Y: base})
		pen += nf.table.adv[i]
		prev = i
	}
	finishDirectNumeric(l, old, s, pen, base, paintOnly)
	return l
}

func simpleNumericLayout(s string, st Style, opt Options, version int) *Layout {
	return directNumericLayout(s, st, opt, version)
}

func numericLayoutInto(dst *Layout, s string, st Style, opt Options, version int, paintOnly bool) *Layout {
	if fast := directNumericLayoutFor(dst, s, st, opt, version, paintOnly); fast != nil {
		return fast
	}
	st = st.norm()
	if !simpleNumericText(s) || !opt.NoWrap || opt.Ellipsis || opt.MaxLines != 0 || opt.Direction == DirRTL {
		return nil
	}
	nf, ok := numericFaceFor(st, resolveLang(st), version)
	if !ok {
		return nil
	}
	face := nf.face
	if dst == nil {
		dst = &Layout{}
	}
	oldRunes, oldGlyphs, oldClusters, oldRuns := dst.Runes, dst.Glyphs, dst.GlyphCluster, dst.GlyphRun
	var oldCarets []float32
	if len(dst.Lines) > 0 {
		oldCarets = dst.Lines[0].carets
	}
	runes := oldRunes[:0]
	for _, r := range s {
		runes = append(runes, r)
	}
	in := shaping.Input{Text: runes, RunEnd: len(runes), Direction: di.DirectionLTR, Script: language.Latin, Language: language.NewLanguage(resolveLang(st)), Face: face.gt(), Size: fixed.Int26_6(st.Size * 64), FontFeatures: nf.feats}
	gl := advanceShaper.append(dst.scratch[:0], in, face, 0)
	asc, desc := face.Metrics(st.Size)
	l := dst
	*l = Layout{Text: s, Style: st, LineHeight: st.LineHeight, Ascent: asc, scratch: gl}
	l.Runes = oldRunes[:0]
	l.Runes = append(l.Runes, runes...)
	l.Glyphs = oldGlyphs[:0]
	l.GlyphCluster = oldClusters[:0]
	l.GlyphRun = oldRuns[:0]
	carets := oldCarets[:0]
	if cap(carets) < len(runes)+1 {
		carets = make([]float32, len(runes)+1)
	} else {
		carets = carets[:len(runes)+1]
	}
	pen := float32(0)
	next := 0
	for _, g := range gl {
		for next <= g.cluster && next < len(carets) {
			carets[next] = pen
			next++
		}
		l.addGlyph(paint.Glyph{Src: g.face, ID: g.gid, Size: st.Size, X: pen + g.xoff, Y: 0}, int32(g.cluster), 0, len(gl))
		pen += g.adv
	}
	for next < len(carets) {
		carets[next] = pen
		next++
	}
	base := (st.LineHeight-(asc+desc))/2 + asc
	for i := range l.Glyphs {
		l.Glyphs[i].Y = base
	}
	l.Lines = []Line{{Start: 0, End: len(runes), Width: pen, Baseline: base, carets: carets}}
	l.Width, l.Height = pen, st.LineHeight
	return l
}

// pairAdvance is the advance of digit i before digit j.
func (t *numericGlyphTable) pairAdvance(i, j int) float32 { return t.adv[i] + t.kern[i][j] }

// asciiGlyphs returns the character map's glyphs of the printable ASCII
// runes, 0 for unmapped ones.
func asciiGlyphs(face *Face, _ float32) (gids [asciiAlphabetLen]uint32, ok bool) {
	gt := face.gt()
	if gt == nil {
		return gids, false
	}
	for i := range gids {
		if g, ok := gt.NominalGlyph(rune(asciiFirst) + rune(i)); ok {
			gids[i] = uint32(g)
		}
	}
	return gids, true
}
