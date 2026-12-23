package ui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/theme"
)

var inlineMotionItems = []MenuItem{
	{Key: "one", Label: "One", Children: []MenuItem{
		{Key: "child", Label: "Child", Children: []MenuItem{
			{Key: "grandchild", Label: "Grandchild"},
			{Key: "other", Label: "Another grandchild"},
		}},
		{Key: "leaf", Label: "Leaf"},
	}},
	{Key: "two", Label: "Two", Children: []MenuItem{
		{Key: "second", Label: "Second child"},
	}},
	{Key: "end", Label: "End"},
}

func menuMotionClick(t *testing.T, d *Driver, label string) {
	t.Helper()
	p := mustFind(t, d, label).Center()
	d.Inject(input.Pointer{Kind: input.Move, Pos: p})
	d.Inject(input.Pointer{Kind: input.Press, Pos: p})
	d.Inject(input.Pointer{Kind: input.Release, Pos: p})
	d.Frame()
}

func menuMotionStep(d *Driver, dt time.Duration) {
	d.Advance(dt)
	d.Frame()
}

var menuMotionThemes = []struct {
	name     string
	make     func(...theme.Option) *theme.Theme
	duration time.Duration
	half     float32
}{
	{"ant", theme.AntDesign, 200 * time.Millisecond, 0.516875},
	{"element", theme.ElementPlus, 300 * time.Millisecond, 0.5},
	{"shadcn", func(opts ...theme.Option) *theme.Theme {
		args := make([]theme.ShadcnArg, len(opts))
		for i, opt := range opts {
			args[i] = opt
		}
		return theme.Shadcn(args...)
	}, 200 * time.Millisecond, 0.684643},
	{"arco", theme.Arco, 200 * time.Millisecond, 0.936307},
}

func TestMenuInlineMotionThemes(t *testing.T) {
	for _, flavor := range menuMotionThemes {
		for _, dark := range []bool{false, true} {
			name := flavor.name
			th := flavor.make()
			if dark {
				name += "-dark"
				th = flavor.make(theme.Dark())
			}
			t.Run(name, func(t *testing.T) {
				d := NewDriver(func(c *Context) {
					Menu(c, inlineMotionItems, nil).Width(240).Show()
				}, DriverOptions{Width: 260, Height: 340, Theme: th, Animations: true})
				defer d.Runner().Close()
				at := func() float32 { return mustFind(t, d, "End").Y }
				d.Settle()
				closed := at()
				menuMotionClick(t, d, "One")
				start := at()
				menuMotionStep(d, flavor.duration/2)
				mid := at()
				menuMotionStep(d, flavor.duration/2)
				full := at()
				if start-closed > 1 || !(closed < mid && mid < full) {
					t.Errorf("expand: closed=%g start=%g mid=%g open=%g", closed, start, mid, full)
				}
				if expected := closed + (full-closed)*flavor.half; math.Abs(float64(mid-expected)) > 1.5 {
					t.Errorf("midpoint %g, want %g from upstream easing", mid, expected)
				}
				menuMotionClick(t, d, "One")
				closing := at()
				menuMotionStep(d, flavor.duration/2)
				middle := at()
				menuMotionStep(d, flavor.duration/2)
				if math.Abs(float64(closing-full)) > .01 || !(closed < middle && middle < full) || at() != closed {
					t.Errorf("collapse: open=%g start=%g mid=%g end=%g want=%g", full, closing, middle, at(), closed)
				}
				if d.NeedsFrame() || d.Runner().Animating() {
					t.Error("completed collapse still requests frames")
				}
				if n := menuMotionCountNode(d.r.c.root, "Leaf"); n != 0 {
					t.Errorf("closed menu still has %d leaf nodes", n)
				}
			})
		}
	}
}

func menuMotionCountNode(n *node, label string) int {
	count := 0
	if n.label == label {
		count++
	}
	for _, child := range n.kids {
		count += menuMotionCountNode(child, label)
	}
	return count
}

func TestMenuInlineMotionAccordionAndInput(t *testing.T) {
	selection := NewSignal("")
	d := NewDriver(func(c *Context) {
		Menu(c, inlineMotionItems, selection).Accordion().DefaultOpen("one").Width(240).Show()
	}, DriverOptions{Width: 260, Height: 340, Animations: true, Accessibility: true})
	defer d.Runner().Close()
	d.Settle()
	before := mustFind(t, d, "Two").Y
	leaf := mustFind(t, d, "Leaf")
	menuMotionClick(t, d, "Two")
	for _, want := range []struct {
		name string
		open bool
	}{{"One", false}, {"Two", true}} {
		n, ok := d.A11yFind(a11y.RoleMenuItem, want.name)
		if !ok || n.States.Has(a11y.Expanded) != want.open {
			t.Errorf("%s Expanded immediately: node=%+v want=%v", want.name, n, want.open)
		}
	}
	if at := mustFind(t, d, "Two").Y; at != before {
		t.Errorf("first closing branch jumped from %g to %g", before, at)
	}
	if _, ok := d.A11yFind(a11y.RoleMenuItem, "Leaf"); ok {
		t.Error("closing leaf exposed to accessibility")
	}
	p := leaf.Center()
	d.Inject(input.Pointer{Kind: input.Press, Pos: p})
	d.Inject(input.Pointer{Kind: input.Release, Pos: p})
	d.Frame()
	if got := selection.Peek(); got != "" {
		t.Errorf("closing leaf was clicked: %q", got)
	}
	if focus := d.A11yFocused(); focus != nil && focus.Name == "Leaf" {
		t.Error("closing leaf received focus")
	}
	menuMotionStep(d, 100*time.Millisecond)
	midTwo := mustFind(t, d, "Two").Y
	midEnd := mustFind(t, d, "End").Y
	d.Settle()
	endTwo := mustFind(t, d, "Two").Y
	endEnd := mustFind(t, d, "End").Y
	if !(endTwo < midTwo && midTwo < before) {
		t.Errorf("first branch did not shrink: %g %g %g", before, midTwo, endTwo)
	}
	if midEnd-midTwo >= endEnd-endTwo || midEnd-midTwo <= mustFind(t, d, "Two").H {
		t.Errorf("second branch did not expand: partial=%g full=%g", midEnd-midTwo, endEnd-endTwo)
	}
}

func TestMenuInlineMotionReduced(t *testing.T) {
	for _, opts := range []DriverOptions{
		{Width: 260, Height: 340},
		{Width: 260, Height: 340, Animations: true, ReduceMotion: true},
	} {
		t.Run(fmt.Sprint(opts.ReduceMotion), func(t *testing.T) {
			d := NewDriver(func(c *Context) { Menu(c, inlineMotionItems, nil).Width(240).Show() }, opts)
			defer d.Runner().Close()
			d.Settle()
			menuMotionClick(t, d, "One")
			if _, ok := d.Find("Leaf"); !ok || d.Runner().Animating() {
				t.Error("expected immediate open")
			}
			menuMotionClick(t, d, "One")
			if n := menuMotionCountNode(d.r.c.root, "Leaf"); n != 0 || d.Runner().Animating() {
				t.Errorf("expected immediate closed: %d", n)
			}
		})
	}
}

func TestMenuInlineMotionNestedReversal(t *testing.T) {
	d := NewDriver(func(c *Context) {
		Menu(c, inlineMotionItems, nil).DefaultOpen("one").Width(240).Show()
	}, DriverOptions{Width: 260, Height: 340, Animations: true})
	defer d.Runner().Close()
	d.Settle()
	at := func() float32 { return mustFind(t, d, "End").Y }
	closed := at()
	menuMotionClick(t, d, "Child")
	menuMotionStep(d, 100*time.Millisecond)
	opening := at()
	menuMotionClick(t, d, "Child")
	if at() != opening {
		t.Errorf("reversing expansion jumped: %g => %g", opening, at())
	}
	menuMotionStep(d, 60*time.Millisecond)
	closing := at()
	menuMotionClick(t, d, "Child")
	if at() != closing || !(closed < closing && closing < opening) {
		t.Errorf("reversing collapse: closed=%g expanding=%g collapsing=%g after=%g", closed, opening, closing, at())
	}
	d.Settle()
	if _, ok := d.Find("Grandchild"); !ok || at() <= opening {
		t.Errorf("nested branch failed to settle open: visible=%v end=%g", ok, at())
	}
}

func TestMenuInlineMotionScopeCounts(t *testing.T) {
	var perFrame []int
	for _, size := range []int{100, 1000} {
		d := NewDriver(func(c *Context) {
			Menu(c, inlineMotionItems, nil).Width(240).Show()
			Scope(c, "unrelated", func() {
				for i := range size {
					Key(c, i, func() { Text(c, "Unrelated") })
				}
			})
		}, DriverOptions{Width: 260, Height: 340, Animations: true})
		d.Settle()
		root := d.r.c.rootScope
		rootRuns := root.runs
		var unrelated *rscope
		for _, child := range root.kids {
			if len(child.tops) == size {
				unrelated = child
				break
			}
		}
		if unrelated == nil {
			d.Runner().Close()
			t.Fatal("unrelated scope did not mount")
		}
		unrelatedRuns := unrelated.runs
		menuMotionClick(t, d, "One")
		var counts []int
		for range 4 {
			stats, _ := countProInteraction(d, func() { menuMotionStep(d, 20*time.Millisecond) })
			counts = append(counts, stats.scopes)
			if stats.nodes != 0 {
				t.Errorf("%d nodes: rebuilt %d nodes during a height tick", size, stats.nodes)
			}
		}
		if root.runs != rootRuns || unrelated.runs != unrelatedRuns {
			t.Errorf("%d nodes: page delta=%d unrelated delta=%d", size, root.runs-rootRuns, unrelated.runs-unrelatedRuns)
		}
		for _, n := range counts {
			if n != 1 {
				t.Errorf("%d nodes: %v scope runs per frame, want one", size, counts)
				break
			}
		}
		if perFrame != nil && !reflect.DeepEqual(counts, perFrame) {
			t.Errorf("%d nodes: %v, previous %v", size, counts, perFrame)
		}
		perFrame = counts
		d.Runner().Close()
	}
}

// The ordinary tree already delegates expansion to the Collapse height
// helper. Keep it covered when changing that helper for inline menus.
func TestTreeExistingHeightMotion(t *testing.T) {
	expanded := NewSignal([]string(nil))
	d := NewDriver(func(c *Context) {
		Tree(c, []TreeNode{{Key: "root", Title: "Root", Children: []TreeNode{
			{Key: "item", Title: "Tree child"},
			{Key: "other", Title: "Other tree child"},
		}}}).Expanded(expanded).Show()
		Text(c, "After tree")
	}, DriverOptions{Width: 320, Height: 300, Animations: true})
	defer d.Runner().Close()
	d.Settle()
	at := func() float32 { return mustFindText(t, d, "After tree").Y }
	closed := at()
	expanded.Set([]string{"root"})
	d.Frame()
	menuMotionStep(d, 100*time.Millisecond)
	mid := at()
	d.Settle()
	full := at()
	if !(closed < mid && mid < full) {
		t.Errorf("tree expansion height: %g => %g => %g", closed, mid, full)
	}
	expanded.Set(nil)
	d.Frame()
	menuMotionStep(d, 100*time.Millisecond)
	mid = at()
	d.Settle()
	if !(closed < mid && mid < full) || at() != closed {
		t.Errorf("tree closing height: full=%g mid=%g end=%g want=%g", full, mid, at(), closed)
	}
}

func TestMenuInlineMotionScreenshots(t *testing.T) {
	out := os.Getenv("TANGO_MENU_MOTION_SHOTS")
	if out == "" {
		t.Skip("set TANGO_MENU_MOTION_SHOTS for offscreen PNGs")
	}
	for _, spec := range menuMotionThemes {
		for _, dark := range []bool{false, true} {
			opts := []theme.Option{}
			mode := "light"
			if dark {
				opts = append(opts, theme.Dark())
				mode = "dark"
			}
			t.Run(spec.name+"/"+mode, func(t *testing.T) {
				d := NewDriver(func(c *Context) {
					Menu(c, inlineMotionItems, nil).Width(240).Show()
				}, DriverOptions{Width: 260, Height: 340, Scale: 2, Animations: true, Theme: spec.make(opts...)})
				defer d.Runner().Close()
				d.Settle()
				for _, direction := range []string{"open", "close"} {
					menuMotionClick(t, d, "One")
					for _, percent := range []int{0, 25, 50, 75, 100} {
						if percent > 0 {
							menuMotionStep(d, spec.duration/4)
						}
						name := fmt.Sprintf("%s-%s-%s-%03d.png", spec.name, mode, direction, percent)
						if err := d.SavePNG(filepath.Join(out, name)); err != nil {
							t.Fatal(err)
						}
					}
				}
			})
		}
	}
}
