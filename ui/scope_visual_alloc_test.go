package ui

import "testing"

func TestSingleVisualReaderRebuildAllocs(t *testing.T) {
	d := NewDriver(func(*Context) {}, DriverOptions{})
	t.Cleanup(d.Runner().Close)
	d.Frame()
	c := d.Runner().c
	s := c.rootScope
	c.recording = &s.log
	const id ID = 17
	allocs := testing.AllocsPerRun(20, func() {
		c.clearNodeReads(s)
		c.readVisualState(nodeFocus, id, false, nil)
	})
	if allocs != 0 {
		t.Errorf("rebuilding a sole visual reader allocated %.0f objects, want 0", allocs)
	}
	if !c.changeFocus(id) || !s.obs.Dirty() {
		t.Fatal("focus change did not wake the registered reader")
	}
}
