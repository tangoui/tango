package flexbox

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func TestCleanSubtreeNotRevisited(t *testing.T) {
	root := &Node{}
	for i := 0; i < 100; i++ {
		row := &Node{Style: Style{Width: 100}, Children: []*Node{{Style: Style{Width: 8, Height: 8}}}}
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

func boundaryRows(fixed bool) (*Node, []*int, []*float32) {
	root := &Node{}
	var calls []*int
	var heights []*float32
	for i := 0; i < 100; i++ {
		height, count := float32(10), 0
		leaf := &Node{Measure: func(w, h float32) geom.Size {
			count++
			return geom.Size{W: 10, H: height}
		}}
		row := &Node{Style: Style{Width: 100}, Children: []*Node{leaf}}
		if fixed {
			row.Height = 20
		}
		root.Children = append(root.Children, row)
		calls = append(calls, &count)
		heights = append(heights, &height)
	}
	return root, calls, heights
}

func countFlex(t *testing.T) map[*Node]int {
	t.Helper()
	calls := map[*Node]int{}
	flexTestHook = func(n *Node, commit bool) {
		if commit {
			calls[n]++
		}
	}
	t.Cleanup(func() { flexTestHook = nil })
	return calls
}

func TestBoundaryStopsWhenSizeUnchanged(t *testing.T) {
	root, _, heights := boundaryRows(true)
	Solve(root, 100, 2500)
	row := root.Children[23]
	*heights[23] = 15
	row.Children[0].MarkDirty()
	calls := countFlex(t)
	SolveIncremental(root, 100, 2500)
	if calls[root] != 0 || calls[row] != 1 || len(calls) != 1 {
		t.Fatalf("flex commits: root=%d row=%d distinct=%d", calls[root], calls[row], len(calls))
	}
	want := cloneTree(root)
	Solve(want, 100, 2500)
	assertSameLayout(t, root, want)
}

func TestBoundaryPropagatesWhenSizeChanges(t *testing.T) {
	root, measures, heights := boundaryRows(false)
	Solve(root, 100, 2500)
	for _, c := range measures {
		*c = 0
	}
	row := root.Children[23]
	*heights[23] = 15
	row.Children[0].MarkDirty()
	calls := countFlex(t)
	SolveIncremental(root, 100, 2500)
	if calls[root] != 1 || calls[row] != 1 || len(calls) != 2 {
		t.Fatalf("flex commits: root=%d row=%d distinct=%d", calls[root], calls[row], len(calls))
	}
	for i, c := range measures {
		if i != 23 && *c != 0 {
			t.Fatalf("row %d remeasured %d times", i, *c)
		}
	}
	want := cloneTree(root)
	Solve(want, 100, 2500)
	assertSameLayout(t, root, want)
}

func TestBoundaryParentFieldForcesParent(t *testing.T) {
	root, _, _ := boundaryRows(true)
	Solve(root, 100, 2500)
	row := root.Children[23]
	s := row.Style
	s.Margin.Left = 4
	row.SetStyle(s)
	calls := countFlex(t)
	SolveIncremental(root, 100, 2500)
	if calls[root] != 1 {
		t.Fatalf("parent flex commits: %d", calls[root])
	}
	want := cloneTree(root)
	Solve(want, 100, 2500)
	assertSameLayout(t, root, want)
}

func TestMemoOverflowIsNotBoundary(t *testing.T) {
	root, _, _ := boundaryRows(true)
	Solve(root, 100, 2500)
	row := root.Children[23]
	g := pass(row.gen)
	for i := 0; i < 7; i++ {
		g.measure(row, float32(100+i), 2500, false, false)
	}
	if !row.memoOverflow {
		t.Fatal("fixture did not overflow memo")
	}
	row.MarkDirty()
	calls := countFlex(t)
	SolveIncremental(root, 100, 2500)
	if calls[root] != 1 {
		t.Fatalf("overflow must propagate, parent commits=%d", calls[root])
	}
}

func TestBoundaryStableMeasurementDoesNotRearrangeAncestors(t *testing.T) {
	root, _, _ := boundaryRows(false)
	Solve(root, 100, 2500)
	row := root.Children[23]
	row.Children[0].MarkDirty()
	calls := countFlex(t)
	SolveIncremental(root, 100, 2500)
	if calls[root] != 0 {
		t.Fatalf("root reflowed %d times despite stable measures", calls[root])
	}
}
