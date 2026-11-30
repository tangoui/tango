package ui

import (
	"fmt"
	"log"
	"runtime"
	"strings"
)

// Builders that only draw in Show (Tabs, Table, Menu, Steps, ...) do
// nothing if the chain never reaches it, and nothing tells the author.
// Development builds (-tags tango_dev, as tan dev uses) record where each
// such builder was created and report the ones a build pass left unshown,
// once per call site. Release builds compile the check away.

// unshown is a Show builder created during the current build pass.
type unshown struct {
	w     any
	shown bool
	pcs   [16]uintptr
	n     int
}

// showReport receives each unshown builder: its type and the app's call
// site. Tests replace it.
var showReport = func(kind, site string) {
	log.Printf("tango/ui: %s created at %s is never shown; end the chain with .Show()", kind, site)
}

// needShow registers w, a builder that only draws in Show.
func needShow[W any](c *Context, w *W) *W {
	if !showCheck || c == nil {
		return w
	}
	e := unshown{w: w}
	e.n = runtime.Callers(2, e.pcs[:])
	c.unshown = append(c.unshown, e)
	return w
}

// didShow marks w as shown.
func (c *Context) didShow(w any) {
	if !showCheck || c == nil {
		return
	}
	for i := len(c.unshown) - 1; i >= 0; i-- {
		if c.unshown[i].w == w {
			c.unshown[i].shown = true
			return
		}
	}
}

// checkShown reports this pass's unshown builders and resets the list.
func (c *Context) checkShown() {
	if !showCheck {
		return
	}
	for i := range c.unshown {
		e := &c.unshown[i]
		if e.shown {
			continue
		}
		site, pc := showSite(e.pcs[:e.n])
		if c.shownSites == nil {
			c.shownSites = make(map[uintptr]bool)
		}
		if !c.shownSites[pc] {
			c.shownSites[pc] = true
			showReport(strings.TrimPrefix(fmt.Sprintf("%T", e.w), "*ui."), site)
		}
	}
	clear(c.unshown)
	c.unshown = c.unshown[:0]
}

// showSite returns the first frame outside package ui (or in a ui test):
// the app's call.
func showSite(pcs []uintptr) (string, uintptr) {
	frames := runtime.CallersFrames(pcs)
	var last runtime.Frame
	for {
		f, more := frames.Next()
		if f.Function != "" && (!strings.HasPrefix(f.Function, "github.com/tangoui/tango/ui.") || strings.HasSuffix(f.File, "_test.go")) {
			return fmt.Sprintf("%s:%d", f.File, f.Line), f.PC
		}
		last = f
		if !more {
			break
		}
	}
	return fmt.Sprintf("%s:%d", last.File, last.Line), last.PC
}
