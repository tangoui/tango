package flexbox

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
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
	root, _, _ := boundaryRows(false)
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

func assertFullSolve(t *testing.T, root *Node, w, h float32) {
	t.Helper()
	want := cloneTree(root)
	Solve(want, w, h)
	assertSameLayout(t, root, want)
}

func TestIncrementalRTLGrandchildOnly(t *testing.T) {
	root, _, heights := boundaryRows(true)
	root.RTL = true
	root.Children[23].Width = 40
	root.Children[23].RTL = true
	Solve(root, 100, 2500)
	row := root.Children[23]
	*heights[23] = 14
	row.Children[0].MarkDirty()
	calls := countFlex(t)
	SolveIncremental(root, 100, 2500)
	if calls[root] != 0 {
		t.Fatalf("RTL root reflowed %d times", calls[root])
	}
	assertFullSolve(t, root, 100, 2500)
	// Force parent layout after preserving its previous mirrored children.
	s := row.Style
	s.Margin.Left = 3
	row.SetStyle(s)
	SolveIncremental(root, 100, 2500)
	assertFullSolve(t, root, 100, 2500)
}

func TestIncrementalScrollContentGrows(t *testing.T) {
	root, _, heights := boundaryRows(true)
	row := root.Children[23]
	row.ScrollY = true
	Solve(root, 100, 2500)
	*heights[23] = 50
	row.Children[0].MarkDirty()
	calls := countFlex(t)
	SolveIncremental(root, 100, 2500)
	if calls[root] != 0 || row.Content.H != 50 || row.Rect.H != 20 {
		t.Fatalf("root=%d row rect=%v content=%v", calls[root], row.Rect, row.Content)
	}
	assertFullSolve(t, root, 100, 2500)
}

func absoluteFixture() (*Node, *Node, *float32) {
	height := float32(10)
	leaf := &Node{Measure: func(w, h float32) geom.Size { return geom.Size{W: 20, H: height} }}
	abs := &Node{Style: Style{Absolute: true, Width: 60, Height: 60, Pos: Pos{Left: 8, Top: 9, Right: layout.Unset, Bottom: layout.Unset}}, Children: []*Node{leaf}}
	root := &Node{Children: []*Node{box(30, 20), abs}}
	return root, abs, &height
}

func TestIncrementalAbsolutePosOnly(t *testing.T) {
	root, abs, _ := absoluteFixture()
	Solve(root, 200, 200)
	sibling := root.Children[0].Rect
	s := abs.Style
	s.Pos.Left = 31
	abs.SetStyle(s)
	calls := countFlex(t)
	SolveIncremental(root, 200, 200)
	if calls[root] != 1 || calls[abs] != 0 || abs.Rect.X != 31 || root.Children[0].Rect != sibling {
		t.Fatalf("parent=%d abs=%d rect=%+v sibling=%+v", calls[root], calls[abs], abs.Rect, root.Children[0].Rect)
	}
	assertFullSolve(t, root, 200, 200)
}

func TestIncrementalAbsoluteInnerOnly(t *testing.T) {
	root, abs, height := absoluteFixture()
	Solve(root, 200, 200)
	*height = 35
	abs.Children[0].MarkDirty()
	calls := countFlex(t)
	SolveIncremental(root, 200, 200)
	if calls[root] != 0 || calls[abs] != 1 {
		t.Fatalf("parent=%d abs=%d", calls[root], calls[abs])
	}
	assertFullSolve(t, root, 200, 200)
}

func TestReattachSameChildPointer(t *testing.T) {
	root, _, heights := boundaryRows(true)
	Solve(root, 100, 2500)
	kids := append([]*Node(nil), root.Children...)
	row := kids[0]
	row.Children[0].MarkDirty()
	root.SetChildren(kids[1:])
	if row.Parent() != nil || row.arranged || row.nmemo != 0 {
		t.Fatal("removed node retains old parent/cache")
	}
	if self, desc := row.Dirty(); self || desc {
		t.Fatal("removed node retains dirty flags")
	}
	SolveIncremental(root, 100, 2500)
	*heights[0] = 35
	root.SetChildren(kids)
	SolveIncremental(root, 100, 2500)
	if row.Parent() != root {
		t.Fatal("reattached parent missing")
	}
	assertFullSolve(t, root, 100, 2500)
}

func TestDirtyThenFullSolveThenIncremental(t *testing.T) {
	root, measures, heights := boundaryRows(true)
	Solve(root, 100, 2500)
	leaf := root.Children[23].Children[0]
	*heights[23] = 15
	leaf.MarkDirty()
	leaf.MarkDirty()
	Solve(root, 100, 2500)
	for _, n := range flatten(root) {
		if self, desc := n.Dirty(); self || desc {
			t.Fatal("dirty flags survived full solve")
		}
	}
	for _, c := range measures {
		*c = 0
	}
	calls := countFlex(t)
	SolveIncremental(root, 100, 2500)
	if len(calls) != 0 || *measures[23] != 0 {
		t.Fatal("clean frame revisited after full solve")
	}
	*heights[23] = 17
	leaf.MarkDirty()
	leaf.MarkDirty()
	SolveIncremental(root, 100, 2500)
	if calls[root] != 0 || calls[root.Children[23]] != 1 {
		t.Fatalf("root=%d row=%d", calls[root], calls[root.Children[23]])
	}
	assertFullSolve(t, root, 100, 2500)
}

func TestSolveAtIncrementalOverlay(t *testing.T) {
	root, abs, height := absoluteFixture()
	size := SolveAt(root, 200, 200, false, false)
	if size != (geom.Size{W: 30, H: 20}) {
		t.Fatalf("initial %v", size)
	}
	calls := countFlex(t)
	*height = 40
	abs.Children[0].MarkDirty()
	size = SolveAtIncremental(root, 200, 200, false, false)
	if calls[root] != 0 || size != (geom.Size{W: 30, H: 20}) {
		t.Fatalf("stable root=%d size=%v", calls[root], size)
	}
	flow := root.Children[0]
	s := flow.Style
	s.Height = 45
	flow.SetStyle(s)
	size = SolveAtIncremental(root, 200, 200, false, false)
	if calls[root] != 1 || size != (geom.Size{W: 30, H: 45}) {
		t.Fatalf("resized root=%d size=%v", calls[root], size)
	}
	want := cloneTree(root)
	SolveAt(want, 200, 200, false, false)
	assertSameLayout(t, root, want)
}

func TestFullSolveRawRemovalDoesNotMarkOldParent(t *testing.T) {
	leaf := &Node{Measure: func(w, h float32) geom.Size { return geom.Size{W: 10, H: 20} }}
	root := &Node{Children: []*Node{leaf}}
	Solve(root, 100, 100)
	root.Children = nil
	Solve(root, 100, 100)
	leaf.MarkDirty()
	if leaf.Parent() != nil {
		t.Fatal("removed leaf still has old parent")
	}
	if self, desc := root.Dirty(); self || desc {
		t.Fatal("removed leaf marked old parent")
	}
	SolveIncremental(root, 100, 100)
	assertFullSolve(t, root, 100, 100)
}

func TestDetachStaleSubtreePreservesMovedDirtyChild(t *testing.T) {
	leaf, sibling := &Node{}, &Node{}
	stale := &Node{Children: []*Node{leaf}}
	oldHost := &Node{Children: []*Node{stale}}
	root := &Node{Children: []*Node{oldHost}}
	Solve(root, 100, 100)

	// A full frame moves the leaf out of a removed subtree without
	// visiting the now detached nodes to rewrite their Children slices.
	root.Children = []*Node{leaf}
	Solve(root, 100, 100)
	newHost := &Node{}
	root.SetChildren([]*Node{newHost})
	newHost.SetChildren([]*Node{leaf, sibling})
	SolveIncremental(root, 100, 100)

	sibling.MarkDirty()
	leaf.MarkDirty()
	// A later build removes the stale subtree while the moved leaf is
	// already linked in its current parent's dirty-child list.
	oldHost.SetChildren(nil)
	leaf.MarkDirty()
	count := 0
	for child := newHost.dirtyChild; child != nil; child = child.dirtyNext {
		count++
		if count > len(newHost.Children) {
			t.Fatal("dirty-child list contains a cycle")
		}
	}
	if count != 2 || leaf.Parent() != newHost || !leaf.dirtySelf || !sibling.dirtySelf {
		t.Fatal("detaching a stale subtree lost the moved child's layout state")
	}
	SolveIncremental(root, 100, 100)
	assertFullSolve(t, root, 100, 100)
}

func TestSetStyleInvalidatesMeasurementOfParentField(t *testing.T) {
	leaf := &Node{Style: Style{NoStretch: true}}
	leaf.Measure = func(w, h float32) geom.Size { return geom.Size{W: 10 + leaf.Margin.Top, H: 20} }
	root := &Node{Children: []*Node{leaf}}
	Solve(root, 100, 100)
	s := leaf.Style
	s.Margin.Top = 10
	leaf.SetStyle(s)
	SolveIncremental(root, 100, 100)
	if leaf.Rect.W != 20 {
		t.Fatalf("measurement width %v, want 20", leaf.Rect.W)
	}
	assertFullSolve(t, root, 100, 100)
}
