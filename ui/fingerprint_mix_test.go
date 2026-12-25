package ui

import (
	"math"
	"math/rand"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

// Values that change together must not cancel out in a fingerprint: what
// changed would stay on the screen.
func TestFingerprintsOfChangesDiffer(t *testing.T) {
	const tries = 300_000
	bits := func(v float32) uint64 { return uint64(math.Float32bits(v)) }
	white := theme.Color{R: 255, G: 255, B: 255, A: 255}
	list := func(r geom.Rect) []paint.Op {
		return []paint.Op{
			paint.FillRect{Rect: r, Color: white, Radii: geom.Radii{TL: 3, TR: 3, BR: 3, BL: 3}},
			paint.StrokeRect{Rect: r, Color: white, Width: 1},
		}
	}
	s := &fpState{stack: []geom.Affine{{A: 1, D: 1}}}
	for name, sum := range map[string]func(at, w float32) uint64{
		"size twice": func(at, w float32) uint64 {
			return fpMix(fpMix(fpMix(fpSeed, bits(at)), fpPair(w, 24)), fpPair(w, 24))
		},
		"two at once": func(at, w float32) uint64 {
			return fpMix2(fpMix2(fpMix(fpSeed, bits(at)), fpPair(w, 24), fpPair(w, w)), fpPair(24, w), fpPair(w, 24))
		},
		"both halves": func(at, w float32) uint64 {
			return fpMix(fpMix(fpMix(fpSeed, bits(at)), fpPair(w, w)), fpPair(w, w))
		},
		"apart": func(at, w float32) uint64 {
			h := fpMix(fpMix(fpSeed, bits(at)), fpPair(w, 24))
			return fpMix(fpMix(fpMix(h, 0), 1), fpPair(w, 24))
		},
		"high bits": func(at, w float32) uint64 {
			return fpMix(fpMix(fpMix(fpSeed, bits(at)), bits(w)<<32), bits(w)<<32)
		},
		"fill and border": func(at, w float32) uint64 {
			h, _ := s.scan(&fpNode{}, list(geom.Rect{X: at, W: w, H: 24}), fpSeed, geom.Rect{})
			return h
		},
	} {
		rng := rand.New(rand.NewSource(1))
		same := 0
		for range tries {
			at := float32(rng.Intn(4000)) / 8
			a, b := float32(rng.Intn(4000)+1)/8, float32(rng.Intn(4000)+1)/8
			if a != b && sum(at, a) == sum(at, b) {
				same++
			}
		}
		if same != 0 {
			t.Errorf("%s: %d of %d changes have the same fingerprint", name, same, tries)
		}
	}
}

func TestFingerprintKeepsRepeats(t *testing.T) {
	seen := map[uint64]bool{}
	for _, x := range []uint64{1, 7, math.MaxUint64, 1 << 63} {
		for _, h := range []uint64{fpSeed, 0, 1} {
			h = fpMix(h, x)
			for range 20_000 { // of the word, then of zeros
				h = fpMix(h, x)
				if seen[h] {
					t.Fatalf("repeats of %d end in a cycle", x)
				}
				seen[h] = true
			}
			for range 20_000 {
				h = fpMix(h, 0)
				if seen[h] {
					t.Fatalf("zeros after %d end in a cycle", x)
				}
				seen[h] = true
			}
		}
	}
}

func BenchmarkFingerprintMix(b *testing.B) {
	h := uint64(fpSeed)
	for i := range b.N {
		h = fpMix(h, uint64(i))
	}
	if h == 0 {
		b.Log(h)
	}
}

// A bar whose fill and border grow together has to be repainted every time.
func TestFillAndBorderChangeRepaints(t *testing.T) {
	const frames = 60_000
	rng := rand.New(rand.NewSource(2))
	w := float32(20)
	win := &damagePresenterWin{damageWin: damageWin{size: geom.Size{W: 140, H: 40}, scale: 1}}
	g := newDamageRig(t, func(c *Context) {
		Div(c, layout.Size(120, 24)).Paint(func(l *paint.List, r geom.Rect) {
			r.W = w
			l.Add(paint.FillRect{Rect: r, Color: theme.Color{R: 255, A: 255}})
			l.Add(paint.StrokeRect{Rect: r, Color: theme.Color{B: 255, A: 255}, Width: 1})
		})
	}, win, RunnerOptions{})
	g.frame(t)
	missed := 0
	for range frames {
		next := float32(rng.Intn(960)+1) / 8
		if next == w {
			continue
		}
		before := w
		w = next
		g.r.Invalidate()
		g.frame(t)
		if g.r.lastDirty != nil && len(g.r.lastDirty) == 0 {
			if missed++; missed == 1 {
				t.Logf("nothing repainted from width %v to %v", before, w)
			}
		}
	}
	if missed != 0 {
		t.Errorf("%d of %d changes were not repainted", missed, frames)
	}
}
