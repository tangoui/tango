package ui

import (
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/scripts/perf/surveyclock"
)

// TestPerfSurveyBudgets runs the unmodified budget gate through xtest, which
// forwards test arguments but isolates the remote environment.
func TestPerfSurveyBudgets(t *testing.T) {
	if !surveyEnabled(t) {
		return
	}
	t.Setenv("TANGO_PERF_BUDGET", "1")
	TestPerfBudgets(t)
}

func TestPerfSurveySteady(t *testing.T) {
	surveyComponentFrames(t, "Unchanged", "STEADY")
}

func TestPerfSurveyInteraction(t *testing.T) {
	surveyComponentFrames(t, "Interact", "INTERACTION")
}

func surveyComponentFrames(t *testing.T, scenario, marker string) {
	if !surveyEnabled(t) {
		return
	}
	for _, fx := range perfLive() {
		for _, sc := range perfScenes(fx, false) {
			if sc.Name != scenario {
				continue
			}
			step, last := sc.Setup()
			for i := range 20 {
				step(i)
			}
			var frames [100]time.Duration
			for i := range frames {
				start := surveyclock.Now()
				step(i + 20)
				frames[i] = surveyclock.Since(start)
			}
			slices.Sort(frames[:])
			fmt.Printf("%s %s %d %d %d\n", marker, fx.Name, len(frames), (frames[49]+frames[50]).Nanoseconds()/2, frames[94].Nanoseconds())
			last().r.Close()
		}
	}
}

func surveyEnabled(t *testing.T) bool {
	t.Helper()
	for _, arg := range os.Args[1:] {
		if arg == "survey-r2" {
			return true
		}
	}
	t.Skip("measurement only: pass -args survey-r2 after the go test flags")
	return false
}
