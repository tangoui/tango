//go:build !race

package monarch

import (
	"testing"
)

func TestHTMLTextAllocationBudget(t *testing.T) {
	lx := mustLexer(t, "html")
	assertLineAllocationBudget(t, lx, "hello &amp; world", "", 0)
}

func TestHTMLTagAllocationBudget(t *testing.T) {
	lx := mustLexer(t, "html")
	line := `<x:A foo="x">text</x:A><b/>`
	want, _, _ := lx.TokenizeLineInfo(line, lx.Initial(), nil)
	dst := make([]Token, 0, len(want))
	allocs := testing.AllocsPerRun(100, func() {
		got, state, info := lx.TokenizeLineInfo(line, lx.Initial(), dst)
		if len(got) != len(want) || state != lx.Initial() || info.Degraded {
			panic("incorrect tag tokenization")
		}
	})
	if allocs != 0 {
		t.Fatalf("tag line allocates %.0f times, budget 0", allocs)
	}
}

func TestUnusedAttributeCapturesAllocationBudget(t *testing.T) {
	lx := addLexer(t, "unused-capture", `{"tokenizer":{"root":[["\"([^\"]*)\"","value"]]}}`)
	assertLineAllocationBudget(t, lx, `"hello"`, "value.unused-capture", 2)
}
