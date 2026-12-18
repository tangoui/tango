package flexbox

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func TestCleanSubtreeNotRevisited(t *testing.T) {
	root := &Node{}
	for i := 0; i < 100; i++ {
		row := &Node{Style: Style{Width: 100, Height: 20}, Children: []*Node{{Style: Style{Width: 8, Height: 8}}}}
		root.Children = append(root.Children, row)
	}
	Solve(root, 100, 2000)
	row := root.Children[30]
	leaf := row.Children[0]
	leaf.SetStyle(Style{Width: 15, Height: 15})
	calls := map[*Node]int{}
	flexTestHook = func(n *Node, commit bool) {
		if commit {
			calls[n]++
		}
	}
	defer func() { flexTestHook = nil }()
	SolveIncremental(root, 100, 2000)
	if calls[root] != 1 || calls[row] != 1 || len(calls) != 2 {
		t.Fatalf("flex commits: root=%d row=%d distinct=%d", calls[root], calls[row], len(calls))
	}
	want := cloneTree(root)
	Solve(want, 100, 2000)
	assertSameLayout(t, root, want)
}

func TestIncrementalReusesLeafMeasure(t *testing.T) {
	calls := 0
	leaf := &Node{Measure: func(w, h float32) geom.Size { calls++; return geom.Size{W: 10, H: 12} }}
	root := &Node{Children: []*Node{leaf}}
	Solve(root, 100, 100)
	before := calls
	SolveIncremental(root, 100, 100)
	if calls != before {
		t.Fatalf("clean leaf remeasured: %d -> %d calls", before, calls)
	}
}
