package ui

import (
	"cmp"
	"math"
	"strconv"
	"testing"
)

func TestSumFloatToleranceAndPeriodicRecompute(t *testing.T) {
	src := NewCollection(Entry[int, float64]{1, 0.1}, Entry[int, float64]{2, 0.2}, Entry[int, float64]{3, 0.3})
	calls := 0
	sum := Sum(src, func(_ int, v float64) float64 { calls++; return v })
	var got float64
	r := NewRunner(func(c *Context) { got = sum.Get(c) }, RunnerOptions{})
	defer r.Close()
	r.build()
	calls = 0
	for i := 1; i <= 4096; i++ {
		v := float64(i%23) / 29
		src.Update(1, v)
		r.walkRound()
		want := v + 0.2 + 0.3
		if math.Abs(got-want) > math.Abs(want)*1e-9 {
			t.Fatalf("step %d: sum = %.17g, want %.17g", i, got, want)
		}
		if i < 4096 && calls != i {
			t.Fatalf("step %d: f called %d times, want %d", i, calls, i)
		}
	}
	if calls < 4098 {
		t.Fatalf("periodic scan did not run, calls = %d", calls)
	}
}

func TestCountTracksInsertRemove(t *testing.T) {
	src := NewCollection(Entry[int, int]{1, 4})
	count := Count(src)
	var got, runs int
	r := NewRunner(func(c *Context) { got = count.Get(c); runs++ }, RunnerOptions{})
	defer r.Close()
	r.build()
	src.Update(1, 6)
	r.walkRound()
	if runs != 1 || got != 1 {
		t.Fatalf("after update: count = %d, runs = %d", got, runs)
	}
	src.Insert(-1, 2, 8)
	r.walkRound()
	if got != 2 {
		t.Fatalf("after insert: count = %d", got)
	}
	src.Remove(1)
	r.walkRound()
	if got != 1 {
		t.Fatalf("after removal: count = %d", got)
	}
}

type operatorScopeRow struct {
	view View[int, int]
	key  int
	runs *[20]int
}

func buildOperatorScopeRow(c *Context, p operatorScopeRow) {
	p.runs[p.key]++
	v, _ := p.view.Get(c, p.key)
	Text(c, strconv.Itoa(v))
}

func TestOpsInScopesRerunOnlyAffectedRows(t *testing.T) {
	src := NewCollection[int, int]()
	for i := range 30 {
		src.Insert(-1, i, i*10)
	}
	view := Sort(Filter(src, func(*Context, int, int) bool { return true }), func(_ *Context, a, b Entry[int, int]) int { return cmp.Compare(a.Val, b.Val) })
	var runs [20]int
	d := NewDriver(func(c *Context) {
		for i := range min(20, view.Len(c)) {
			key := view.KeyAt(c, i)
			Comp(c, buildOperatorScopeRow, operatorScopeRow{view, key, &runs})
		}
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	src.Update(10, 101)
	d.Frame()
	for i, got := range runs {
		want := 1
		if i == 10 {
			want = 2
		}
		if got != want {
			t.Fatalf("row %d ran %d times, want %d", i, got, want)
		}
	}
	if _, ok := d.FindText("101"); !ok {
		t.Fatal("edited value did not reach the rendered row")
	}
}

func TestOpsTwoWindowsIndependent(t *testing.T) {
	src := NewCollection(Entry[int, int]{1, 10}, Entry[int, int]{2, 20})
	calls := 0
	view := Map(Filter(src, func(*Context, int, int) bool { return true }), func(_ *Context, _, v int) int { calls++; return v * 2 })
	var a, b int
	first := NewRunner(func(c *Context) { a, _ = view.Get(c, 1) }, RunnerOptions{})
	second := NewRunner(func(c *Context) { b, _ = view.Get(c, 1) }, RunnerOptions{})
	defer first.Close()
	defer second.Close()
	first.build()
	second.build()
	if a != 20 || b != 20 || calls != 4 {
		t.Fatalf("warmup values = (%d,%d), callbacks = %d", a, b, calls)
	}
	src.Update(1, 11)
	first.walkRound()
	src.Update(1, 12)
	second.walkRound()
	if a != 22 || b != 24 {
		t.Fatalf("pinned values = (%d,%d), want (22,24)", a, b)
	}
	first.Close()
	src.Update(1, 13)
	second.walkRound()
	if a != 22 || b != 26 || calls != 7 {
		t.Fatalf("after closing one window values = (%d,%d), callbacks = %d", a, b, calls)
	}
}

type externalOperatorTree struct {
	root     View[int, int]
	children View[int, int]
}

func (t externalOperatorTree) Roots() View[int, int] { return t.root }
func (t externalOperatorTree) ChildrenOf(k int) View[int, int] {
	if k == 1 {
		return t.children
	}
	return nil
}

func TestFlattenAcceptsTreeView(t *testing.T) {
	parent := NewCollection(Entry[int, int]{1, 10})
	children := NewCollection(Entry[int, int]{2, 20})
	tw := externalOperatorTree{parent, children}
	expanded := NewCollection(Entry[int, struct{}]{Key: 1})
	out := Flatten[int, int](tw, expanded)
	var rows []FlatRow[int, int]
	r := NewRunner(func(c *Context) {
		rows = rows[:0]
		out.Range(c, 0, out.Len(c), func(_ int, _ int, v FlatRow[int, int]) bool { rows = append(rows, v); return true })
	}, RunnerOptions{})
	defer r.Close()
	r.build()
	children.Insert(-1, 3, 30)
	r.walkRound()
	if len(rows) != 3 || rows[2] != (FlatRow[int, int]{Key: 3, Val: 30, Depth: 1}) {
		t.Fatalf("rows after child insertion = %v", rows)
	}
	expanded.Remove(1)
	r.walkRound()
	if len(rows) != 1 || !rows[0].HasChildren {
		t.Fatalf("rows after collapsing root = %v", rows)
	}
}

func TestFilterTracksCollectionsReadDuringRefresh(t *testing.T) {
	src := NewCollection(Entry[int, int]{1, 10})
	config := NewCollection(Entry[int, int]{2, 5})
	useConfig := NewSignal(false)
	out := Filter(src, func(c *Context, k, v int) bool {
		if !useConfig.Get(c) {
			return true
		}
		minimum, _ := config.Get(c, 2)
		return v >= minimum
	})
	var rows int
	r := NewRunner(func(c *Context) { rows = out.Len(c) }, RunnerOptions{})
	defer r.Close()
	r.build()

	useConfig.Set(true)
	r.walkRound()
	config.Update(2, 20)
	r.walkRound()
	if rows != 0 {
		t.Fatalf("filtered length = %d, want 0", rows)
	}
}

func TestSumRecoversFromFiniteOverflow(t *testing.T) {
	src := NewCollection(Entry[int, float64]{1, math.MaxFloat64}, Entry[int, float64]{2, math.MaxFloat64})
	sum := Sum(src, func(_ int, v float64) float64 { return v })
	r := NewRunner(func(*Context) {}, RunnerOptions{})
	defer r.Close()
	if got := sum.Get(r.Context()); !math.IsInf(got, 1) {
		t.Fatalf("overflowed sum = %g", got)
	}
	src.Update(2, 0)
	r.c.graph.Drain()
	if got := sum.Get(r.Context()); got != math.MaxFloat64 {
		t.Fatalf("sum after overflow cleared = %g", got)
	}
}

func TestSumWithCancellationAcrossExponentRanges(t *testing.T) {
	src := NewCollection(Entry[int, float64]{1, 0x1p900}, Entry[int, float64]{2, -0x1p899}, Entry[int, float64]{3, -0x1p899})
	sum := Sum(src, func(_ int, v float64) float64 { return v })
	var got float64
	r := NewRunner(func(c *Context) { got = sum.Get(c) }, RunnerOptions{})
	defer r.Close()
	r.build()
	src.Insert(-1, 4, 1)
	r.walkRound()
	if got != 1 {
		t.Fatalf("sum after cancellation = %g, want 1", got)
	}
}
