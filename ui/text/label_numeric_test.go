package text

import (
	"slices"
	"testing"
)

func TestPaintOnlyNumericLayout(t *testing.T) {
	reg.mu.Lock()
	version := reg.version
	reg.mu.Unlock()

	mu.Lock()
	defer mu.Unlock()
	const input = "-1.23"
	st, opt := Style{Size: 14}, Options{NoWrap: true}
	full := directNumericLayoutFor(nil, input, st, opt, version, false)
	if full == nil {
		t.Skip("default font does not support direct numeric layout")
	}
	compact := directNumericLayoutFor(nil, input, st, opt, version, true)
	if compact == nil || !slices.Equal(full.Glyphs, compact.Glyphs) || full.Size() != compact.Size() ||
		full.Ascent != compact.Ascent || full.LineHeight != compact.LineHeight {
		t.Fatal("paint-only layout changed glyphs or metrics")
	}
	line, want := compact.Lines[0], full.Lines[0]
	if line.Start != want.Start || line.End != want.End || line.Width != want.Width || line.Baseline != want.Baseline || line.RTL != want.RTL {
		t.Fatal("paint-only layout changed the visible line")
	}
	if compact.Runes != nil || compact.GlyphCluster != nil || compact.GlyphRun != nil || line.carets != nil {
		t.Fatal("paint-only layout allocated hit-test storage")
	}
	for i := range input {
		x, _, _ := full.Caret(i)
		if x != full.Glyphs[i].X || full.GlyphCluster[i] != int32(i) || full.GlyphRun[i] != 0 {
			t.Fatal("editable layout lost the caret or rune mapping")
		}
	}
}
