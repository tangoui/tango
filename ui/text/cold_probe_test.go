package text

import (
	"runtime"
	"testing"
)

// TestColdTextProbe isolates the first Shape call for the text classes used
// by the counter and buttons scenes. Each sample starts with the shared text
// caches empty, so the result exposes font-face, glyph-map, and shaping cold
// paths without involving UI node construction.
func TestColdTextProbe(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		style Style
	}{
		{"digit", "7", Style{Size: 48, Weight: Bold}},
		{"digits", "123456", Style{Size: 48, Weight: Bold}},
		{"caption", "Taps", Style{Size: 13}},
		{"button", "Less", Style{Size: 14}},
		{"button-bold", "Reset", Style{Size: 14, Weight: Bold}},
		{"cjk", "点击", Style{Size: 14}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			TrimFontCaches()
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			layout := Shape(tc.text, tc.style, Options{NoWrap: true})
			runtime.ReadMemStats(&after)
			if layout == nil || len(layout.Glyphs) == 0 {
				t.Fatal("cold shape returned no glyphs")
			}
			t.Logf("text=%q runes=%d glyphs=%d alloc_bytes=%d alloc_objects=%d heap_delta=%d", tc.text, len([]rune(tc.text)), len(layout.Glyphs), after.TotalAlloc-before.TotalAlloc, after.Mallocs-before.Mallocs, after.HeapAlloc-before.HeapAlloc)
		})
	}
}

func TestWarmFontNumericProbe(t *testing.T) {
	TrimFontCaches()
	style := Style{Size: 48, Weight: Bold}
	Shape("Tap", style, Options{NoWrap: true})
	clearCache()
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	l := Shape("7", style, Options{NoWrap: true})
	runtime.ReadMemStats(&after)
	if l == nil || len(l.Glyphs) != 1 {
		t.Fatal("warm-font numeric shape returned no glyph")
	}
	t.Logf("warm-font numeric alloc_bytes=%d alloc_objects=%d heap_delta=%d", after.TotalAlloc-before.TotalAlloc, after.Mallocs-before.Mallocs, after.HeapAlloc-before.HeapAlloc)
}
