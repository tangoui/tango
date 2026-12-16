package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/internal/videoview"
	"github.com/tangoui/tango/video"
)

func TestLogBufferAppendFromGoroutineRerunsOnlyViewScope(t *testing.T) {
	buf := NewLogBuffer(100)
	var root, sibling int
	d := NewDriver(func(c *Context) {
		root++
		Scope(c, "log", func() { LogView(c, buf).Height(250) })
		Scope(c, "sibling", func() { sibling++ })
	}, DriverOptions{Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	done := make(chan struct{})
	go func() {
		buf.AppendLevel(LogInfo, "hello")
		close(done)
	}()
	<-done
	if !d.NeedsFrame() {
		t.Fatal("append did not request a frame")
	}
	d.Frame()
	if !strings.Contains(perfCollLogText(d), "hello") || root != 1 || sibling != 1 {
		t.Fatalf("output=%q root=%d sibling=%d", perfCollLogText(d), root, sibling)
	}
}

func TestDockLayoutChangedByCodeShows(t *testing.T) {
	model := NewDockLayout("A")
	var root, sibling int
	d := NewDriver(func(c *Context) {
		root++
		Scope(c, "dock", func() {
			Dock(c, model).Content(func(key string) { Text(c, "content "+key) }).Show()
		})
		Scope(c, "sibling", func() { sibling++ })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	model.AddTab("B", model.Root.ID)
	if !d.NeedsFrame() {
		t.Fatal("model change did not request a frame")
	}
	d.Frame()
	if _, ok := d.FindText("content B"); !ok || root != 1 || sibling != 1 {
		t.Fatalf("content visible=%v root=%d sibling=%d", ok, root, sibling)
	}
}

func TestVideoFrameWakesOnlyVideoScope(t *testing.T) {
	oldDraw := videoview.Draw
	defer func() { videoview.Draw = oldDraw }()
	var ready func()
	var frames, observed, root, sibling, viewRuns int
	videoview.Draw = func(_ any, _ image.Point, _ time.Time, _ any, wake func()) videoview.Frame {
		ready = wake
		observed = frames
		return videoview.Frame{}
	}
	player := new(video.Player)
	d := NewDriver(func(c *Context) {
		root++
		Scope(c, "video", func() { viewRuns++; Video(c, player) })
		Scope(c, "sibling", func() { sibling++ })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	if ready == nil {
		t.Fatal("video draw did not register a frame callback")
	}
	done := make(chan struct{})
	go func() { frames++; ready(); close(done) }()
	<-done
	if !d.NeedsFrame() {
		t.Fatal("video frame did not request presentation")
	}
	d.Frame()
	if observed != 1 || viewRuns != 2 || root != 1 || sibling != 1 {
		t.Fatalf("frame=%d view=%d root=%d sibling=%d", observed, viewRuns, root, sibling)
	}
}
