//go:build tango_dev

package ui

import (
	"log"
	"runtime"
	"sync"

	"github.com/tangoui/tango/ui/internal/reactive"
)

type postCallsite struct {
	pc   uintptr
	file string
	line int
}

var postDiagnosticSites sync.Map

func capturePostCallsite() postCallsite {
	pc, file, line, _ := runtime.Caller(2)
	return postCallsite{pc: pc, file: file, line: line}
}

type postActivity struct {
	frameSeq     uint64
	sourceWrites uint64
}

func (r *Runner) postActivity() postActivity {
	return postActivity{frameSeq: r.c.frameSeq, sourceWrites: reactive.SourceWriteCount()}
}

func (r *Runner) reportPostWithoutWork(site postCallsite, before postActivity) {
	if site.pc == 0 || r.closed.Load() || r.invalidated.Load() ||
		r.postActivity() != before || r.c.graph.HasPendingWork() || len(r.queue) != 0 {
		return
	}
	if _, seen := postDiagnosticSites.LoadOrStore(site.pc, struct{}{}); !seen {
		log.Printf("tango: Runner.Post at %s:%d requested a frame without pending UI work. To update page state, use signals. For a host-level rebuild, call Runner.Invalidate.", site.file, site.line)
	}
}
