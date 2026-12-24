//go:build darwin && !ios && !tango_gotext

package text

import "testing"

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
