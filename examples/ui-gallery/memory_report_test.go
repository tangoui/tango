package main

import (
	"flag"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
)

// xtest forwards test arguments to its worker, so it can opt in without
// inheriting the local environment.
var retainedMemoryReport = flag.Bool("tango-mem-report", false, "measure each gallery page after 100 frames")
var retainedMemoryChild = flag.Bool("tango-mem-report-child", false, "measure one selected page in this process")

func TestGalleryRetainedMemoryReport(t *testing.T) {
	if os.Getenv("TANGO_MEM_REPORT") != "1" && !*retainedMemoryReport {
		t.Skip("set TANGO_MEM_REPORT=1 or pass -tango-mem-report")
	}
	for _, page := range gallery.Pages() {
		t.Run(page.Name, func(t *testing.T) {
			if !*retainedMemoryChild {
				// Each page starts with a fresh runtime, font cache, and gallery state.
				binary, err := os.Executable()
				if err != nil {
					t.Fatal(err)
				}
				pattern := "^TestGalleryRetainedMemoryReport$/^" + regexp.QuoteMeta(page.Name) + "$"
				cmd := exec.CommandContext(t.Context(), binary, "-test.run", pattern, "-test.v", "-tango-mem-report", "-tango-mem-report-child")
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("measure %s: %v\n%s", page.Name, err, out)
				}
				for line := range strings.SplitSeq(string(out), "\n") {
					if _, sample, ok := strings.Cut(line, "MEMORY page="); ok {
						t.Log("MEMORY page=" + sample)
						return
					}
				}
				t.Fatalf("missing memory sample for %s\n%s", page.Name, out)
			}
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			dash, ov = newDash(), newOverlayState()
			now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
			r := ui.NewRunner(page.Render, ui.RunnerOptions{
				Renderer: nopRenderer{}, NoAnimations: true, Clock: func() time.Time { return now },
			})
			defer r.Close()
			r.Attach(&galleryPerfWin{hintWin{size: geom.Size{W: 1440, H: 900}}})
			for range 100 {
				if err := r.Frame(); err != nil {
					t.Fatal(err)
				}
			}
			runtime.GC()
			runtime.ReadMemStats(&after)
			t.Logf("MEMORY page=%s frames=100 heap_inuse=%d heap_objects=%d delta_inuse=%d delta_objects=%d",
				page.Name, after.HeapInuse, after.HeapObjects, int64(after.HeapInuse)-int64(before.HeapInuse),
				int64(after.HeapObjects)-int64(before.HeapObjects))
		})
	}
}

// BenchmarkHoverSweep repeatedly crosses the search pane, table, and actions
// on the full-size ProPatternList page.
func BenchmarkHoverSweep(b *testing.B) {
	for _, page := range gallery.Pages() {
		if page.Name != "ProPatternList" {
			continue
		}
		r, _ := newGalleryRunner(page)
		defer r.Close()
		b.ReportAllocs()
		step := 0
		for b.Loop() {
			x := 60 + 28*min(step, 95-step)
			y := 110 + 96*(step/16)
			r.HandleEvent(input.Pointer{Kind: input.Move, Pos: geom.Pt(float32(x), float32(y))})
			if err := r.Frame(); err != nil {
				b.Fatal(err)
			}
			step = (step + 1) % 96
		}
		return
	}
	b.Fatal("missing ProPatternList page")
}
