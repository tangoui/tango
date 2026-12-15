package ui

import (
	"fmt"
	"runtime"
	"testing"
	"weak"

	"github.com/tangoui/tango/ui/internal/reactive"
)

func TestRootSkipsBuildWhenOnlySignalsWoke(t *testing.T) {
	builds := 0
	d := NewDriver(func(c *Context) { builds++; Text(c, "x") }, DriverOptions{})
	d.Frame()
	d.Runner().sigPending.Store(true)
	d.Frame()
	if builds != 1 {
		t.Fatalf("builds=%d, want 1", builds)
	}
	if _, ok := d.FindText("x"); !ok {
		t.Fatal("retained tree must still paint")
	}
}

func TestInvalidateRebuildsEverything(t *testing.T) {
	builds := 0
	d := NewDriver(func(c *Context) { builds++; Text(c, "x") }, DriverOptions{})
	d.Frame()
	d.Runner().Invalidate()
	d.Frame()
	if builds != 2 {
		t.Fatalf("builds=%d, want 2", builds)
	}
}

func TestEventFrameRebuildsRootTwice(t *testing.T) {
	clicks, builds := 0, 0
	d := NewDriver(func(c *Context) {
		builds++
		Text(c, fmt.Sprintf("n=%d", clicks))
		if Button(c, "b").Clicked() {
			clicks++
		}
	}, DriverOptions{})
	d.Frame()
	builds = 0
	if err := d.ClickLabel("b"); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 || builds != 2 {
		t.Fatalf("clicks=%d builds=%d, want 1 click and 2 builds", clicks, builds)
	}
	if _, ok := d.FindText("n=1"); !ok {
		t.Fatal("click frame must already show n=1")
	}
}

func TestExplicitFrameWithoutCauseRebuilds(t *testing.T) {
	v := "a"
	d := NewDriver(func(c *Context) { Text(c, v) }, DriverOptions{})
	d.Frame()
	v = "b"
	d.Frame()
	if _, ok := d.FindText("b"); !ok {
		t.Fatal("frame without a known cause must rebuild everything")
	}
}

func TestCloseReleasesGraphWithoutFurtherFrames(t *testing.T) {
	shared := NewSignal(1)
	sq := NewComputed(func(c *Context) int { return shared.Get(c) * 2 })
	graph := func() weak.Pointer[reactive.Graph] {
		d := NewDriver(func(c *Context) { _ = shared.Get(c); _ = sq.Get(c) }, DriverOptions{})
		d.Frame()
		g := d.Runner().c.graph
		done := make(chan struct{})
		go func() { d.Runner().Close(); close(done) }()
		<-done
		if !g.Closed() {
			t.Fatal("idle Close must release the graph before returning")
		}
		if _, exists := graphContexts.Load(weak.Make(g)); exists {
			t.Fatal("closed graph still has a context entry")
		}
		return weak.Make(g)
	}()
	runtime.GC()
	runtime.GC()
	if graph.Value() != nil {
		t.Fatal("closed runner's graph still referenced by the shared source or computed")
	}
	runtime.KeepAlive(shared)
	runtime.KeepAlive(sq)
}

func TestCloseDuringBuildCleansUpWhenFrameExits(t *testing.T) {
	shared := reactive.NewSource(1, nil)
	late := reactive.NewSource(2, nil)
	inBuild, release := make(chan struct{}), make(chan struct{})
	first := true
	d := NewDriver(func(c *Context) {
		_ = shared.Read(c.graph)
		if first {
			first = false
			return
		}
		close(inBuild)
		<-release
		Text(c, fmt.Sprint(late.Read(c.graph)))
	}, DriverOptions{})
	d.Frame()
	g := d.Runner().c.graph
	frameDone := make(chan struct{})
	go func() { d.Frame(); close(frameDone) }()
	<-inBuild
	d.Runner().Close()
	if !g.Stopped() || g.Closed() {
		t.Error("Close must stop notifications and leave the active graph intact")
	}
	close(release)
	<-frameDone
	if !g.Closed() {
		t.Fatal("frame exit must run the pending graph close")
	}
}

func TestInvalidFlagCascadeCappedAtThreeRounds(t *testing.T) {
	builds := 0
	d := NewDriver(func(c *Context) { builds++; c.invalid = true }, DriverOptions{})
	d.Frame()
	if builds != 3 {
		t.Fatalf("builds=%d, want 3", builds)
	}
}

func TestScopeRerunsAlone(t *testing.T) {
	a, b := NewSignal(0), NewSignal(0)
	var root, ra, rb int
	d := NewDriver(func(c *Context) {
		root++
		Column(c, func() {
			Scope(c, "a", func() { ra++; Text(c, fmt.Sprintf("a=%d", a.Get(c))) })
			Text(c, "middle")
			Scope(c, "b", func() { rb++; Text(c, fmt.Sprintf("b=%d", b.Get(c))) })
		})
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	a.Set(1)
	d.Frame()
	if root != 1 || ra != 2 || rb != 1 {
		t.Fatalf("root=%d a=%d b=%d", root, ra, rb)
	}
	for _, s := range []string{"a=1", "middle", "b=0"} {
		if _, ok := d.FindText(s); !ok {
			t.Fatalf("missing %q", s)
		}
	}
	first, _ := d.FindText("a=1")
	middle, _ := d.FindText("middle")
	if first.Y >= middle.Y {
		t.Fatal("scope output moved past middle")
	}
}

func TestScopeGrowsAndShrinksInPlace(t *testing.T) {
	n := NewSignal(1)
	d := NewDriver(func(c *Context) {
		Column(c, func() {
			Text(c, "top")
			Scope(c, "list", func() {
				for i := range n.Get(c) {
					Text(c, fmt.Sprintf("row%d", i))
				}
			})
			Text(c, "bottom")
		})
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	n.Set(3)
	d.Frame()
	row, found := d.FindText("row2")
	bottom, _ := d.FindText("bottom")
	if !found || row.Y >= bottom.Y {
		t.Fatal("grown rows must sit before bottom")
	}
	n.Set(0)
	d.Frame()
	if _, ok := d.FindText("row0"); ok {
		t.Fatal("rows must be removed")
	}
	n.Set(2)
	d.Frame()
	row, found = d.FindText("row1")
	top, _ := d.FindText("top")
	bottom, _ = d.FindText("bottom")
	if !found || !(top.Y < row.Y && row.Y < bottom.Y) {
		t.Fatal("regrown rows out of place")
	}
}

func TestScopeRemountResetsState(t *testing.T) {
	show := NewSignal(true)
	d := NewDriver(func(c *Context) {
		if show.Get(c) {
			Scope(c, "x", func() { Text(c, "x") })
		}
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	root := d.Runner().c.rootScope
	if len(root.kids) != 1 {
		t.Fatal("scope not mounted")
	}
	old := root.kids[0]
	show.Set(false)
	d.Frame()
	if len(root.kidByID) != 0 || d.Runner().c.graph.ObserverCount() != 1 {
		t.Fatal("scope or observer leaked")
	}
	show.Set(true)
	d.Frame()
	if len(root.kids) != 1 || old == root.kids[0] {
		t.Fatal("old scope reused across unmount")
	}
}

func TestKeyedScopeKeepsStateOnReorder(t *testing.T) {
	order := NewSignal([]string{"a", "b"})
	d := NewDriver(func(c *Context) {
		for _, k := range order.Get(c) {
			Scope(c, k, func() {
				st := State[int](c, hashID(c.scope, "n"), func() int { return 10 })
				Text(c, fmt.Sprintf("%s:%d", k, *st))
				if k == "b" {
					*st = 99
				}
			})
		}
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	order.Set([]string{"b", "a"})
	d.Frame()
	first, b := d.FindText("b:99")
	second, a := d.FindText("a:10")
	if !a || !b || first.Y >= second.Y {
		t.Fatal("keyed scopes failed to reorder with their retained state")
	}
}
