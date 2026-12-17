//go:build tango_dev

package ui

import (
	"fmt"
	"log"
	"runtime"
	"sync"

	"github.com/tangoui/tango/ui/internal/reactive"
)

var operatorDiagnostic func(string)
var reportedOperatorSites sync.Map

func checkOperatorConstruction(name string) {
	var pcs [32]uintptr
	n := runtime.Callers(3, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])
	first, more := frames.Next()
	for more {
		var frame runtime.Frame
		frame, more = frames.Next()
		switch frame.Function {
		case "github.com/tangoui/tango/ui.(*Context).runScope", "github.com/tangoui/tango/ui.(*Runner).buildRoot":
			if _, reported := reportedOperatorSites.LoadOrStore(first.PC, struct{}{}); !reported || operatorDiagnostic != nil {
				reportOperatorDiagnostic(fmt.Sprintf("tango: operator constructed during build at %s:%d (%s)", first.File, first.Line, name))
			}
			return
		}
	}
}

func reportOperatorCycle(*reactive.Graph) {
	reportOperatorDiagnostic("tango: collection tree cycle: cycle members are treated as roots")
}

func reportOperatorDiagnostic(message string) {
	if operatorDiagnostic != nil {
		operatorDiagnostic(message)
		return
	}
	log.Print(message)
}
