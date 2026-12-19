package ui

import (
	"math"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/flexbox"
	"github.com/tangoui/tango/ui/internal/fontrevision"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/theme"
)

func TestThemeRebuildLeavesStyleInvalidationToFullSolve(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	first, second := theme.AntDesign(), theme.AntDesign(theme.Dark())
	var item *node
	var beforeSolveChecks int
	d := NewDriver(func(c *Context) {
		width := float32(35)
		if c.Theme == second {
			width = 50
		}
		item = Div(c, layout.W(width), layout.H(12)).n
		c.beforeLayout(func() {
			if c.Theme != second {
				return
			}
			beforeSolveChecks++
			if got := len(c.layoutTouchStyles); got != 0 {
				t.Errorf("full frame retained %d previous styles", got)
			}
		})
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	r.SetTheme(first)
	d.Frame()
	r.SetTheme(second)
	finish := flexbox.StartFlexCallCount()
	d.Frame()
	calls := finish()
	if !r.layoutFull || beforeSolveChecks != 1 || calls != 1 || item.ln.Rect.W != 50 {
		t.Fatalf("theme frame: full=%v checks=%d flex=%d width=%v", r.layoutFull, beforeSolveChecks, calls, item.ln.Rect.W)
	}
}

func BenchmarkThemeLayoutRebuild(b *testing.B) {
	themes := [2]*theme.Theme{theme.AntDesign(), theme.AntDesign(theme.Dark())}
	d := NewDriver(func(c *Context) {
		Column(c, func() {
			for range 24 {
				Button(c, "保存").Primary()
			}
		})
	}, DriverOptions{Width: 300, Height: 900})
	r := d.Runner()
	b.Cleanup(r.Close)
	d.Frame()
	i := 1
	for b.Loop() {
		r.SetTheme(themes[i])
		d.Frame()
		i ^= 1
	}
}

func TestFullSolveOnGlobalInputs(t *testing.T) {
	global := defaultLocaleNow()
	t.Cleanup(func() { SetDefaultLocale(global) })
	d := NewDriver(func(c *Context) {
		Text(c, "global")
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	assertSolve := func(reason string, full bool) {
		t.Helper()
		d.Frame()
		if got := r.layoutFull; got != full {
			t.Errorf("%s full=%v, want %v", reason, got, full)
		}
	}
	SetDefaultLocale(EnUS)
	assertSolve("first", true)
	assertSolve("idle", false)
	r.Invalidate()
	assertSolve("invalidate", true)
	r.SetTheme(theme.Shadcn())
	assertSolve("theme", true)
	SetDefaultLocale(ZhCN)
	assertSolve("locale", true)
	rtl := *EnUS
	rtl.Dir = RTL
	SetDefaultLocale(&rtl)
	assertSolve("RTL", true)
	r.SetUIScale(1.5)
	assertSolve("scale", true)
	fontrevision.Advance()
	assertSolve("font revision", true)
	assertSolve("unchanged globals", false)
}

func TestResizeUsesIncremental(t *testing.T) {
	wide := NewSignal(float32(30))
	var item *node
	d := NewDriver(func(c *Context) {
		Scope(c, "item", func() {
			item = Div(c, layout.W(wide.Get(c)), layout.H(16)).n
		})
	}, DriverOptions{Width: 220, Height: 160})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	for i := range 8 {
		d.Resize(220+float32(i+1)*7, 160+float32(i))
		d.Frame()
		if r.layoutFull {
			t.Fatalf("resize %d discarded the layout cache", i)
		}
	}
	wide.Set(51)
	d.Frame()
	if r.layoutFull || math.Float32bits(item.ln.Rect.W) != math.Float32bits(51) || item.ln.Rect.H != 16 {
		t.Fatalf("edit after resize: full=%v, got %v, want 51x16", r.layoutFull, item.ln.Rect)
	}
}

func TestIncrementalRetainsUnchangedMeasurements(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	update := NewSignal(false)
	var heights []float32
	d := NewDriver(func(c *Context) {
		Scope(c, "first", func() {
			height := float32(11)
			if update.Get(c) {
				height = 13
			}
			n := Div(c).n
			n.ln.Measure = func(_, _ float32) geom.Size { return geom.Size{W: 23, H: height} }
		})
		Scope(c, "second", func() {
			n := Div(c).n
			n.ln.Measure = func(_, _ float32) geom.Size {
				heights = append(heights, 19)
				return geom.Size{W: 37, H: 19}
			}
		})
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	if len(heights) == 0 {
		t.Fatal("first frame did not measure the second child")
	}
	update.Set(true)
	heights = nil
	d.Frame()
	if len(heights) != 0 {
		t.Fatalf("incremental frame remeasured the unchanged child %d times", len(heights))
	}
}
