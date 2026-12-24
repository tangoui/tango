//go:build darwin && !ios && !tango_gotext

package text

import "unicode/utf8"

var asciiPath struct {
	version int
	fp      *fastPath
}

func asciiFastPath() *fastPath {
	reg.mu.Lock()
	v := reg.version
	reg.mu.Unlock()
	if asciiPath.fp == nil || asciiPath.version != v {
		asciiPath.version = v
		asciiPath.fp = &fastPath{
			fonts:  map[fastFontKey]*fastFont{},
			tables: map[ctSizedFace]*monoTable{},
			exact:  map[exactKey]map[rune]exactGlyph{},
		}
	}
	return asciiPath.fp
}

// asciiTextLayout uses the existing CoreText fast-path table and probe
// machinery for short printable ASCII paragraphs. The path is conservative
// when the probe finds a ligature or contextual substitution, so shaping
// keeps the general path's glyphs and advances.
func asciiTextLayout(s string, st Style, opt Options) *Layout {
	if s == "" || len(s) > 64 || st.LetterSpacing != 0 ||
		opt.Ellipsis || opt.MaxLines != 0 || opt.Direction == DirRTL ||
		!utf8.ValidString(s) {
		return nil
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] >= 0x7f {
			return nil
		}
	}
	st = st.norm()
	runs := []Run{{Start: 0, End: utf8.RuneCountInString(s), Style: st}}
	cache := &LineCache{fp: asciiFastPath()}
	fast := cache.fastShape(s, runs, Options{
		NoWrap:    true,
		MaxWidth:  opt.MaxWidth,
		Direction: opt.Direction,
		noLiga:    false,
		asciiFast: true,
	})
	if fast == nil || opt.MaxWidth > 0 && fast.Width > opt.MaxWidth+1e-3 {
		return nil
	}
	return fast
}
