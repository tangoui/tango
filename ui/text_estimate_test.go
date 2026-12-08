package ui

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/text"
)

func estimateLabels() map[string][]string {
	sets := map[string][]string{}
	for i := range 2000 {
		sets["ids"] = append(sets["ids"], "option-"+strconv.Itoa(i*37+1))
	}
	rng := rand.New(rand.NewSource(1))
	words := []string{"office", "flight", "affine", "Waffle", "AVATAR", "Typography", "LTA", "To", "We", "yes", "f)", "ff", "fi", "fl", "ffi", "数据", "消息", "東京", "こんにちは", "한국어", "Ölçü", "Привет", "Ωμέγα", "（全角）", "—", "…", "1,234.56"}
	for range 2000 {
		var b strings.Builder
		for j := range 1 + rng.Intn(4) {
			if j > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(words[rng.Intn(len(words))])
		}
		sets["mixed"] = append(sets["mixed"], b.String())
	}
	sets["unfit"] = []string{"مرحبا بالعالم", "नमस्ते दुनिया", "école", "👍 ok", "a\tb", "שלום", "x‍y", "Café", "ok"}
	return sets
}

// The pair estimate matches full shaping for labels without ligatures.
func TestPairWidthsEstimate(t *testing.T) {
	st := text.Style{Size: 14, Weight: text.Semibold}
	var p pairWidths
	p.reset(st)
	worst := float32(0)
	worstS := ""
	for _, labels := range estimateLabels() {
		for _, s := range labels {
			est, ok := p.width(s)
			if !ok {
				continue
			}
			d := est - text.Width(s, st)
			if d < 0 {
				d = -d
			}
			if d > worst {
				worst, worstS = d, s
			}
		}
	}
	t.Logf("largest estimate error %.3f px (%q)", worst, worstS)
	for _, s := range []string{"option-12345", "数据 消息", "Привет Ωμέγα"} {
		est, ok := p.width(s)
		if w := text.Width(s, st); !ok || abs32(est-w) > 0.05 {
			t.Errorf("%q: estimate %.3f (%v), shaped %.3f", s, est, ok, w)
		}
	}
	for _, s := range estimateLabels()["unfit"][:7] {
		if _, ok := p.width(s); ok {
			t.Errorf("%q should be left to full shaping", s)
		}
	}
}

// fillWidestEst stays within a ligature of the exact widest label and is
// never narrower than it by more than rounding.
func TestFillWidestEst(t *testing.T) {
	st := text.Style{Size: 14, Weight: text.Semibold}
	for name, labels := range estimateLabels() {
		for _, sub := range []int{len(labels), 40, 33, 5, 1, 0} {
			t.Run(fmt.Sprintf("%s/%d", name, sub), func(t *testing.T) {
				ls := labels[:min(sub, len(labels))]
				var p pairWidths
				p.reset(st)
				exactN := 0
				est := func(i int) float32 {
					if w, ok := p.width(ls[i]); ok {
						return w
					}
					return text.Width(ls[i], st)
				}
				exact := func(i int) float32 { exactN++; return text.Width(ls[i], st) }
				got := fillWidestEstRows(len(ls), est, exact)
				want := float32(0)
				for _, s := range ls {
					want = max(want, text.Width(s, st))
				}
				if got < want-0.05 || got > want+2 {
					t.Fatalf("widest %.3f, exact %.3f", got, want)
				}
				if exactN > fillWidestTop {
					t.Fatalf("measured %d rows exactly", exactN)
				}
			})
		}
	}
}
