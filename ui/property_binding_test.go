package ui

import (
	"bytes"
	"fmt"
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
)

func TestTextOfUpdatesWithoutRebuildingScope(t *testing.T) {
	value := NewSignal("one")
	builds := 0
	bound := NewDriver(func(c *Context) {
		Column(c, func() {
			builds++
			TextOf(c, func() string { return value.Get(c) })
		})
	}, DriverOptions{Width: 240, Height: 80, Accessibility: true})
	plain := NewDriver(func(c *Context) {
		Column(c, func() { Text(c, value.Get(c)) })
	}, DriverOptions{Width: 240, Height: 80, Accessibility: true})
	t.Cleanup(bound.Runner().Close)
	t.Cleanup(plain.Runner().Close)
	bound.Frame()
	plain.Frame()

	builds = 0
	value.Set("a longer value")
	got, want := bound.Frame(), plain.Frame()
	if builds != 0 {
		t.Errorf("one bound change rebuilt its scope %d times", builds)
	}
	if _, ok := bound.A11yFind(a11y.RoleText, "a longer value"); !ok {
		t.Error("updated text is missing from the accessibility tree")
	}
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Error("bound text differs from ordinary text after relayout")
	}
}

func TestTextfTracksSignalsComputedAndFields(t *testing.T) {
	type record struct{ score int }
	value := NewSignal(7)
	parent := NewSignal(record{score: 3})
	score := Field(parent, func(r *record) *int { return &r.score })
	double := NewComputed(func(c *Context) int { return 2 * value.Get(c) })
	builds := 0
	driver := NewDriver(func(c *Context) {
		builds++
		Textf(c, "%s %d/%02d/%d", "Score", value, double, score)
	}, DriverOptions{Width: 240, Height: 80, Accessibility: true})
	t.Cleanup(driver.Runner().Close)
	driver.Frame()

	for _, step := range []struct {
		update func()
		name   string
	}{
		{func() { value.Set(4) }, "Score 4/08/3"},
		{func() { parent.Set(record{score: 9}) }, "Score 4/08/9"},
	} {
		builds = 0
		step.update()
		driver.Frame()
		if _, ok := driver.A11yFind(a11y.RoleText, step.name); !ok {
			t.Errorf("formatted text %q is missing", step.name)
		}
		if builds != 0 {
			t.Errorf("format source change rebuilt the page %d times", builds)
		}
	}
}

func TestTextOfReplacesBindingAndReleasesItOnRemoval(t *testing.T) {
	first := NewSignal("first")
	second := NewSignal("second")
	which := NewSignal(2)
	calls := [2]int{}
	driver := NewDriver(func(c *Context) {
		switch index := which.Get(c); index {
		case 0, 1:
			source := first
			if index == 1 {
				source = second
			}
			TextOf(c, func() string {
				calls[index]++
				return source.Get(c)
			})
		}
	}, DriverOptions{Width: 240, Height: 80, Accessibility: true})
	t.Cleanup(driver.Runner().Close)
	driver.Frame()
	idleObservers := driver.Runner().c.graph.ObserverCount()

	which.Set(0)
	driver.Frame()
	which.Set(1)
	driver.Frame()
	calls = [2]int{}
	first.Set("stale")
	driver.Frame()
	if calls[0] != 0 {
		t.Errorf("replaced binding ran %d times", calls[0])
	}
	second.Set("current")
	driver.Frame()
	if _, ok := driver.A11yFind(a11y.RoleText, "current"); !ok {
		t.Error("replacement binding did not update the text")
	}

	which.Set(2)
	driver.Frame()
	if got := driver.Runner().c.graph.ObserverCount(); got != idleObservers {
		t.Errorf("observer count after removing the label = %d, want %d", got, idleObservers)
	}
	calls = [2]int{}
	first.Set("removed first")
	second.Set("removed second")
	driver.Frame()
	if calls != [2]int{} {
		t.Errorf("removed node still evaluates its bindings: %v", calls)
	}
	if got := driver.Runner().c.graph.ObserverCount(); got != idleObservers {
		t.Errorf("observer count after updating removed sources = %d, want %d", got, idleObservers)
	}
}

func TestLabelColorOfRepaintsWithSameGeometry(t *testing.T) {
	value := NewSignal(color.NRGBA{R: 255, A: 255})
	var label *Label
	builds := 0
	bound := NewDriver(func(c *Context) {
		builds++
		label = Text(c, "Tint").ColorOf(func() color.NRGBA { return value.Get(c) })
	}, DriverOptions{Width: 240, Height: 80})
	plain := NewDriver(func(c *Context) {
		Text(c, "Tint").Color(value.Get(c))
	}, DriverOptions{Width: 240, Height: 80})
	t.Cleanup(bound.Runner().Close)
	t.Cleanup(plain.Runner().Close)
	bound.Frame()
	before, _ := bound.Runner().c.RectOf(label.ID())

	builds = 0
	value.Set(color.NRGBA{B: 255, A: 255})
	got, want := bound.Frame(), plain.Frame()
	if after, ok := bound.Runner().c.RectOf(label.ID()); !ok || after != before || after.Empty() {
		t.Errorf("color update changed label bounds from %v to %v", before, after)
	}
	if builds != 0 {
		t.Errorf("color update rebuilt the page %d times", builds)
	}
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Error("bound color differs from ordinary color")
	}
}

func TestTextOfSingleValueWorkIsIndependentOfTreeSize(t *testing.T) {
	// The development checks walk the whole tree by design.
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	t.Setenv("TANGO_PAINT_SHADOW", "0")
	type frameWork struct {
		visits, recordsCopied, indexWrites, commandsCopied int
	}
	var baseline frameWork
	for _, size := range []int{1000, 10000, 100000} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			value := NewSignal("A")
			var label *Label
			builds := 0
			rig := newDamageRig(t, func(c *Context) {
				Column(c, func() {
					builds++
					label = TextOf(c, func() string { return value.Get(c) }).Layout(layout.Size(40, 24))
				}, layout.Size(40, 24))
				Comp(c, buildPaintFixedCostShell, size)
			}, &damageWin{size: geom.Size{W: 400, H: float32(300 + size*2)}, scale: 1},
				RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
			t.Cleanup(rig.r.Close)
			rig.frame(t)
			rig.frame(t)
			builds = 0

			value.Set("B")
			rig.frame(t)
			if label.s != "B" {
				t.Fatalf("single value update left text at %q", label.s)
			}
			paint := &rig.r.c.paintSubtrees
			work := frameWork{paint.visited, paint.recordsCopied, paint.indexWrites, rig.r.paintBuffer.copiedCommands}
			if size == 1000 {
				baseline = work
			}
			if work != baseline {
				t.Errorf("paint work = %+v, want the 1k result %+v", work, baseline)
			}

			allocs := testing.AllocsPerRun(20, func() {
				if value.Peek() == "B" {
					value.Set("A")
				} else {
					value.Set("B")
				}
				rig.frame(t)
			})
			t.Logf("static nodes=%d frame work=%+v allocs/op=%.2f", size, work, allocs)
			limit := 10.0
			if showCheck {
				limit = 16 // the development diagnostics add a few per frame, at any size
			}
			if allocs >= limit {
				t.Errorf("single value update allocated %.2f objects per frame, want fewer than %v", allocs, limit)
			}
			if builds != 0 {
				t.Errorf("bound updates rebuilt their scope %d times", builds)
			}
		})
	}
}

func TestBoxBgOfRepaintsWithoutRebuildingScope(t *testing.T) {
	value := NewSignal(color.NRGBA{R: 255, A: 255})
	builds := 0
	bound := NewDriver(func(c *Context) {
		builds++
		Div(c, layout.Size(40, 24)).BgOf(func() color.NRGBA { return value.Get(c) })
	}, DriverOptions{Width: 240, Height: 80})
	plain := NewDriver(func(c *Context) {
		Div(c, layout.Size(40, 24)).Bg(value.Get(c))
	}, DriverOptions{Width: 240, Height: 80})
	t.Cleanup(bound.Runner().Close)
	t.Cleanup(plain.Runner().Close)
	first := append([]byte(nil), bound.Frame().Pix...)

	builds = 0
	value.Set(color.NRGBA{B: 255, A: 255})
	got, want := bound.Frame(), plain.Frame()
	if builds != 0 {
		t.Errorf("background update rebuilt the page %d times", builds)
	}
	if bytes.Equal(got.Pix, first) {
		t.Error("background update left pixels unchanged")
	}
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Error("bound background differs from ordinary background")
	}
}
