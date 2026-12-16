package editor

import (
	"bytes"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/editor/theme"
)

func TestEditorSetTextFromGoroutineShows(t *testing.T) {
	st := NewState("", "wake.txt", theme.Base("vs"))
	defer st.Close()
	var root, sibling, viewRuns int
	d := ui.NewDriver(func(c *ui.Context) {
		root++
		ui.Scope(c, "editor", func() { viewRuns++; View(c, st) })
		ui.Scope(c, "sibling", func() { sibling++ })
	}, ui.DriverOptions{Width: 500, Height: 300})
	defer d.Runner().Close()
	before := bytes.Clone(d.Frame().Pix)
	done := make(chan struct{})
	go func() { st.Insert("background text"); close(done) }()
	<-done
	if !d.NeedsFrame() {
		t.Fatal("editor mutation did not request a frame")
	}
	if after := d.Frame(); bytes.Equal(before, after.Pix) || root != 1 || sibling != 1 || viewRuns != 2 {
		t.Fatalf("view=%d root=%d sibling=%d", viewRuns, root, sibling)
	}
}
