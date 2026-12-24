package text

import (
	"fmt"
	"math"
	"testing"
)

var digitStyles = []Style{
	{Size: 14}, {Size: 11}, {Size: 24}, {Size: 14, Weight: 700}, {Size: 14, Italic: true}, {Size: 13, Mono: true},
	{Size: 14, FontFamily: "Helvetica"}, {Size: 14, FontFamily: "Arial Unicode MS", Italic: true}, {Size: 14, FontFamily: "Segoe UI"}, {Size: 14, FontFamily: "Consolas"}, {Size: 14, FontFamily: "Times New Roman"}, {Size: 14, FontFamily: "Menlo"},
}

// Every digit value of a template learned as one line lays out as the
// general path does.
func TestASCIIDigitTemplatesMatchGeneral(t *testing.T) {
	forms := []string{"Row %d", "%d ms", "Page %d of 10", "v%d.2", "(%d)", "#%d", "%d/7", "x%dy", "$%d.50"}
	// Labels of the numeric table, and a colon the system font raises
	// between digits: they may never use this table.
	others := []string{"%d%%", "-%d", "12:%02d"}
	opt := Options{}
	for _, st := range digitStyles {
		n := st.norm()
		for _, s := range []string{"Row 1", "Row 2"} {
			Shape(s, st, opt)
		}
		hits := 0
		for i, f := range append(forms, others...) {
			for v := range 130 {
				s := fmt.Sprintf(f, v)
				mu.Lock()
				fast := asciiTextLayout(reg.version, s, n, opt)
				chain, pref := reg.chainFor(n)
				want := layoutRuns(s, []runStyle{{st: n, chain: chain, preferred: pref, lang: resolveLang(n)}}, nil, nil, opt)
				if fast == nil {
					asciiLearnLayout(reg.version, s, n, opt, want)
				}
				mu.Unlock()
				if fast == nil {
					continue
				}
				if i < len(forms) {
					hits++
				}
				if sameLayout(t, s, fast, want); t.Failed() {
					t.Fatalf("%+v: %q differs", st, s)
				}
			}
		}
		// A named family has no numeric table: its digit triples are learned
		// one label at a time.
		if st.FontFamily == "" && hits < len(forms)*130*3/4 {
			t.Fatalf("%+v: %d of %d labels used the table", st, hits, len(forms)*130)
		}
	}
}

// A context found unusable stays unusable, three digits included.
func TestASCIIDigitContextStaysBad(t *testing.T) {
	st := (Style{Size: 15}).norm()
	for i := range 200 {
		Shape(fmt.Sprint("Row ", i), st, Options{})
		Shape(fmt.Sprint(i), st, Options{})
	}
	mu.Lock()
	defer mu.Unlock()
	_, l := asciiExistingLearn(reg.version, st, resolveLang(st))
	for _, c := range []struct{ s, bad string }{{"Row 123", "123"}, {"Row 45", " 45"}} {
		if asciiTextLayout(reg.version, c.s, st, Options{}) == nil {
			t.Fatalf("%q not learned", c.s)
		}
		l.setTripleState(c.bad[0], c.bad[1], c.bad[2], 2)
		l.setTriple(c.bad[0], c.bad[1], c.bad[2])
		if asciiTextLayout(reg.version, c.s, st, Options{}) != nil {
			t.Errorf("%q used the bad context %q", c.s, c.bad)
		}
	}
}

// sameLayout reports the first difference between the glyphs, carets and
// metrics of fast and general (X within 1e-3).
func sameLayout(t *testing.T, what string, fast, general *Layout) {
	t.Helper()
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) <= 1e-3 }
	if !near(fast.Width, general.Width) || fast.Height != general.Height || fast.Ascent != general.Ascent {
		t.Errorf("%s: Width/Height/Ascent = %v/%v/%v, general %v/%v/%v", what, fast.Width, fast.Height, fast.Ascent, general.Width, general.Height, general.Ascent)
	}
	if len(fast.Glyphs) != len(general.Glyphs) {
		t.Fatalf("%s: %d glyphs, general %d", what, len(fast.Glyphs), len(general.Glyphs))
	}
	for i, g := range fast.Glyphs {
		w := general.Glyphs[i]
		if g.ID != w.ID || g.Src != w.Src || g.Size != w.Size || !near(g.X, w.X) || !near(g.Y, w.Y) || g.Skew != w.Skew {
			t.Errorf("%s: glyph %d = %+v, general %+v", what, i, g, w)
		}
		if fast.GlyphCluster[i] != general.GlyphCluster[i] || fast.GlyphRun[i] != general.GlyphRun[i] {
			t.Errorf("%s: glyph %d cluster/run = %d/%d, general %d/%d", what, i, fast.GlyphCluster[i], fast.GlyphRun[i], general.GlyphCluster[i], general.GlyphRun[i])
		}
	}
	if len(fast.Lines) != 1 || len(general.Lines) != 1 {
		t.Fatalf("%s: %d lines, general %d", what, len(fast.Lines), len(general.Lines))
	}
	fl, gl := fast.Lines[0], general.Lines[0]
	if fl.Start != gl.Start || fl.End != gl.End || !near(fl.Width, gl.Width) || fl.Baseline != gl.Baseline || len(fl.carets) != len(gl.carets) {
		t.Fatalf("%s: line %+v, general %+v", what, fl, gl)
	}
	for i := range fl.carets {
		if !near(fl.carets[i], gl.carets[i]) {
			t.Errorf("%s: caret %d = %v, general %v", what, i, fl.carets[i], gl.carets[i])
		}
	}
}

// Text that never repeats fills the tables: they start over, and labels shown
// after it still come from the table.
func TestASCIITablesStartOver(t *testing.T) {
	st := Style{Size: 14}.norm()
	lang := resolveLang(st)
	asciiPath = asciiPathState{}
	t.Cleanup(func() { asciiPath = asciiPathState{} })
	v := reg.version
	_, l := asciiLearnFor(v, st, lang)
	if l == nil {
		t.Skip("no font")
	}
	for a := byte('A'); a <= 'z'; a++ {
		for b := byte('A'); b <= 'z'; b++ {
			l.setTriple(a, b, 'x')
			l.setTriple(a, b, '1')
		}
	}
	if l.tripleN > asciiTripleMax || len(l.digits) > asciiTemplatesMax {
		t.Fatalf("%d triples, %d templates", l.tripleN, len(l.digits))
	}
	for range 2 {
		ShapeInto(nil, "Refresh", st, Options{})
	}
	if !l.complete("Refresh", false) {
		t.Fatal("not learned after the table filled")
	}
}
