package ui

import (
	"bytes"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
)

func TestButtonRebuildResetsModifiers(t *testing.T) {
	var button *ButtonW
	styled := true
	page := func(c *Context) {
		button = Button(c, "Apply")
		if styled {
			button.Primary().Danger().Ghost().Large().Disabled(true).Icon(icon.Search)
		}
	}
	options := DriverOptions{Width: 240, Height: 100, Accessibility: true}
	d := NewDriver(page, options)
	t.Cleanup(d.r.Close)
	d.Frame()
	before := button
	styled = false
	d.r.Invalidate()
	rebuilt := bytes.Clone(d.Frame().Pix)
	if button != before {
		t.Fatal("button object changed on rebuild")
	}
	fresh := NewDriver(page, options)
	t.Cleanup(fresh.r.Close)
	if !bytes.Equal(rebuilt, fresh.Frame().Pix) {
		t.Fatal("rebuilt button differs from a fresh button")
	}
}

func TestButtonRebuildAllocationBudget(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	t.Setenv("TANGO_PAINT_SHADOW", "0")
	const count = 120
	r := NewRunner(func(c *Context) {
		for range count {
			Button(c, "Apply")
		}
	}, RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
	r.Attach(&damageWin{size: geom.Size{W: 240, H: 160}, scale: 1})
	t.Cleanup(r.Close)
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	got := testing.AllocsPerRun(12, func() {
		r.Invalidate()
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
	})
	t.Logf("%.0f allocations per rebuild of %d buttons", got, count)
	if got > count*3+75 {
		t.Fatalf("got %.0f allocations, want at most %d", got, count*3+75)
	}
}
