package video

import (
	"image"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tangoui/tango/internal/videoview"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/video/internal/mpv"
)

type displayOutput struct {
	output        mpv.Output
	ready         chan struct{}
	readyOnce     sync.Once
	err           error
	software      bool
	diagnostics   bool
	invalidate    atomic.Pointer[func()]
	submitted     atomic.Uint64
	lastSubmitted atomic.Uint64
}

func (d *displayOutput) options() []mpv.Option {
	return append([]mpv.Option{{Name: "vo", Value: "libmpv"}, {Name: "keepaspect", Value: "no"}}, mpv.OutputOptions(d.software)...)
}

func (d *displayOutput) attach(client mpv.Client) error {
	out, err := mpv.NewOutput(client, mpv.OutputConfig{
		Invalidate: d.wake, Ready: d.readyOnceCallback, Software: d.software,
	})
	d.output = out
	return err
}

func (d *displayOutput) readyOnceCallback(err error) {
	d.readyOnce.Do(func() {
		d.err = err
		close(d.ready)
	})
}

func (d *displayOutput) close() {
	if d.output != nil {
		d.output.Close()
	}
	d.invalidate.Store(nil)
}

func (d *displayOutput) wake() {
	if fn := d.invalidate.Load(); fn != nil {
		(*fn)()
	}
}

func init() {
	videoview.Draw = drawPicture
}

func drawPicture(player any, size image.Point, now time.Time, renderer any, invalidate func()) videoview.Frame {
	p := player.(*Player)
	d, ok := p.output.(*displayOutput)
	if !ok || p.closedFlag.Load() {
		return videoview.Frame{}
	}
	if d.invalidate.Load() == nil {
		d.invalidate.CompareAndSwap(nil, &invalidate)
	}
	frame := d.output.Picture(size, now, renderer)
	result := videoview.Frame{
		Texture: paint.ExternalTexture{Handle: frame.Handle, W: frame.Size.X, H: frame.Size.Y,
			Gen: frame.Generation, Lease: frame.Lease},
		Next: frame.Next,
	}
	if frame.Release != nil || d.diagnostics {
		result.Finish = func(presented bool) {
			if frame.Release != nil {
				frame.Release()
			}
			if d.diagnostics && presented {
				generation := frame.Generation
				if frame.SubmittedGeneration != nil {
					generation = frame.SubmittedGeneration()
				}
				for previous := d.lastSubmitted.Load(); generation > previous; previous = d.lastSubmitted.Load() {
					if d.lastSubmitted.CompareAndSwap(previous, generation) {
						d.submitted.Add(1)
						break
					}
				}
			}
		}
	}
	return result
}

// Diagnostics reports cumulative renderer counts and the current libmpv
// playback counters when enabled by Options.Diagnostics. AVSync is the
// signed current audio/video difference. Path identifies the selected output.
type Diagnostics struct {
	Submitted, Evicted, Skipped uint64
	MPVDropped, MPVDelayed      uint64
	AVSync                      time.Duration
	Path                        string
	Err                         error
}

// Diagnostics reads the current counters. A zero value is returned when
// diagnostics were disabled. Reading mpv properties is charged to the caller.
func (p *Player) Diagnostics() Diagnostics {
	d, ok := p.output.(*displayOutput)
	if !ok || !d.diagnostics {
		return Diagnostics{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.available() != nil {
		return Diagnostics{}
	}
	stats := d.output.Stats()
	property := func(name string) float64 {
		value, _ := p.client.Property(name)
		return number(value)
	}
	return Diagnostics{
		Submitted: d.submitted.Load(), Evicted: stats.Evicted, Skipped: stats.Skipped,
		MPVDropped: uint64(max(0, property("frame-drop-count"))),
		MPVDelayed: uint64(max(0, property("vo-delayed-frame-count"))),
		AVSync:     time.Duration(property("avsync") * float64(time.Second)), Path: stats.Path, Err: stats.Err,
	}
}

type pendingOpen struct {
	source  string
	options []mpv.Option
}

// When window-backed output initializes on the first paint, accept one
// pending open. The last Open supersedes any preceding pending request.
func (p *Player) startDisplay(d *displayOutput) {
	select {
	case <-p.done:
		return
	case <-d.ready:
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.available() != nil {
		return
	}
	request := p.nextOpen
	p.nextOpen = nil
	if d.err != nil {
		p.fail(d.err)
	} else if request != nil {
		if err := p.load(request.source, request.options); err != nil {
			p.fail(err)
		}
	}
	d.wake()
}

// VideoError returns an output initialization or rendering error, when
// one has occurred. OnEvent reports initialization failures as well.
func (p *Player) VideoError() error {
	d, ok := p.output.(*displayOutput)
	if !ok || p.closedFlag.Load() {
		return nil
	}
	select {
	case <-d.ready:
		if d.err != nil {
			return d.err
		}
	default:
	}
	return d.output.Stats().Err
}

func (p *Player) wakeDisplay() {
	if d, ok := p.output.(*displayOutput); ok {
		d.wake()
	}
}
