package ui

import (
	"maps"
	"reflect"
	"runtime"

	"github.com/tangoui/tango/internal/corehook"
	"github.com/tangoui/tango/ui/geom"
)

type scrollCoverageStats struct {
	Layered, Fallback, Animating int
	ByPainter                    map[string]int
}

func initScrollCoverage() {
	corehook.CoverageHasText = func(runner any, text string) bool {
		driver := Driver{r: runner.(*Runner)}
		_, ok := driver.FindText(text)
		return ok
	}
	corehook.ObserveTranslationChecks = func(runner any, observe func(string, string)) { runner.(*Runner).c.observeTranslationChecks(observe) }
	corehook.MeasureScrollCoverage = func(runner any) func() (int, int, int, map[string]int) {
		r := runner.(*Runner)
		r.scrollPaint.coverage = &scrollCoverageStats{ByPainter: make(map[string]int)}
		return func() (int, int, int, map[string]int) {
			stats := r.scrollCoverage()
			return stats.Layered, stats.Fallback, stats.Animating, stats.ByPainter
		}
	}
	corehook.CoverageScrollTargets = func(runner any) []corehook.CoverageScrollTarget {
		return runner.(*Runner).coverageScrollTargets()
	}
	corehook.StepScrollCoverage = func(runner any, id uint64, delta geom.Point) bool {
		c := runner.(*Runner).c
		hitID := ID(id) ^ scrollTag
		s := c.scrollTargetOf(hitID)
		return s != nil && c.scrollBy(hitID, s, delta.X, delta.Y)
	}
}

func (r *Runner) scrollCoverage() scrollCoverageStats {
	if coverage := r.scrollPaint.coverage; coverage != nil {
		stats := *coverage
		stats.ByPainter = maps.Clone(stats.ByPainter)
		return stats
	}
	return scrollCoverageStats{}
}

func (s *scrollCoverageStats) reset() {
	s.Layered, s.Fallback, s.Animating = 0, 0, 0
	clear(s.ByPainter)
}

func (s *scrollCoverageStats) record(n *node, over, registered bool) {
	if registered {
		s.Layered++
		return
	}
	fn := n.paint
	if over {
		fn = n.over
	}
	if fn == nil {
		return
	}
	s.Fallback++
	name := n.kind
	if f := runtime.FuncForPC(reflect.ValueOf(fn).Pointer()); f != nil {
		name = f.Name()
	}
	s.ByPainter[name]++
}

func (r *Runner) coverageScrollTargets() []corehook.CoverageScrollTarget {
	var targets []corehook.CoverageScrollTarget
	for _, target := range r.c.prevScroll {
		s, rect := target.s, target.rect
		if rect.Empty() || (s.maxY() == 0 && s.maxX() == 0) {
			continue
		}
		step := geom.Pt(0, 16)
		atEnd := s.painted.Y >= s.maxY()
		if s.maxY() == 0 {
			atEnd = s.painted.X >= s.maxX()
			step.X, step.Y = step.Y, 0
			if s.rtl {
				step.X = -step.X
			}
		}
		if atEnd {
			step.X, step.Y = -step.X, -step.Y
		}
		targets = append(targets, corehook.CoverageScrollTarget{
			ID: uint64(target.id), Step: step,
			OffsetX: s.painted.X, OffsetY: s.painted.Y,
		})
	}
	return targets
}

// Inspect the fresh dependency after drawing. A hover or a signal can start
// a transition on this very frame, and the last sample clears the clock.
func (c *Context) recordAnimatingPainter(n *node, round bool) {
	deps := c.paintDeps[n]
	if deps == nil || !deps.clock || (n.paint == nil && n.labelPainter() == nil) || !scrollPaintRegistered(n, false, round) {
		return
	}
	layer := &c.scrollPaint.layers[c.scrollPaint.current]
	if prev, ok := c.runner.scrollPaint.previous[layer.ID]; ok && prev.Offset != layer.Offset {
		c.runner.scrollPaint.coverage.Animating++
	}
}
