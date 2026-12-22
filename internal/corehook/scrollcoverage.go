package corehook

import "github.com/tangoui/tango/ui/geom"

// CoverageScrollTarget describes a visible viewport with a scroll range.
// Step is a physical scroll delta in UI logical pixels.
type CoverageScrollTarget struct {
	ID               uint64
	Step             geom.Point
	OffsetX, OffsetY float64
}

// CoverageScrollTargets returns the scroll targets for gallery tests.
// The runner is a *ui.Runner. Package ui installs this hook.
var CoverageScrollTargets func(runner any) []CoverageScrollTarget

// StepScrollCoverage scrolls the addressed test viewport by delta.
var StepScrollCoverage func(runner any, id uint64, delta geom.Point) bool

// MeasureScrollCoverage enables per-frame painter counts on a *ui.Runner.
// The returned function reads the latest completed frame's counts.
var MeasureScrollCoverage func(runner any) func() (layered, fallback, animating int, byPainter map[string]int)

// ObserveTranslationChecks collects dev-mode check results on one gallery runner.
var ObserveTranslationChecks func(runner any, observe func(name, problem string))

// CoverageHasText reports whether asynchronous gallery content has appeared.
var CoverageHasText func(runner any, text string) bool
