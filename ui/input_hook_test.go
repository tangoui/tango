package ui

import "testing"

func TestTerminalFocusUnregisteredFrameAllocations(t *testing.T) {
	frames := 0
	r := NewRunner(func(*Context) { frames++ }, RunnerOptions{})
	frame := func() {
		r.build()
		r.layoutAndPaint()
		r.afterFrame()
	}
	frame()
	if allocs := testing.AllocsPerRun(100, frame); allocs != 0 {
		t.Fatalf("unregistered frame allocated %g times", allocs)
	}
	if frames < 100 || r.c.terminalFocus != nil {
		t.Fatal("unregistered frames did not use the empty focus path")
	}
}
