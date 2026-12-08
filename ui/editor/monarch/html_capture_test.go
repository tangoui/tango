package monarch

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestHTMLCaptureMatchesRE2(t *testing.T) {
	lx := mustLexer(t, "html")
	inputs := []string{
		"", "<", "</", "<>", "</>", "<X:Y/>", "<X::Y/>", "<X:/>", "<:Y/>",
		"<x-y:_2 \t\v\f\r\n/>", "<x  >", "<x/>after", "<ScRiPture>",
		"<STYLES>", "</ScRiPt \r\n>after", "</StYlE\v >after", "</scripture>",
		"''tail", "\"\"tail", "'open", "\"open", "'a\nb' tail", "\"a'b\" tail",
	}
	parts := []string{"", "<", "</", "<!", ":", "::", "x", "SCRIPT", "style", "0_-", ">", "/>", "'", "\"", " ", "\t", "\n", "\x00", "\v"}
	rng := rand.New(rand.NewPCG(1947, 441))
	for range 2000 {
		var s strings.Builder
		for range 1 + rng.IntN(10) {
			s.WriteString(parts[rng.IntN(len(parts))])
		}
		inputs = append(inputs, s.String())
	}
	var seen [htmlSingleQuote + 1]bool
	for _, rules := range lx.g.tokenizer {
		for _, rule := range rules {
			cr := rule.m.static
			if cr == nil || cr.htmlCapture == 0 || seen[cr.htmlCapture] {
				continue
			}
			seen[cr.htmlCapture] = true
			for _, input := range inputs {
				var got []int
				var storage [10]int
				if !cr.htmlCapture.reject(input) {
					got = cr.htmlCapture.match(input, storage[:0])
				}
				want, err := cr.re.TryMatchStart(input, nil)
				if err != nil || !slices.Equal(got, want) {
					t.Fatalf("%q on %q: got %v, RE2 %v (%v)", cr.src, input, got, want, err)
				}
			}
		}
	}
	for kind := htmlOpenTag; kind <= htmlSingleQuote; kind++ {
		if !seen[kind] {
			t.Errorf("capture plan %d is absent from the HTML grammar", kind)
		}
	}
}
