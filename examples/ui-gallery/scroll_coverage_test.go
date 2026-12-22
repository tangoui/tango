package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/internal/corehook"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/theme"
)

func TestGalleryScrollCoverage(t *testing.T) {
	runGalleryScrollCoverage(t, nil)
}

func runGalleryScrollCoverage(t *testing.T, observe func(any)) {
	var table strings.Builder
	fmt.Fprintln(&table, "page\tvariant\tlayered\tfallback\tanimating\tpainters")
	var layered, fallback, animating, scrollable int
	for _, p := range gallery.Pages() {
		for _, mode := range []string{"Default", "RTL", "Dark", "Zoom"} {
			t.Run(p.Name+"/"+mode, func(t *testing.T) {
				a, b, moving, painters, ok := measureGalleryScrollCoverage(t, p, mode, observe)
				if !ok {
					t.Skip("no visible scroll range")
				}
				scrollable++
				layered += a
				fallback += b
				animating += moving
				names := slices.Sorted(maps.Keys(painters))
				counts := make([]string, 0, len(names))
				for _, name := range names {
					counts = append(counts, fmt.Sprintf("%s=%d", name, painters[name]))
				}
				row := fmt.Sprintf("%s\t%s\t%d\t%d\t%d\t%s", p.Name, mode, a, b, moving, strings.Join(counts, ","))
				t.Log(row)
				fmt.Fprintln(&table, row)
			})
		}
	}
	if scrollable == 0 || layered == 0 {
		t.Fatalf("fixture observed %d scrollable page variants and %d translated painters", scrollable, layered)
	}
	t.Logf("total: %d variants, %d translated, %d registration fallbacks, %d animating (%.2f%%)", scrollable, layered, fallback, animating,
		100*float64(fallback)/float64(layered+fallback+animating))
	if path := os.Getenv("TANGO_COVERAGE_OUT"); path != "" {
		if err := os.WriteFile(path, []byte(table.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func measureGalleryScrollCoverage(t *testing.T, page gallery.Page, mode string, observe func(any)) (layered, fallback, animating int, painters map[string]int, moved bool) {
	t.Helper()
	dash, ov = newDash(), newOverlayState()
	render := page.Render
	if !page.Bare {
		render = func(c *ui.Context) {
			ui.Scroll(c, func() { gallery.Frame(c, page.Title, func() { page.Render(c) }) }, layout.Grow(1))
		}
	}
	options := ui.RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true, Clock: func() time.Time {
		return time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	}}
	switch mode {
	case "RTL":
		render = rtlPage(render)
	case "Dark":
		options.Theme = theme.AntDesign(theme.Dark())
	case "Zoom":
		options.UIScale = 1.25
	}
	r := ui.NewRunner(render, options)
	t.Cleanup(r.Close)
	if observe != nil {
		observe(r)
	}
	r.Attach(&hintWin{size: geom.Size{W: 1100, H: 640}})
	frame := func() {
		t.Helper()
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		frame()
	}
	start := corehook.CoverageScrollTargets(r)
	if len(start) == 0 {
		return 0, 0, 0, nil, false
	}
	measure := corehook.MeasureScrollCoverage(r)
	painters = make(map[string]int)
	target := start[0]
	step := target.Step
	for i := range 8 {
		if !corehook.StepScrollCoverage(r, target.ID, step) {
			t.Fatalf("step %d could not scroll viewport %x", i+1, target.ID)
		}
		frame()
		targets := corehook.CoverageScrollTargets(r)
		at := slices.IndexFunc(targets, func(candidate corehook.CoverageScrollTarget) bool {
			return candidate.ID == target.ID &&
				(candidate.OffsetX != target.OffsetX || candidate.OffsetY != target.OffsetY)
		})
		if at < 0 {
			t.Fatalf("step %d did not change the painted offset of viewport %x", i+1, target.ID)
		}
		target = targets[at]
		step = geom.Pt(-step.X, -step.Y)
		a, b, moving, byPainter := measure()
		if a < 0 || b < 0 {
			t.Fatalf("invalid counts %d, %d", a, b)
		}
		layered += a
		fallback += b
		animating += moving
		for name, count := range byPainter {
			painters[name] += count
		}
	}
	return layered, fallback, animating, painters, true
}
