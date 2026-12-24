package ui

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/theme"
)

func chainMotionClick(t *testing.T, d *Driver, prefix string) {
	t.Helper()
	for _, n := range d.A11yFindAll(a11y.RoleButton, "") {
		if strings.HasPrefix(n.Name, prefix) {
			p := chatCenter(n.Bounds)
			d.Inject(input.Pointer{Kind: input.Press, Pos: p})
			d.Inject(input.Pointer{Kind: input.Release, Pos: p})
			d.Frame()
			return
		}
	}
	t.Fatalf("missing button %q", prefix)
}

func chainMotionPage(c *Context, overall bool) {
	w := ThoughtChain(c, []ChainItem{
		{Title: "Plan", Status: ChainSuccess, Content: func() {
			Text(c, "Detail one").Layout(layout.H(24))
			Text(c, "Detail two").Layout(layout.H(24))
		}},
		{Title: "Done", Status: ChainSuccess},
	})
	if overall {
		w.Title("Thinking").DefaultCollapsed()
	}
	Text(c, "After chain")
}

func TestThoughtChainFoldMotion(t *testing.T) {
	for _, flavor := range menuMotionThemes {
		for _, dark := range []bool{false, true} {
			mode, th := "light", flavor.make()
			if dark {
				mode, th = "dark", flavor.make(theme.Dark())
			}
			for _, overall := range []bool{true, false} {
				name, trigger := "item", "Plan"
				if overall {
					name, trigger = "chain", "Thinking"
				}
				t.Run(flavor.name+"/"+mode+"/"+name, func(t *testing.T) {
					d := NewDriver(func(c *Context) {
						Scope(c, "chain", func() { chainMotionPage(c, overall) })
					}, DriverOptions{Width: 360, Height: 300, Animations: true, Accessibility: true, Theme: th})
					defer d.r.Close()
					d.Settle()
					at := func() float32 { return mustFindText(t, d, "After chain").Y }
					closed := at()
					chainMotionClick(t, d, trigger)
					first := at()
					menuMotionStep(d, flavor.duration/2)
					mid := at()
					menuMotionStep(d, flavor.duration)
					full := at()
					if math.Abs(float64(closed-first)) > 1 || !(closed < mid && mid < full) {
						t.Errorf("open: %g -> %g -> %g -> %g", closed, first, mid, full)
					}
					chainMotionClick(t, d, trigger)
					first = at()
					menuMotionStep(d, flavor.duration/3)
					mid = at()
					if math.Abs(float64(full-first)) > 1 || !(closed < mid && mid < full) {
						t.Errorf("close: full=%g first=%g mid=%g closed=%g", full, first, mid, closed)
					}
					chainMotionClick(t, d, trigger)
					if math.Abs(float64(at()-mid)) > 1 {
						t.Errorf("reverse jumped from %g to %g", mid, at())
					}
					d.Settle()
					chainMotionClick(t, d, trigger)
					d.Settle()
					if math.Abs(float64(at()-closed)) > .01 || d.NeedsFrame() {
						t.Errorf("settled height=%g want=%g needsFrame=%v", at(), closed, d.NeedsFrame())
					}
					if dir := os.Getenv("TANGO_MOTION2_SHOTS"); dir != "" {
						for _, direction := range []string{"open", "close"} {
							chainMotionClick(t, d, trigger)
							for i, stage := range []string{"000", "025", "050", "075", "100"} {
								if i != 0 {
									menuMotionStep(d, flavor.duration/4)
								}
								if err := d.SavePNG(filepath.Join(dir, "thought-"+flavor.name+"-"+mode+"-"+name+"-"+direction+"-"+stage+".png")); err != nil {
									t.Fatal(err)
								}
							}
							d.Settle()
						}
					}
				})
			}
		}
	}
}

func TestThoughtChainFoldNoMotion(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		d := NewDriver(func(c *Context) { chainMotionPage(c, true) }, DriverOptions{Width: 360, Height: 300, Accessibility: true, Animations: reduced, ReduceMotion: reduced})
		d.Settle()
		chainMotionClick(t, d, "Thinking")
		if _, ok := d.FindText("Plan"); !ok || d.r.Animating() {
			t.Error("expected immediate opening")
		}
		chainMotionClick(t, d, "Thinking")
		if _, ok := d.FindText("Plan"); ok || d.r.Animating() {
			t.Error("expected immediate closing")
		}
		d.r.Close()
	}
}

func TestThoughtChainFoldScopeCounts(t *testing.T) {
	for _, size := range []int{100, 1000} {
		d := NewDriver(func(c *Context) {
			Scope(c, "chain", func() { chainMotionPage(c, true) })
			Scope(c, "siblings", func() {
				for range size {
					Text(c, "Unchanged")
				}
			})
		}, DriverOptions{Width: 360, Height: 300, Animations: true, Accessibility: true})
		d.Settle()
		chainMotionClick(t, d, "Thinking")
		for range 4 {
			work, page := countProInteraction(d, func() { menuMotionStep(d, 20*time.Millisecond) })
			if work.scopes != 1 || work.nodes != 0 || page != 0 {
				t.Errorf("%d siblings: rebuild=%+v page=%d", size, work, page)
			}
		}
		d.r.Close()
	}
}
