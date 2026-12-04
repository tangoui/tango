// Package video provides Experimental, window-independent media playback.
package video

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/video/internal/mpv"
)

// ErrClosed is returned by operations on a closed player.
var ErrClosed = errors.New("video: player closed")

// Options configures a Player.
type Options struct {
	_ [0]func()

	// LibraryPath overrides the platform libmpv search. On macOS the default
	// looks in the app's Frameworks directory, then the Homebrew locations.
	LibraryPath string
	// OnEvent receives playback events on the app's main thread.
	OnEvent func(Event)
	// Video enables frame output for ui.Video. The default is headless.
	Video bool
	// SoftwareVideo selects software rendering and BGRA upload on Windows.
	SoftwareVideo bool
	// Diagnostics enables renderer counters for Diagnostics.
	Diagnostics bool
}

// Player owns a playback instance. Its methods are safe to call concurrently.
// Call Close to release the instance, for example when the app quits.
type Player struct {
	_ [0]func()

	client     mpv.Client
	output     frameOutput
	post       func(func())
	onEvent    func(Event)
	done       chan struct{}
	closeOnce  sync.Once
	closedFlag atomic.Bool
	nextOpen   *pendingOpen

	mu             sync.Mutex
	closed         bool
	shutdown       error
	state          State
	entry, started int64
	redirectLast   int64
	pending        []Event
	posted         bool
}

// frameOutput owns any renderer or native surface attached to an mpv client.
// Configure it before mpv initializes and tear it down before destroying mpv.
type frameOutput interface {
	options() []mpv.Option
	attach(mpv.Client) error
	close()
}

// New creates a player that dispatches events through app.Post. On macOS it
// and Linux or Windows it needs libmpv 0.37 or newer (client API version
// 2.2). Enable Options.Video to attach a frame output.
func New(app *tango.App, opts Options) (*Player, error) {
	if app == nil {
		return nil, errors.New("video: an app is required")
	}
	var output frameOutput
	if opts.Video {
		output = &displayOutput{ready: make(chan struct{}), software: opts.SoftwareVideo, diagnostics: opts.Diagnostics}
	}
	return newNativePlayer(app.Post, opts, output, nil)
}

func newNativePlayer(post func(func()), opts Options, output frameOutput, extra []mpv.Option) (*Player, error) {
	settings := []mpv.Option{
		{Name: "config", Value: "no"}, {Name: "terminal", Value: "no"},
		{Name: "load-scripts", Value: "no"}, {Name: "osc", Value: "no"},
		{Name: "input-default-bindings", Value: "no"}, {Name: "idle", Value: "yes"},
		{Name: "hwdec", Value: "auto-safe"}, {Name: "screenshot-format", Value: "png"},
	}
	if output == nil {
		settings = append(settings, mpv.Option{Name: "vo", Value: "null"})
	} else {
		settings = append(settings, output.options()...)
	}
	client, err := mpv.New(opts.LibraryPath, append(settings, extra...))
	if err != nil {
		return nil, err
	}
	return newPlayer(client, post, opts.OnEvent, output)
}

func newPlayer(client mpv.Client, post func(func()), fn func(Event), output frameOutput) (*Player, error) {
	if output != nil {
		if err := output.attach(client); err != nil {
			output.close()
			client.Close()
			return nil, err
		}
	}
	for _, property := range observedProperties {
		if err := client.Observe(property); err != nil {
			if output != nil {
				output.close()
			}
			client.Close()
			return nil, err
		}
	}
	p := &Player{client: client, output: output, post: post, onEvent: fn, done: make(chan struct{})}
	go p.readEvents()
	if d, ok := output.(*displayOutput); ok {
		go p.startDisplay(d)
	}
	return p, nil
}

// Close releases the player's native resources. It is safe to call repeatedly
// or from an event callback.
func (p *Player) Close() error {
	p.closeOnce.Do(func() {
		p.mu.Lock()
		p.closed = true
		p.closedFlag.Store(true)
		p.nextOpen = nil
		p.pending = nil
		p.mu.Unlock()

		p.client.Wakeup()
		<-p.done
		if p.output != nil {
			p.output.close()
		}
		p.client.Close()
	})
	return nil
}

func (p *Player) readEvents() {
	defer close(p.done)
	for {
		event := p.client.Wait()
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return
		}
		p.handle(event)
		p.mu.Unlock()
		if event.Kind == mpv.Shutdown {
			return
		}
	}
}

func (p *Player) handle(e mpv.Event) {
	switch e.Kind {
	case mpv.StartFile:
		p.started = e.Entry
		if p.redirectLast >= e.Entry && e.Entry > p.entry {
			p.entry = e.Entry
			p.state = State{Source: p.state.Source, Phase: Loading, Paused: p.state.Paused}
			p.emit(Changed, nil)
		}
	case mpv.FileLoaded:
		if p.state.Phase != Loading || p.entry != p.started {
			return
		}
		p.state.Phase = Ready
		for _, name := range observedProperties {
			p.updateProperty(name)
		}
		p.emit(Loaded, nil)
		p.wakeDisplay()
	case mpv.PropertyChanged:
		if p.state.Phase != Ready && e.Property != "pause" {
			return
		}
		previous := p.state
		p.updateProperty(e.Property)
		if e.Property == "track-list" || p.state != previous {
			p.emit(Changed, nil)
		}
		if e.Property == "video-params" && p.state != previous {
			p.wakeDisplay()
		}
	case mpv.EndFile:
		if p.entry != e.Entry {
			return
		}
		p.state.Buffering = false
		switch e.End {
		case mpv.EndEOF:
			p.state.Phase = Ended
			p.emit(Finished, nil)
		case mpv.EndError:
			p.fail(e.Err)
		case mpv.EndRedirect:
			if e.InsertCount > 0 {
				p.entry = e.InsertEntry
				p.redirectLast = e.InsertEntry + int64(e.InsertCount) - 1
			}
		default:
			p.state.Phase = Idle
			p.emit(Changed, nil)
		}
	case mpv.Overflow:
		p.fail(e.Err)
	case mpv.Shutdown:
		p.shutdown = e.Err
		p.fail(e.Err)
	}
}

func (p *Player) fail(err error) {
	if err == nil {
		err = errors.New("video: playback failed")
	}
	p.state.Phase = Failed
	p.wakeDisplay()
	p.state.Buffering = false
	p.emit(Error, err)
}

// emit runs with mu held. Keep terminal events in order while coalescing
// successive snapshots if the app has not drained its main-thread queue.
func (p *Player) emit(kind EventKind, err error) {
	if p.onEvent == nil {
		return
	}
	event := Event{Kind: kind, State: p.state, Err: err}
	if n := len(p.pending); n != 0 && kind == Changed && p.pending[n-1].Kind == Changed {
		p.pending[n-1] = event
	} else {
		p.pending = append(p.pending, event)
	}
	if !p.posted {
		p.posted = true
		p.post(p.deliver)
	}
}

func (p *Player) deliver() {
	p.mu.Lock()
	events := p.pending
	p.pending = nil
	p.posted = false
	p.mu.Unlock()
	for _, event := range events {
		p.mu.Lock()
		closed := p.closed
		p.mu.Unlock()
		if closed {
			return
		}
		p.onEvent(event)
	}
}

func (p *Player) available() error {
	if p.closed {
		return ErrClosed
	}
	return p.shutdown
}

func (p *Player) command(args ...string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.available(); err != nil {
		return err
	}
	if err := p.client.Command(args...); err != nil {
		return fmt.Errorf("video: %w", err)
	}
	if d, ok := p.output.(*displayOutput); ok && len(args) != 0 && args[0] == "seek" {
		d.output.Reset()
		d.wake()
	}
	return nil
}
