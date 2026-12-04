//go:build darwin && !ios && mpvlive

package video

import (
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/internal/platform/fake"
	"github.com/tangoui/tango/internal/platform/fake/apphook"
	"github.com/tangoui/tango/video/internal/mpv"
)

func TestLiveProgress(t *testing.T) {
	dir := os.Getenv("TANGO_MPV_MEDIA_DIR")
	if dir == "" {
		t.Skip("set TANGO_MPV_MEDIA_DIR to the P0 media directory")
	}
	var dispatch dispatcher
	var events []Event
	p, err := newNativePlayer(dispatch.post, Options{OnEvent: func(e Event) { events = append(events, e) }},
		nil, []mpv.Option{{Name: "ao", Value: "null"}})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Open(filepath.Join(dir, "h264-60.mp4"), OpenOptions{}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		dispatch.drain()
		return p.State().Phase == Ready && p.State().Position >= time.Second
	})
	start := time.Now()
	events = nil
	for time.Since(start) < 2200*time.Millisecond {
		dispatch.drain()
		time.Sleep(5 * time.Millisecond)
	}
	dispatch.drain()
	count := 0
	var last time.Duration
	for _, e := range events {
		if e.Kind == Progress {
			count++
			if e.State.Position <= last {
				t.Fatalf("progress did not advance: %v after %v", e.State.Position, last)
			}
			last = e.State.Position
		} else if e.Kind == Error {
			t.Fatal(e.Err)
		}
	}
	maxCount := int(time.Since(start)/(250*time.Millisecond)) + 2
	if count < 4 || count > maxCount {
		t.Fatalf("got %d progress events in %v, want 4–%d", count, time.Since(start), maxCount)
	}
	t.Logf("received %d ordinary progress events in %v", count, time.Since(start))

	if err := p.Pause(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return p.State().Paused })
	events = nil
	if err := p.Seek(10*time.Second, SeekExact); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		dispatch.drain()
		for _, e := range events {
			if e.Kind == Progress && e.State.Position >= 10*time.Second && e.State.Position < 11*time.Second {
				return true
			}
		}
		return false
	})
}

func TestLiveHeadless(t *testing.T) {
	dir := os.Getenv("TANGO_MPV_MEDIA_DIR")
	if dir == "" {
		t.Skip("set TANGO_MPV_MEDIA_DIR to the P0 media directory")
	}
	app := apphook.NewApp(fake.New(), tango.Options{Name: "Headless video test"}).(*tango.App)
	ready := make(chan struct{})
	app.OnReady(func() { close(ready) })
	appDone := make(chan error, 1)
	go func() { appDone <- app.Run() }()
	t.Cleanup(func() {
		app.Quit()
		if err := <-appDone; err != nil {
			t.Error(err)
		}
	})
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("fake App did not start")
	}

	h264 := filepath.Join(dir, "h264-60.mp4")
	headers := make(chan http.Header, 20)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case headers <- r.Header.Clone():
		default:
		}
		http.ServeFile(w, r, h264)
	}))
	defer server.Close()

	subtitle := filepath.Join(t.TempDir(), "test, track.ass")
	if err := os.WriteFile(subtitle, []byte("[Script Info]\nScriptType: v4.00+\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:00.00,0:00:05.00,Default,,0,0,0,,Hello\n"), 0600); err != nil {
		t.Fatal(err)
	}

	players := make([]*Player, 2)
	for i, source := range []string{server.URL + "/stream", filepath.Join(dir, "hevc10-hdr-24.mkv")} {
		events := make(chan Event, 8)
		onMain := make(chan bool, 8)
		var appGotMain bool
		app.Post(func() { appGotMain = true })
		p, err := newNativePlayer(app.Post, Options{OnEvent: func(e Event) {
			if e.Kind == Loaded || e.Kind == Error {
				onMain <- appGotMain
				events <- e
			}
		}}, nil, []mpv.Option{{Name: "ao", Value: "null"}})
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		players[i] = p
		opts := OpenOptions{Start: time.Second}
		if i == 0 {
			opts.Headers = http.Header{"X-Test": {"first,a", "third"}, "X-Other": {"second"}, "User-Agent": {"Tango-test"}, "Referer": {"https://example.test/"}}
			opts.Subtitles = []string{subtitle}
		}
		if err := p.Open(source, opts); err != nil {
			t.Fatal(err)
		}
		select {
		case e := <-events:
			if e.Kind != Loaded || !<-onMain {
				t.Fatalf("load %s = %+v", source, e)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("loading %s timed out", source)
		}
		waitFor(t, func() bool { return p.State().Position > time.Second && p.State().Width != 0 })
		if s := p.State(); s.Width != 3840 || s.Height != 2160 || s.HDR.Active != (i == 1) {
			t.Fatalf("state = %+v", s)
		}
	}
	select {
	case h := <-headers:
		if strings.Join(h.Values("X-Test"), "|") != "first,a|third" || h.Get("X-Other") != "second" || h.Get("User-Agent") != "Tango-test" ||
			h.Get("Referer") != "https://example.test/" {
			t.Errorf("received headers: %v", h)
		}
	default:
		t.Error("no request observed")
	}
	tracks, err := players[0].Tracks()
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, track := range tracks {
		found = found || track.Kind == Subtitle && track.External
	}
	if !found {
		t.Errorf("external ASS missing from %+v", tracks)
	}
	for _, p := range players {
		if err := p.Pause(); err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool { return p.State().Paused })
		path := filepath.Join(t.TempDir(), "frame.PNG")
		if err := p.Screenshot(path); err != nil {
			t.Fatal(err)
		}
		data, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		shot, err := png.Decode(data)
		data.Close()
		if err != nil {
			t.Fatal(err)
		}
		if shot.Bounds().Dx() != 3840 || shot.Bounds().Dy() != 2160 {
			t.Fatalf("unexpected screenshot dimensions %v for %s", shot.Bounds(), strings.TrimSpace(p.State().Source))
		}
	}
}
