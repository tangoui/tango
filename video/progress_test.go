package video

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/tangoui/tango/video/internal/mpv"
)

func TestProgressThrottle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := &fakeClient{props: map[string]any{"time-pos": 1.0}}
		var dispatch dispatcher
		var got []Event
		p := &Player{client: fake, post: dispatch.post, onEvent: func(e Event) { got = append(got, e) },
			state: State{Phase: Ready}, progressInterval: 250 * time.Millisecond}
		p.handle(mpv.Event{Kind: mpv.PropertyChanged, Property: "time-pos"})
		dispatch.drain()
		if len(got) != 1 || got[0].Kind != Progress || got[0].State.Position != time.Second {
			t.Fatalf("first progress = %+v", got)
		}
		time.Sleep(50 * time.Millisecond)
		fake.props["time-pos"] = 2.0
		p.handle(mpv.Event{Kind: mpv.PropertyChanged, Property: "time-pos"})
		fake.props["cache-buffering-state"] = 75.0
		p.handle(mpv.Event{Kind: mpv.PropertyChanged, Property: "cache-buffering-state"})
		fake.props["paused-for-cache"] = true
		p.handle(mpv.Event{Kind: mpv.PropertyChanged, Property: "paused-for-cache"})
		time.Sleep(199 * time.Millisecond)
		dispatch.drain()
		if len(got) != 1 || p.State().Position != 2*time.Second {
			t.Fatalf("before interval: events = %+v, state = %+v", got, p.State())
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		dispatch.drain()
		if len(got) != 2 || got[1].Kind != Progress || got[1].State.Position != 2*time.Second ||
			got[1].State.BufferPercent != 75 || !got[1].State.Buffering {
			t.Fatalf("coalesced progress = %+v", got)
		}
		fake.props["pause"] = true
		p.handle(mpv.Event{Kind: mpv.PropertyChanged, Property: "pause"})
		dispatch.drain()
		if len(got) != 3 || got[2].Kind != Changed || !got[2].State.Paused {
			t.Fatalf("pause event = %+v", got)
		}
	})
}

func TestProgressLifecycleAndSeek(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := &fakeClient{props: map[string]any{"time-pos": 1.0}}
		var dispatch dispatcher
		var got []Event
		p := &Player{client: fake, post: dispatch.post, onEvent: func(e Event) { got = append(got, e) },
			entry: 1, started: 1, state: State{Phase: Loading}, progressInterval: time.Hour}
		p.handle(mpv.Event{Kind: mpv.FileLoaded})
		dispatch.drain()
		if len(got) != 2 || got[0].Kind != Progress || got[0].State.Position != time.Second || got[1].Kind != Loaded {
			t.Fatalf("load events = %+v", got)
		}
		p.handle(mpv.Event{Kind: mpv.Seek})
		fake.props["time-pos"] = 7.0
		p.handle(mpv.Event{Kind: mpv.PropertyChanged, Property: "time-pos"})
		dispatch.drain()
		if len(got) != 2 {
			t.Fatalf("premature seek progress = %+v", got[2:])
		}
		fake.props["time-pos"] = 8.0
		p.handle(mpv.Event{Kind: mpv.PlaybackRestart})
		p.handle(mpv.Event{Kind: mpv.PlaybackRestart})
		dispatch.drain()
		if len(got) != 3 || got[2].Kind != Progress || got[2].State.Position != 8*time.Second {
			t.Fatalf("seek events = %+v", got[2:])
		}
		fake.props["time-pos"] = 9.0
		p.handle(mpv.Event{Kind: mpv.PropertyChanged, Property: "time-pos"})
		fake.props["time-pos"] = 10.0
		p.handle(mpv.Event{Kind: mpv.EndFile, Entry: 1, End: mpv.EndEOF})
		time.Sleep(time.Hour)
		synctest.Wait()
		dispatch.drain()
		if len(got) != 5 || got[3].Kind != Progress || got[3].State.Position != 10*time.Second || got[4].Kind != Finished {
			t.Fatalf("finish events = %+v", got[3:])
		}
	})
}

func TestProgressThrottleDisabled(t *testing.T) {
	fake := &fakeClient{events: make(chan mpv.Event, 1), props: map[string]any{"time-pos": 1.0}}
	var dispatch dispatcher
	var got []Event
	p, err := newPlayer(fake, dispatch.post, Options{ProgressInterval: -1, OnEvent: func(e Event) {
		got = append(got, e)
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	p.mu.Lock()
	p.state.Phase = Ready
	p.handle(mpv.Event{Kind: mpv.PropertyChanged, Property: "time-pos"})
	p.mu.Unlock()
	dispatch.drain()
	p.mu.Lock()
	fake.props["time-pos"] = 2.0
	p.handle(mpv.Event{Kind: mpv.PropertyChanged, Property: "time-pos"})
	p.mu.Unlock()
	dispatch.drain()
	if len(got) != 2 || got[1].Kind != Progress || got[1].State.Position != 2*time.Second {
		t.Fatalf("unthrottled events = %+v", got)
	}
}
