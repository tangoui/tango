package reactive

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func testParent(_ int, v int) (int, bool) { return v, v != 0 }

func randomTreeParent(_ int, val int) (int, bool) { return -(val % 30) - 1, val%3 != 0 }

func referenceTree(rows []testEntry[int], parent func(int, int) (int, bool)) map[int][]testEntry[int] {
	exists := map[int]bool{}
	parents := map[int]int{}
	for _, row := range rows {
		exists[row.key] = true
	}
	for _, row := range rows {
		if p, ok := parent(row.key, row.val); ok && exists[p] {
			parents[row.key] = p
		}
	}
	cycle := map[int]bool{}
	for _, row := range rows {
		seen := map[int]bool{}
		k := row.key
		for p, ok := parents[k]; ok && !seen[k]; p, ok = parents[k] {
			seen[k] = true
			k = p
		}
		cycle[row.key] = k == row.key && seen[k]
	}
	children := map[int][]testEntry[int]{}
	for _, row := range rows {
		p := parents[row.key]
		if cycle[row.key] {
			p = 0
		}
		children[p] = append(children[p], row)
	}
	return children
}

func TestChildrenRandom(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource[int, int](nil, nil)
	tree := newChildren(src, randomTreeParent, nil)
	g.NewObserver(0, func() { ReadLen(g, tree.Roots()) }).Run()
	rng := rand.New(rand.NewPCG(570, 21))
	for step := range 10_000 {
		randomCollectionEdit(src, rng, step+1)
		g.Drain()
		rows := snapshotEntries[int](src.Latest())
		want := referenceTree(rows, randomTreeParent)
		if got := snapshotEntries(tree.Roots().resolve(g).view()); !slices.Equal(got, want[0]) {
			t.Fatalf("step %d: roots = %v, want %v", step, got, want[0])
		}
		for _, row := range rows {
			if got := snapshotEntries(tree.ChildrenOf(row.key).resolve(g).view()); !slices.Equal(got, want[row.key]) {
				t.Fatalf("step %d: children of %d = %v, want %v", step, row.key, got, want[row.key])
			}
		}
	}
}

func TestChildrenReparentSubtree(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1, 2, 3, 4, 5}, []int{0, 0, 1, 3, 1})
	tree := newChildren(src, testParent, nil)
	expanded := NewCollectionSource([]int{1, 2, 3}, make([]struct{}, 3))
	flat := newFlatten(tree, expanded)
	g.NewObserver(0, func() { ReadLen(g, flat) }).Run()
	src.Update(3, 2)
	g.Drain()
	if got := snapshotEntries(tree.ChildrenOf(1).resolve(g).view()); !slices.Equal(got, []testEntry[int]{{5, 1}}) {
		t.Fatalf("old parent's children = %v", got)
	}
	if got := snapshotEntries(tree.ChildrenOf(2).resolve(g).view()); !slices.Equal(got, []testEntry[int]{{3, 2}}) {
		t.Fatalf("new parent's children = %v", got)
	}
	want := []testEntry[flatRow[int, int]]{
		{1, flatRow[int, int]{1, 0, 0, true}}, {5, flatRow[int, int]{5, 1, 1, false}},
		{2, flatRow[int, int]{2, 0, 0, true}}, {3, flatRow[int, int]{3, 2, 1, true}}, {4, flatRow[int, int]{4, 3, 2, false}},
	}
	if got := snapshotEntries(flat.resolve(g).view()); !slices.Equal(got, want) {
		t.Fatalf("flattened rows = %v, want %v", got, want)
	}
}

func TestChildrenOrphanAttachesWhenParentAppears(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{3}, []int{9})
	tree := newChildren(src, testParent, nil)
	children := tree.ChildrenOf(9)
	root := g.NewObserver(0, func() { ReadLen(g, tree.Roots()) })
	watch := g.NewObserver(0, func() { ReadLen(g, children) })
	root.Run()
	watch.Run()
	if got := snapshotEntries(tree.Roots().resolve(g).view()); !slices.Equal(got, []testEntry[int]{{3, 9}}) || ReadLen(g, children) != 0 {
		t.Fatalf("orphan roots = %v", got)
	}
	src.Insert(-1, 9, 0)
	g.Drain()
	if got := snapshotEntries(children.resolve(g).view()); !slices.Equal(got, []testEntry[int]{{3, 9}}) || !watch.Dirty() {
		t.Fatalf("attached children = %v, dirty = %v", got, watch.Dirty())
	}
}

func TestChildrenCycleBecomesRootsAndCanBreak(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1, 2, 3, 4}, []int{2, 3, 1, 3})
	reports := 0
	tree := newChildren(src, testParent, func(*Graph) { reports++ })
	g.NewObserver(0, func() { ReadLen(g, tree.Roots()) }).Run()
	if got := snapshotEntries(tree.Roots().resolve(g).view()); !slices.Equal(got, []testEntry[int]{{1, 2}, {2, 3}, {3, 1}}) || reports != 1 {
		t.Fatalf("cycle roots = %v, reports = %d", got, reports)
	}
	src.Update(2, 0)
	g.Drain()
	if got := snapshotEntries(tree.Roots().resolve(g).view()); !slices.Equal(got, []testEntry[int]{{2, 0}}) {
		t.Fatalf("roots after breaking cycle = %v", got)
	}
	if got := snapshotEntries(tree.ChildrenOf(1).resolve(g).view()); !slices.Equal(got, []testEntry[int]{{3, 1}}) {
		t.Fatalf("restored children of 1 = %v", got)
	}
}

func TestChildrenReportsCycleReplacingAnotherInBatch(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1, 2, 3, 4}, []int{2, 1, 0, 3})
	reports := 0
	tree := newChildren(src, testParent, func(*Graph) { reports++ })
	g.NewObserver(0, func() { ReadLen(g, tree.Roots()) }).Run()
	src.Batch(func(b *CollectionBatch[int, int]) {
		b.Update(1, 0)
		b.Update(3, 4)
	})
	g.Drain()
	if reports != 2 {
		t.Fatalf("reports = %d, want 2", reports)
	}
}

func TestChildrenIndexSurvivesArenaGrowthAndReuse(t *testing.T) {
	g := NewGraph(nil)
	defer g.Close()
	src := NewCollectionSource([]int{1, 2, 3}, []int{0, 1, 2})
	tree := newChildren(src, testParent, nil)
	g.NewObserver(0, func() { ReadLen(g, tree.Roots()) }).Run()

	// Growing the order arena relocates its backing storage. Preferred paths
	// and wanted-parent lists must still resolve through the same row IDs.
	for k := 4; k <= 512; k++ {
		src.Insert(-1, k, k-1)
	}
	g.Drain()

	// Recycle an ID whose former node had both an incoming and outgoing link.
	src.Remove(2)
	src.Insert(-1, 513, 512)
	g.Drain()
	if got := snapshotEntries(tree.Roots().resolve(g).view()); !slices.Equal(got, []testEntry[int]{{1, 0}, {3, 2}}) {
		t.Fatalf("roots after deleting parent = %v", got)
	}
	if got := snapshotEntries(tree.ChildrenOf(512).resolve(g).view()); !slices.Equal(got, []testEntry[int]{{513, 512}}) {
		t.Fatalf("children after recycling row = %v", got)
	}

	src.Insert(1, 2, 1)
	g.Drain()
	if got := snapshotEntries(tree.ChildrenOf(2).resolve(g).view()); !slices.Equal(got, []testEntry[int]{{3, 2}}) {
		t.Fatalf("children after reinserting parent = %v", got)
	}
	if got := snapshotEntries(tree.Roots().resolve(g).view()); !slices.Equal(got, []testEntry[int]{{1, 0}}) {
		t.Fatalf("roots = %v", got)
	}
}
