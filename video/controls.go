package video

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango/video/internal/mpv"
)

// OpenOptions applies to one source. Headers can include User-Agent and
// Referer, which are applied as their dedicated mpv options.
type OpenOptions struct {
	_         [0]func()
	Headers   http.Header
	Start     time.Duration
	Subtitles []string
}

// Open replaces the current source with a local path or a URL. It returns
// after mpv accepts the request. Loaded and Error report the eventual result.
func (p *Player) Open(source string, opts OpenOptions) error {
	if err := validPath(source); err != nil {
		return err
	}
	options, err := fileOptions(opts)
	if err != nil {
		return err
	}
	if d, ok := p.output.(*displayOutput); ok {
		options = mpv.OutputFileOptions(source, options, d.software)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.available(); err != nil {
		return err
	}
	if d, ok := p.output.(*displayOutput); ok {
		select {
		case <-d.ready:
			if d.err != nil {
				return d.err
			}
		default:
			p.nextOpen = &pendingOpen{source: source, options: options}
			p.markLoading(source)
			return nil
		}
	}
	p.nextOpen = nil
	return p.load(source, options)
}

func (p *Player) load(source string, options []mpv.Option) error {
	entry, err := p.client.Load(source, options)
	if err != nil {
		return fmt.Errorf("video: %w", err)
	}
	p.entry, p.redirectLast = entry, 0
	if d, ok := p.output.(*displayOutput); ok {
		d.output.Reset()
	}
	p.markLoading(source)
	return nil
}

func (p *Player) markLoading(source string) {
	p.state = State{Source: source, Phase: Loading, Paused: p.state.Paused}
	p.emit(Changed, nil)
	p.wakeDisplay()
}

func fileOptions(opts OpenOptions) ([]mpv.Option, error) {
	var options []mpv.Option
	if opts.Start < 0 {
		return nil, errors.New("video: start position must be non-negative")
	}
	if opts.Start > 0 {
		options = append(options, mpv.Option{Name: "start", Value: seconds(opts.Start)})
	}
	keys := make([]string, 0, len(opts.Headers))
	for key := range opts.Headers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var fields []mpv.Option
	var userAgent, referrer string
	var hasUserAgent, hasReferrer bool
	for _, key := range keys {
		name := http.CanonicalHeaderKey(key)
		for _, value := range opts.Headers[key] {
			if !validHeader(key, value) {
				return nil, errors.New("video: invalid HTTP header")
			}
			switch name {
			case "User-Agent":
				if hasUserAgent {
					return nil, errors.New("video: multiple User-Agent values")
				}
				userAgent, hasUserAgent = value, true
			case "Referer":
				if hasReferrer {
					return nil, errors.New("video: multiple Referer values")
				}
				referrer, hasReferrer = value, true
			default:
				fields = append(fields, mpv.Option{Name: "http-header-fields-append", Value: name + ": " + value})
			}
		}
	}
	if hasUserAgent {
		options = append(options, mpv.Option{Name: "user-agent", Value: userAgent})
	}
	if hasReferrer {
		options = append(options, mpv.Option{Name: "referrer", Value: referrer})
	}
	options = append(options, fields...)
	for _, subtitle := range opts.Subtitles {
		if err := validPath(subtitle); err != nil {
			return nil, fmt.Errorf("subtitle: %w", err)
		}
		options = append(options, mpv.Option{Name: "sub-files-append", Value: subtitle})
	}
	return options, nil
}

func validHeader(name, value string) bool {
	if name == "" {
		return false
	}
	for i := range len(name) {
		c := name[i]
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' ||
			c >= 'a' && c <= 'z' || strings.ContainsRune("!#$%&'*+-.^`_|~", rune(c))) {
			return false
		}
	}
	for i := range len(value) {
		if c := value[i]; c < ' ' && c != '\t' || c == 127 {
			return false
		}
	}
	return true
}

func validPath(path string) error {
	if path == "" || strings.ContainsRune(path, 0) {
		return errors.New("video: path or URL must be non-empty and contain no NUL")
	}
	return nil
}

// Play resumes or begins playback.
func (p *Player) Play() error { return p.command("set", "pause", "no") }

// Pause pauses playback.
func (p *Player) Pause() error { return p.command("set", "pause", "yes") }

// SeekMode determines how a seek is resolved.
type SeekMode uint8

const (
	SeekExact SeekMode = iota
	SeekKeyframe
)

// Seek moves to an absolute position from the start of the source.
func (p *Player) Seek(position time.Duration, mode SeekMode) error {
	if position < 0 {
		return errors.New("video: seek position must be non-negative")
	}
	switch mode {
	case SeekExact:
		return p.command("seek", seconds(position), "absolute+exact")
	case SeekKeyframe:
		return p.command("seek", seconds(position), "absolute+keyframes")
	default:
		return errors.New("video: unknown seek mode")
	}
}

// SetSpeed changes the playback rate. A rate of 1 plays at normal speed.
func (p *Player) SetSpeed(rate float64) error {
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return errors.New("video: playback speed must be finite and positive")
	}
	return p.command("set", "speed", decimal(rate))
}

// SetVolume sets the audio volume as a percentage from 0 to 100.
func (p *Player) SetVolume(percent float64) error {
	if percent < 0 || percent > 100 || math.IsNaN(percent) {
		return errors.New("video: volume must be between 0 and 100")
	}
	return p.command("set", "volume", decimal(percent))
}

// SetMuted controls whether audio output is muted.
func (p *Player) SetMuted(muted bool) error { return p.command("set", "mute", yesNo(muted)) }

// SetLoop repeats the current source until disabled.
func (p *Player) SetLoop(loop bool) error {
	value := "no"
	if loop {
		value = "inf"
	}
	return p.command("set", "loop-file", value)
}

// HardwareDecoding selects the decode policy.
type HardwareDecoding uint8

const (
	HardwareAuto HardwareDecoding = iota
	HardwareOn
	HardwareOff
)

// SetHardwareDecoding changes the decode policy. HardwareAuto selects among
// safe hardware decoders. HardwareOn tries all available hardware decoders.
// mpv may fall back to software for unsupported sources.
func (p *Player) SetHardwareDecoding(mode HardwareDecoding) error {
	switch mode {
	case HardwareAuto:
		return p.command("set", "hwdec", "auto-safe")
	case HardwareOn:
		return p.command("set", "hwdec", "auto-unsafe")
	case HardwareOff:
		return p.command("set", "hwdec", "no")
	default:
		return errors.New("video: unknown hardware decoding mode")
	}
}

// Screenshot writes the current video frame as a PNG, overwriting an existing
// file at path. The path must have a .png extension.
func (p *Player) Screenshot(path string) error {
	if err := validPath(path); err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Ext(path), ".png") {
		return errors.New("video: screenshot path must end in .png")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("video screenshot: %w", err)
	}
	return p.command("screenshot-to-file", absolute, "video")
}

func seconds(duration time.Duration) string { return decimal(duration.Seconds()) }
func decimal(n float64) string              { return strconv.FormatFloat(n, 'f', -1, 64) }
func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}
