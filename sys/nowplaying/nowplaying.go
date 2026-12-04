// Package nowplaying provides Experimental system media metadata and media keys.
package nowplaying

import (
	"errors"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/internal/platform"
	"github.com/tangoui/tango/sys/internal/capcall"
)

// ErrClosed is returned when updating a closed session.
var ErrClosed = errors.New("nowplaying: session closed")

// Playback describes whether the current item is playing.
type Playback uint8

const (
	Stopped Playback = iota
	Paused
	Playing
)

// State is a playback snapshot. Position and Duration use media time.
// Rate defaults to 1. TrackID identifies the item across metadata updates.
type State struct {
	_                             [0]func()
	Title, Artist, Album, TrackID string
	Duration, Position            time.Duration
	Rate                          float64
	Playback                      Playback
}

// Options identifies the application and supplies its supported controls.
// Leave unsupported callbacks nil. Callbacks run on the app's main thread.
type Options struct {
	_                                   [0]func()
	ID                                  string // application identifier, e.g. "com.example.player"
	Name                                string
	Play, Pause, Toggle, Next, Previous func()
	Seek                                func(time.Duration)
}

// Session owns a system media session. Create it in OnReady or once the app is
// running. The session is closed when the app terminates.
type Session struct {
	_      [0]func()
	app    *tango.App
	native platform.NowPlayingSession // main thread only
}

var appID = regexp.MustCompile(`^[a-zA-Z0-9_-]+(\.[a-zA-Z0-9_-]+)*$`)

// New registers a system media session. A backend without media integration
// returns tango.ErrUnsupported.
func New(app *tango.App, opts Options) (*Session, error) {
	if app == nil {
		return nil, errors.New("nowplaying: an app is required")
	}
	backend, err := capcall.Backend[platform.NowPlayingBackend](app)
	if err != nil {
		return nil, err
	}
	if !appID.MatchString(opts.ID) || len(opts.ID) > 200 || !validText(opts.Name) || opts.Name == "" {
		return nil, errors.New("nowplaying: a valid application ID and name are required")
	}
	handlers := map[platform.MediaAction]func(){
		platform.MediaPlay: opts.Play, platform.MediaPause: opts.Pause,
		platform.MediaToggle: opts.Toggle, platform.MediaNext: opts.Next, platform.MediaPrevious: opts.Previous,
	}
	var actions platform.MediaAction
	for action, fn := range handlers {
		if fn != nil {
			actions |= action
		}
	}
	if opts.Seek != nil {
		actions |= platform.MediaSeek
	}
	return capcall.Sync(app, func() (*Session, error) {
		s := &Session{app: app}
		s.native, err = backend.NewNowPlaying(opts.ID, opts.Name, actions, func(command platform.MediaCommand) {
			app.Post(func() {
				if s.native == nil {
					return
				}
				if command.Action == platform.MediaSeek && opts.Seek != nil {
					opts.Seek(command.Position)
				} else if fn := handlers[command.Action]; fn != nil {
					fn()
				}
			})
		})
		if err != nil {
			return nil, err
		}
		app.OnLifecycle(func(life tango.Lifecycle) {
			if life == tango.Terminating {
				s.close()
			}
		})
		return s, nil
	})
}

// Update publishes a new snapshot to the system.
func (s *Session) Update(state State) error {
	if state.Playback > Playing || state.Duration < 0 || state.Position < 0 ||
		state.Rate < 0 || math.IsNaN(state.Rate) || math.IsInf(state.Rate, 0) {
		return errors.New("nowplaying: invalid playback state")
	}
	if !validText(state.Title) || !validText(state.Artist) || !validText(state.Album) || !validText(state.TrackID) {
		return errors.New("nowplaying: invalid metadata text")
	}
	if state.Rate == 0 {
		state.Rate = 1
	}
	if state.Duration > 0 {
		state.Position = min(state.Position, state.Duration)
	}
	_, err := capcall.Sync(s.app, func() (struct{}, error) {
		if s.native == nil {
			return struct{}{}, ErrClosed
		}
		return struct{}{}, s.native.Update(platform.NowPlayingState{
			Title: state.Title, Artist: state.Artist, Album: state.Album, TrackID: state.TrackID,
			Duration: state.Duration, Position: state.Position, Rate: state.Rate, Playback: uint8(state.Playback),
		})
	})
	return err
}

func validText(text string) bool { return utf8.ValidString(text) && !strings.ContainsRune(text, 0) }

// Close unregisters the media session. It is safe to call repeatedly.
func (s *Session) Close() error {
	_, err := capcall.Sync(s.app, func() (struct{}, error) {
		s.close()
		return struct{}{}, nil
	})
	if errors.Is(err, tango.ErrNotRunning) {
		return nil
	}
	return err
}

func (s *Session) close() {
	if s.native != nil {
		s.native.Close()
		s.native = nil
	}
}
