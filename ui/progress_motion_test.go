package ui

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/theme"
)

func progressMotionPixels(img *image.RGBA, col color.NRGBA) int {
	count := 0
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			p := img.RGBAAt(x, y)
			if p == (color.RGBA{R: col.R, G: col.G, B: col.B, A: col.A}) {
				count++
			}
		}
	}
	return count
}

func TestProgressValueMotion(t *testing.T) {
	colorBar := theme.Hex("#ee08da")
	for _, flavor := range menuMotionThemes {
		for _, dark := range []bool{false, true} {
			th := flavor.make()
			mode := "/light"
			if dark {
				th = flavor.make(theme.Dark())
				mode = "/dark"
			}
			for _, shape := range []string{"line", "circle"} {
				t.Run(flavor.name+mode+"/"+shape, func(t *testing.T) {
					value, success := NewSignal(24.0), NewSignal(9.0)
					d := NewDriver(func(c *Context) {
						Scope(c, "progress", func() {
							p := Progress(c, value.Get(c)).Color(colorBar).Success(success.Get(c)).A11yLabel("Work")
							p.Format(func(percent float64) string {
								if percent == 24 {
									return "Initial"
								}
								return "Target"
							}).PercentPosition("center", "outer").ShowInfo()
							if shape == "circle" {
								p.Circle(110)
							}
						})
					}, DriverOptions{Width: 320, Height: 145, Animations: true, Accessibility: true, Theme: th})
					defer d.Runner().Close()
					type coloredPixels struct{ bar, success int }
					at := func() coloredPixels {
						return coloredPixels{progressMotionPixels(d.Image(), colorBar), progressMotionPixels(d.Image(), th.Components.Progress.SuccessColor)}
					}
					d.Frame()
					initial := at()
					if initial.bar == 0 || initial.success == 0 || d.NeedsFrame() {
						t.Fatalf("initial paint = %+v, needsFrame=%v", initial, d.NeedsFrame())
					}
					value.Set(79)
					success.Set(30)
					d.Frame()
					start := at()
					sem := mustNode(t, d, a11y.RoleProgressBar, "Work")
					if sem.Value != "Target" || sem.ValueNow != 79 {
						t.Errorf("announced progress did not immediately update: %+v", sem)
					}
					menuMotionStep(d, 70*time.Millisecond)
					mid := at()
					value.Set(24)
					success.Set(9)
					d.Frame()
					reversed := at()
					menuMotionStep(d, 30*time.Millisecond)
					down := at()
					menuMotionStep(d, time.Second)
					d.Settle()
					if start != initial || mid.bar <= start.bar || mid.success <= start.success || mid != reversed ||
						down.bar >= reversed.bar || at() != initial || d.NeedsFrame() {
						t.Fatalf("initial=%+v start=%+v mid=%+v reversed=%+v down=%+v settled=%+v needsFrame=%v",
							initial, start, mid, reversed, down, at(), d.NeedsFrame())
					}
				})
			}
		}
	}
}

func TestProgressValueMotionDisabled(t *testing.T) {
	for _, spec := range []struct {
		name string
		opts DriverOptions
	}{
		{"no-animations", DriverOptions{}},
		{"reduce-motion", DriverOptions{Animations: true, ReduceMotion: true}},
	} {
		t.Run(spec.name, func(t *testing.T) {
			value := NewSignal(30.0)
			col := theme.Hex("#ee08da")
			d := NewDriver(func(c *Context) { Progress(c, value.Get(c)).Color(col).HideInfo() }, spec.opts)
			defer d.Runner().Close()
			d.Frame()
			initial := progressMotionPixels(d.Image(), col)
			value.Set(66)
			d.Frame()
			target := progressMotionPixels(d.Image(), col)
			menuMotionStep(d, 100*time.Millisecond)
			if target <= initial || progressMotionPixels(d.Image(), col) != target || d.NeedsFrame() {
				t.Fatalf("initial=%d after change=%d after tick=%d", initial, target, progressMotionPixels(d.Image(), col))
			}
		})
	}
}

func TestProgressMotionScopeCounts(t *testing.T) {
	for _, nodes := range []int{100, 1000} {
		val := NewSignal(30.0)
		d := NewDriver(func(c *Context) {
			Scope(c, "progress", func() { Progress(c, val.Get(c)) })
			Scope(c, "siblings", func() {
				for range nodes {
					Text(c, "Unchanged")
				}
			})
		}, DriverOptions{Width: 320, Height: 360, Animations: true})
		d.Frame()
		root := d.r.c.rootScope
		rootRuns := root.runs
		val.Set(60)
		d.Frame()
		if !d.Runner().Animating() {
			t.Error("value change did not schedule progress frames")
		}
		for range 4 {
			work, _ := countProInteraction(d, func() { menuMotionStep(d, 20*time.Millisecond) })
			if work.scopes != 0 || work.nodes != 0 {
				t.Errorf("%d siblings: paint tick rebuilt %+v", nodes, work)
			}
		}
		if root.runs != rootRuns {
			t.Errorf("%d siblings: %d page scope reruns", nodes, root.runs-rootRuns)
		}
		d.Runner().Close()
	}
}

func TestProgressMotionScreenshots(t *testing.T) {
	out := os.Getenv("TANGO_MOTION2_SHOTS")
	if out == "" {
		t.Skip("set TANGO_MOTION2_SHOTS for offscreen PNGs")
	}
	for _, flavor := range menuMotionThemes {
		for _, dark := range []bool{false, true} {
			th := flavor.make()
			name := flavor.name + "-light"
			if dark {
				th, name = flavor.make(theme.Dark()), flavor.name+"-dark"
			}
			t.Run(name, func(t *testing.T) {
				val := NewSignal(25.0)
				d := NewDriver(func(c *Context) {
					Progress(c, val.Get(c)).Success(val.Get(c) / 3).ShowInfo()
					Progress(c, val.Get(c)).Success(val.Get(c) / 3).Circle(112)
				}, DriverOptions{Width: 320, Height: 170, Scale: 2, Animations: true, Theme: th})
				defer d.Runner().Close()
				d.Frame()
				val.Set(82)
				d.Frame()
				for _, stage := range []struct {
					name string
					dt   time.Duration
				}{
					{"start", 0},
					{"050ms", 50 * time.Millisecond},
					{"100ms", 50 * time.Millisecond},
					{"settled", time.Second},
				} {
					menuMotionStep(d, stage.dt)
					if err := d.SavePNG(filepath.Join(out, "progress-"+name+"-"+stage.name+".png")); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}
