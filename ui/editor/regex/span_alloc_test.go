//go:build !race

package regex

import "testing"

func TestRE2FallbackSpanAllocationBudget(t *testing.T) {
	re := mustCompile(t, "(?:a|bc)+!", "")
	var scratch [2]int
	allocs := testing.AllocsPerRun(100, func() {
		match, err := TryMatchStartNoCaptures(re, "abca!tail", nil, scratch[:0])
		if err != nil || len(match) != 2 || match[0] != 0 || match[1] != 5 {
			panic("incorrect RE2 fallback span")
		}
	})
	if allocs != 0 {
		t.Fatalf("RE2 fallback span allocates %.0f times, budget 0", allocs)
	}
}
