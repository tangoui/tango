package video

import (
	"errors"
	"net/http"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/tangoui/tango/video/internal/mpv"
)

type fakeClient struct {
	events   chan mpv.Event
	props    map[string]any
	options  []mpv.Option
	commands [][]string
	entry    int64
	closed   bool
}

func (f *fakeClient) Load(_ string, options []mpv.Option) (int64, error) {
	f.options = options
	f.entry++
	return f.entry, nil
}
func (f *fakeClient) Command(args ...string) error {
	f.commands = append(f.commands, args)
	return nil
}
func (f *fakeClient) Property(name string) (any, error) { return f.props[name], nil }
func (f *fakeClient) Observe(string) error              { return nil }
func (f *fakeClient) Wait() mpv.Event                   { return <-f.events }
func (f *fakeClient) Wakeup()                           { f.events <- mpv.Event{} }
func (f *fakeClient) Close()                            { f.closed = true }

type dispatcher struct {
	mu   sync.Mutex
	jobs []func()
}

func (d *dispatcher) post(fn func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.jobs = append(d.jobs, fn)
}

func (d *dispatcher) drain() {
	d.mu.Lock()
	jobs := d.jobs
	d.jobs = nil
	d.mu.Unlock()
	for _, fn := range jobs {
		fn()
	}
}

func waitFor(t *testing.T, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for playback")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestPlayerStateAndDispatch(t *testing.T) {
	f := &fakeClient{events: make(chan mpv.Event, 12), props: map[string]any{
		"time-pos": 2.5, "duration": 8.0, "paused-for-cache": true,
		"cache-buffering-state": int64(64),
		"video-params":          map[string]any{"w": int64(3840), "h": int64(2160), "gamma": "pq", "primaries": "bt.2020", "max-luma": 1000.0},
	}}
	var d dispatcher
	var got []Event
	p, err := newPlayer(f, d.post, Options{OnEvent: func(event Event) { got = append(got, event) }}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Open("first.mkv", OpenOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := p.Open("second.mkv", OpenOptions{}); err != nil {
		t.Fatal(err)
	}
	f.events <- mpv.Event{Kind: mpv.StartFile, Entry: 1}
	f.events <- mpv.Event{Kind: mpv.FileLoaded}
	f.events <- mpv.Event{Kind: mpv.EndFile, Entry: 1, End: mpv.EndError, Err: errors.New("stale")}
	f.events <- mpv.Event{Kind: mpv.StartFile, Entry: 2}
	f.events <- mpv.Event{Kind: mpv.FileLoaded}
	waitFor(t, func() bool { return p.State().Phase == Ready })
	if len(got) != 0 {
		t.Fatal("callback ran before the dispatcher")
	}
	d.drain()
	s := p.State()
	if s.Source != "second.mkv" || s.Position != 2500*time.Millisecond || s.Duration != 8*time.Second ||
		s.Width != 3840 || s.Height != 2160 || !s.HDR.Active || s.HDR.MaxLuminance != 1000 ||
		!s.Buffering || s.BufferPercent != 64 {
		t.Fatalf("state = %+v", s)
	}
	for _, e := range got {
		if e.Kind == Error || e.Kind == Loaded && e.State.Source != "second.mkv" {
			t.Fatalf("unexpected event: %+v", e)
		}
	}
	f.events <- mpv.Event{Kind: mpv.EndFile, Entry: 2, End: mpv.EndEOF}
	waitFor(t, func() bool { return p.State().Phase == Ended })
	d.drain()
	if n := len(got); n == 0 || got[n-1].Kind != Finished {
		t.Fatalf("events = %+v", got)
	}
	if err := p.Open("bad.mkv", OpenOptions{}); err != nil {
		t.Fatal(err)
	}
	cause := errors.New("cannot demux")
	f.events <- mpv.Event{Kind: mpv.EndFile, Entry: 3, End: mpv.EndError, Err: cause}
	waitFor(t, func() bool { return p.State().Phase == Failed })
	d.drain()
	if e := got[len(got)-1]; e.Kind != Error || !errors.Is(e.Err, cause) {
		t.Fatalf("event = %+v", e)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if !f.closed || !errors.Is(p.Play(), ErrClosed) {
		t.Fatal("player did not close")
	}
}

func TestOpenOptionsAndTracks(t *testing.T) {
	f := &fakeClient{events: make(chan mpv.Event, 1), props: map[string]any{
		"track-list": []any{
			map[string]any{"id": int64(1), "type": "video"},
			map[string]any{"id": int64(4), "type": "audio", "title": "Dub", "lang": "fr", "selected": true},
			map[string]any{"id": int64(9), "type": "sub", "external": true, "forced": true},
			map[string]any{"type": "sub"},
		},
	}}
	p, err := newPlayer(f, func(func()) {}, Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	opts := OpenOptions{Headers: http.Header{
		"X-Token": {"a,b", "c"}, "User-Agent": {"Test"}, "Referer": {"https://example.test"},
	}, Start: 1500 * time.Millisecond, Subtitles: []string{"a,b.ass", "c:d.srt"}}
	if err := p.Open("https://example.test/file", opts); err != nil {
		t.Fatal(err)
	}
	want := []mpv.Option{
		{Name: "start", Value: "1.5"}, {Name: "user-agent", Value: "Test"}, {Name: "referrer", Value: "https://example.test"},
		{Name: "http-header-fields-append", Value: "X-Token: a,b"}, {Name: "http-header-fields-append", Value: "X-Token: c"},
		{Name: "sub-files-append", Value: "a,b.ass"}, {Name: "sub-files-append", Value: "c:d.srt"},
	}
	if !reflect.DeepEqual(f.options, want) {
		t.Fatalf("options = %#v, want %#v", f.options, want)
	}
	opts.Headers.Set("X-Token", "broken\r\nInjected: 1")
	if err := p.Open("https://example.test/file", opts); err == nil || f.entry != 1 {
		t.Fatal("invalid header reached mpv")
	}
	if err := p.Open("local.mkv", OpenOptions{}); err != nil || len(f.options) != 0 {
		t.Fatalf("options carried over: %#v, %v", f.options, err)
	}
	tracks, err := p.Tracks()
	if err != nil {
		t.Fatal(err)
	}
	wantTracks := []Track{
		{ID: 4, Kind: Audio, Title: "Dub", Language: "fr", Selected: true},
		{ID: 9, Kind: Subtitle, External: true, Forced: true},
	}
	if !reflect.DeepEqual(tracks, wantTracks) {
		t.Fatalf("tracks = %+v", tracks)
	}
	if err := p.SelectTrack(Audio, 4); err != nil {
		t.Fatal(err)
	}
	if err := p.SelectTrack(Subtitle, 0); err != nil {
		t.Fatal(err)
	}
	if err := p.Seek(4*time.Second, SeekKeyframe); err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"set", "aid", "4"}, {"set", "sid", "no"}, {"seek", "4", "absolute+keyframes"}}; !reflect.DeepEqual(f.commands, want) {
		t.Fatalf("commands = %#v, want %#v", f.commands, want)
	}
}
