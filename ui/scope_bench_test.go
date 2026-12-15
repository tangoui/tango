package ui

import (
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/geom"
)

var scopeBenchmarkSizes = []int{1_000, 10_000, 100_000}

// BenchmarkScopeOneOfMany uses the ratio of the largest to the smallest
// median isolated/build-ns/op across sizes for step 1 acceptance (< 2).
// Recheck frame/build-ns/op after incremental layout and rendering in steps 3 and 4.
func BenchmarkScopeOneOfMany(b *testing.B) {
	for _, nodes := range scopeBenchmarkSizes {
		b.Run(fmt.Sprintf("n=%d", nodes), func(b *testing.B) {
			b.Run("isolated", func(b *testing.B) {
				benchmarkIsolatedScopeBuild(b, nodes)
			})
			b.Run("frame", func(b *testing.B) {
				benchmarkScopeFrame(b, nodes, false)
			})
		})
	}
}

func BenchmarkFullRebuildBaseline(b *testing.B) {
	for _, nodes := range scopeBenchmarkSizes {
		b.Run(fmt.Sprintf("n=%d", nodes), func(b *testing.B) {
			benchmarkScopeFrame(b, nodes, true)
		})
	}
}

type scopeBenchProps struct {
	value *Signal[int]
	count int
}

func scopeBenchComponent(c *Context, props scopeBenchProps) {
	value := strconv.Itoa(props.value.Get(c))
	Column(c, func() {
		for range props.count {
			Text(c, value)
		}
	})
}

func scopeBenchmarkRunner(b *testing.B, nodes int) (*Runner, *Signal[int]) {
	b.Helper()
	const scopeCount, updatedNodes = 100, 10
	var props [scopeCount]scopeBenchProps
	props[0] = scopeBenchProps{NewSignal(0), updatedNodes}
	remaining := nodes - updatedNodes
	for i := 1; i < len(props); i++ {
		count := remaining / (scopeCount - 1)
		if i <= remaining%(scopeCount-1) {
			count++
		}
		props[i] = scopeBenchProps{NewSignal(0), count}
	}
	r := NewRunner(func(c *Context) {
		for _, prop := range props {
			Comp(c, scopeBenchComponent, prop)
		}
	}, RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true,
		Clock: func() time.Time { return time.Unix(1000, 0) }})
	b.Cleanup(r.Close)
	r.Attach(&damageWin{size: geom.Size{W: 1200, H: 1100}, scale: 1})
	if err := r.Frame(); err != nil {
		b.Fatal(err)
	}
	return r, props[0].value
}

func benchmarkIsolatedScopeBuild(b *testing.B, nodes int) {
	r, signal := scopeBenchmarkRunner(b, nodes)
	var build time.Duration
	value := 0
	b.ReportAllocs()
	for b.Loop() {
		value ^= 1
		signal.Set(value)
		start := time.Now()
		ran := r.walkRound()
		build += time.Since(start)
		if !ran {
			b.Fatal("dirty scope did not run")
		}
	}
	b.ReportMetric(float64(build.Nanoseconds())/float64(b.N), "build-ns/op")
	checkScopeBenchmarkRuns(b, r)
}

func benchmarkScopeFrame(b *testing.B, nodes int, full bool) {
	r, signal := scopeBenchmarkRunner(b, nodes)
	r.measureBuild = true
	var build time.Duration
	value := 0
	b.ReportAllocs()
	for b.Loop() {
		value ^= 1
		signal.Set(value)
		if full {
			r.Invalidate()
		}
		if err := r.Frame(); err != nil {
			b.Fatal(err)
		}
		build += r.buildElapsed
	}
	b.ReportMetric(float64(build.Nanoseconds())/float64(b.N), "build-ns/op")
	if !full {
		checkScopeBenchmarkRuns(b, r)
	}
}

func checkScopeBenchmarkRuns(b *testing.B, r *Runner) {
	b.Helper()
	root := r.c.rootScope
	if root.runs != 1 {
		b.Fatalf("root ran %d times, want 1", root.runs)
	}
	if runs := root.kids[0].runs; runs != uint64(b.N)+1 {
		b.Fatalf("updated scope ran %d times, want %d", runs, b.N+1)
	}
	if slices.ContainsFunc(root.kids[1:], func(s *rscope) bool { return s.runs != 1 }) {
		b.Fatal("an unchanged scope reran")
	}
}

func BenchmarkLegacyPageFrame(b *testing.B) {
	r := NewRunner(fpBenchPage(false), RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true,
		Clock: func() time.Time { return time.Unix(1000, 0) }})
	defer r.Close()
	r.Attach(&damageWin{size: geom.Size{W: 1200, H: 1100}, scale: 1})
	for range 3 {
		if err := r.Frame(); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := r.Frame(); err != nil {
			b.Fatal(err)
		}
	}
}
