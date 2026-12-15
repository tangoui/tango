//go:build tango_dev

package ui

import (
	"strings"
	"testing"
	"time"
)

func TestPurityProbeCatchesPlainGlobalRead(t *testing.T) {
	var reported []string
	purityReport = func(site string) { reported = append(reported, site) }
	defer func() { purityReport = nil }()
	ordinary := "x"
	tick := NewSignal(0)
	d := NewDriver(func(c *Context) {
		Scope(c, "ticker", func() { _ = tick.Get(c) })
		Scope(c, "bad", func() { Text(c, ordinary) })
	}, DriverOptions{Width: 100, Height: 70})
	defer d.r.Close()
	d.Frame()
	ordinary = "y"
	if d.NeedsFrame() {
		t.Fatal("probe requested a frame")
	}
	for i := 1; i <= 120; i++ {
		d.Advance(20 * time.Millisecond)
		tick.Set(i)
		d.Frame()
	}
	if len(reported) != 1 || !strings.Contains(reported[0], "purity_dev_test.go") {
		t.Fatalf("reported %v", reported)
	}
}

func TestPurityProbeQuietForPureScope(t *testing.T) {
	var reported []string
	purityReport = func(site string) { reported = append(reported, site) }
	defer func() { purityReport = nil }()
	s, tick := NewSignal("x"), NewSignal(0)
	d := NewDriver(func(c *Context) {
		Scope(c, "tick", func() { _ = tick.Get(c) })
		Scope(c, "ok", func() { Text(c, s.Get(c)) })
	}, DriverOptions{Width: 100, Height: 70})
	defer d.r.Close()
	d.Frame()
	for i := 1; i <= 120; i++ {
		d.Advance(20 * time.Millisecond)
		tick.Set(i)
		d.Frame()
	}
	if len(reported) != 0 {
		t.Fatalf("false positive %v", reported)
	}
}
