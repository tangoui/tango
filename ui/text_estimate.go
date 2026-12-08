package ui

import (
	"math"

	"github.com/tangoui/tango/ui/text"
)

// pairWidths estimates the width of a label without shaping it: the sum of
// its runes' widths, each shaped alone, plus for every adjacent pair the
// difference shaping the pair makes (kerning, a font switch). Pairs and
// runes are shaped once, on first use. The estimate is exact where a
// font's shaping only acts on pairs; a ligature or contextual form makes
// the label narrower or wider than the estimate, so callers measure the
// labels whose estimate decides a result (fillWidestEst). Labels with a
// rune outside the scripts this model fits (estimable) report ok = false.
type pairWidths struct {
	st    text.Style
	one   [128]float32 // ASCII runes; NaN: not shaped yet
	two   *[128][128]float32
	oneM  map[rune]float32
	twoM  map[[2]rune]float32
	ready bool
}

func (p *pairWidths) reset(st text.Style) {
	p.st, p.ready = st, true
	for i := range p.one {
		p.one[i] = float32(math.NaN())
	}
	p.two = nil
	p.oneM, p.twoM = nil, nil
}

// estimable reports runes laid out one cluster per rune, left to right,
// with no shaping beyond pairs in common fonts: Latin, Greek and Cyrillic
// letters, digits, punctuation, CJK ideographs, kana and Hangul syllables.
// Combining marks, joiners, bidi controls, tabs, emoji and scripts with
// contextual forms are left to full shaping.
func estimable(r rune) bool {
	switch {
	case r < 0x20 || r == 0x7f:
		return false
	case r < 0x250: // Latin-1, Latin Extended-A and -B
		return r < 0x80 || r >= 0xa0
	case r >= 0x370 && r < 0x3e2, r >= 0x400 && r < 0x483, r >= 0x48a && r < 0x530: // Greek, Cyrillic
		return true
	case r >= 0x2010 && r < 0x2028, r >= 0x2030 && r < 0x205f: // punctuation
		return true
	case r >= 0x3000 && r < 0x302a, r >= 0x3030 && r < 0x3040: // CJK punctuation
		return true
	case r >= 0x3041 && r < 0x3097, r >= 0x30a0 && r < 0x3100: // kana
		return true
	case r >= 0x3400 && r < 0x4dc0, r >= 0x4e00 && r < 0xa000, r >= 0xac00 && r < 0xd7a4:
		return true
	case r >= 0xff01 && r < 0xff61, r >= 0xffe0 && r < 0xffe7: // fullwidth forms
		return true
	}
	return false
}

func (p *pairWidths) w1(r rune) float32 {
	if r < 128 {
		if v := p.one[r]; v == v {
			return v
		}
		v := text.Width(string(r), p.st)
		p.one[r] = v
		return v
	}
	if v, ok := p.oneM[r]; ok {
		return v
	}
	if p.oneM == nil {
		p.oneM = map[rune]float32{}
	}
	v := text.Width(string(r), p.st)
	p.oneM[r] = v
	return v
}

// kern returns what shaping a and b together adds to their own widths.
func (p *pairWidths) kern(a, b rune) float32 {
	if a < 128 && b < 128 {
		if p.two == nil {
			p.two = new([128][128]float32)
			for i := range p.two {
				for j := range p.two[i] {
					p.two[i][j] = float32(math.NaN())
				}
			}
		}
		if v := p.two[a][b]; v == v {
			return v
		}
		v := text.Width(string([]rune{a, b}), p.st) - p.w1(a) - p.w1(b)
		p.two[a][b] = v
		return v
	}
	k := [2]rune{a, b}
	if v, ok := p.twoM[k]; ok {
		return v
	}
	if p.twoM == nil {
		p.twoM = map[[2]rune]float32{}
	}
	v := text.Width(string([]rune{a, b}), p.st) - p.w1(a) - p.w1(b)
	p.twoM[k] = v
	return v
}

// width returns the estimated width of s, or ok = false when s has a rune
// the model does not fit.
func (p *pairWidths) width(s string) (w float32, ok bool) {
	return p.widthAfter(s, 0, -1)
}

// widthAfter continues an estimate from a prefix's width and last rune.
func (p *pairWidths) widthAfter(s string, w float32, prev rune) (float32, bool) {
	for _, r := range s {
		if !estimable(r) {
			return 0, false
		}
		w += p.w1(r)
		if prev >= 0 {
			w += p.kern(prev, r)
		}
		prev = r
	}
	return w, true
}

// estimate returns the estimated width of s, measuring it when the model
// does not fit s.
func (p *pairWidths) estimate(s string) float32 {
	if w, ok := p.width(s); ok {
		return w
	}
	return text.Width(s, p.st)
}

// pairWidthsFor returns the window's estimate tables for st, kept while
// the style is in use (a few styles per window; a new theme brings new
// styles, so the map is dropped when it grows).
func (c *Context) pairWidthsFor(st text.Style) *pairWidths {
	if p := c.pairW[st]; p != nil {
		return p
	}
	if c.pairW == nil || len(c.pairW) >= 16 {
		c.pairW = map[text.Style]*pairWidths{}
	}
	p := &pairWidths{}
	p.reset(st)
	c.pairW[st] = p
	return p
}

// fillWidestTop is how many rows by estimate fillWidestEst measures.
const fillWidestTop = 32

// fillWidestEst is fillWidest for many rows whose exact width is costly:
// est(i) estimates row i cheaply and exact(i) measures it. The rows with
// the largest estimates are measured, and the result is the largest of
// those measurements and the next estimate, which bounds every other row
// as far as estimates go. An estimate off by a ligature can make the
// result a little wider than the widest row, never narrower than the
// measured ones. Cached like fillWidest.
func fillWidestEst(c *Context, id ID, key any, n int, est, exact func(i int) float32) float32 {
	st := State[fillWidthCache](c, hashID(id, "fill-widest"), nil)
	if key != nil && st.key == key && st.theme == c.Theme {
		return st.w
	}
	wd := fillWidestEstRows(n, est, exact)
	st.key, st.theme, st.w = key, c.Theme, wd
	return wd
}

// fillWidestEstRows computes fillWidestEst's width, uncached.
func fillWidestEstRows(n int, est, exact func(i int) float32) float32 {
	// The fillWidestTop+1 rows with the largest estimates, smallest first.
	type row struct {
		i int
		e float32
	}
	var buf [fillWidestTop + 1]row
	top := buf[:0]
	for i := range n {
		e := est(i)
		if len(top) == len(buf) {
			if e <= top[0].e {
				continue
			}
			copy(top, top[1:]) // drop the smallest
			top = top[:len(top)-1]
		}
		j := len(top)
		for j > 0 && top[j-1].e > e {
			j--
		}
		top = append(top, row{})
		copy(top[j+1:], top[j:])
		top[j] = row{i, e}
	}
	wd := float32(0)
	measured := top
	if len(top) > fillWidestTop {
		wd = top[0].e
		measured = top[1:]
	}
	for _, r := range measured {
		wd = max(wd, exact(r.i))
	}
	return wd
}
