package nowplaying

import (
	"errors"
	"testing"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/internal/platform"
	"github.com/tangoui/tango/internal/platform/fake"
	"github.com/tangoui/tango/internal/platform/fake/apphook"
	"github.com/tangoui/tango/internal/uithread"
)

type backend struct {
	*fake.Backend
	receive func(platform.MediaCommand)
	session nativeSession
}

type nativeSession struct {
	state  platform.NowPlayingState
	closed bool
}

func (b *backend) NewNowPlaying(_, _ string, _ platform.MediaAction, receive func(platform.MediaCommand)) (platform.NowPlayingSession, error) {
	b.receive = receive
	return &b.session, nil
}
func (s *nativeSession) Update(state platform.NowPlayingState) error { s.state = state; return nil }
func (s *nativeSession) Close()                                      { s.closed = true }

func TestSession(t *testing.T) {
	b := &backend{Backend: fake.New()}
	app := apphook.NewApp(b, tango.Options{}).(*tango.App)
	ready, done := make(chan uint64, 1), make(chan error, 1)
	app.OnReady(func() { ready <- uithread.GoroutineID() })
	go func() { done <- app.Run() }()
	t.Cleanup(func() {
		app.Quit()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	main := <-ready
	called := make(chan uint64, 2)
	var session *Session
	var err error
	session, err = New(app, Options{ID: "test.player", Name: "Test", Play: func() { called <- uithread.GoroutineID() }})
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Update(State{Title: "Example", Rate: 1, Playback: Playing, Duration: time.Minute}); err != nil || b.session.state.Title != "Example" {
		t.Fatalf("update = %+v, %v", b.session.state, err)
	}
	b.receive(platform.MediaCommand{Action: platform.MediaPlay})
	select {
	case got := <-called:
		if got != main {
			t.Fatalf("callback ran on goroutine %d, want %d", got, main)
		}
	case <-time.After(time.Second):
		t.Fatal("missing play event")
	}
	if err := session.Close(); err != nil || !b.session.closed {
		t.Fatalf("close: %v", err)
	}
	b.receive(platform.MediaCommand{Action: platform.MediaPlay})
	tango.Await(app, func() bool { return true })
	if len(called) != 0 {
		t.Fatal("event delivered after close")
	}
	if err := session.Update(State{}); !errors.Is(err, ErrClosed) {
		t.Fatalf("update after close: %v", err)
	}
}
