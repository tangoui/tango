//go:build darwin && !ios && !tango_gotext

package text

import (
	"fmt"
	"testing"
)

var digitStyles = []Style{
	{Size: 14}, {Size: 11}, {Size: 24}, {Size: 14, Weight: 700}, {Size: 14, Italic: true}, {Size: 13, Mono: true},
	{Size: 14, FontFamily: "Helvetica"}, {Size: 14, FontFamily: "Times New Roman"}, {Size: 14, FontFamily: "Menlo"},
}

// The two-line check of a numeric table gives the table the one-by-one
// probe gives.
func TestNumericBatchMatchesProbe(t *testing.T) {
	mu.Lock()
	defer mu.Unlock()
	for _, st := range digitStyles {
		if st.FontFamily != "" {
			continue
		}
		st = st.norm()
		lang := resolveLang(st)
		nf, ok := numericFaceFor(st, lang, reg.version)
		if !ok {
			t.Fatalf("%+v: no numeric face", st)
		}
		batch := &numericBuild{face: nf.face, fm: nf.fm, st: st, lang: lang, extra: nf.extra}
		if !batch.step() {
			t.Errorf("%+v: not verified by the batch", st)
			continue
		}
		steps := numericTableAt(nf.face, st.Size, nf.extra)
		if !probeNumeric(&steps, nf.face, nf.fm, st, lang) {
			t.Fatalf("%+v: probe rejects the table", st)
		}
		if batch.t.gid != steps.gid || batch.t.has != steps.has {
			t.Errorf("%+v: glyphs differ", st)
		}
		for i := range steps.kadv {
			if !numericNear(batch.t.adv[i], steps.adv[i]) {
				t.Errorf("%+v: advance %d %v, probe %v", st, i, batch.t.adv[i], steps.adv[i])
			}
			for j := range steps.kadv[i] {
				if !numericNear(batch.t.kadv[i][j], steps.kadv[i][j]) {
					t.Errorf("%+v: pair %d %d %v, probe %v", st, i, j, batch.t.kadv[i][j], steps.kadv[i][j])
				}
			}
		}
	}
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
