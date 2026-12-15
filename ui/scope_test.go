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
