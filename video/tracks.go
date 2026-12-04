package video

import (
	"errors"
	"fmt"
	"image/color"
	"math"
	"strconv"
	"time"

	"github.com/tangoui/tango/video/internal/mpv"
)

// TrackKind identifies a type of media track.
type TrackKind string

const (
	Audio    TrackKind = "audio"
	Subtitle TrackKind = "sub"
)

// Track describes an available audio or subtitle track in the current source.
type Track struct {
	ID                                  int64
	Kind                                TrackKind
	Title, Language, Codec              string
	Selected, Default, Forced, External bool
}

// Tracks returns the available audio and subtitle tracks.
func (p *Player) Tracks() ([]Track, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.available(); err != nil {
		return nil, err
	}
	value, err := p.client.Property("track-list")
	if errors.Is(err, mpv.ErrPropertyUnavailable) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("video: %w", err)
	}
	list, _ := value.([]any)
	var tracks []Track
	for _, value := range list {
		data, _ := value.(map[string]any)
		kind := TrackKind(stringValue(data["type"]))
		id, _ := data["id"].(int64)
		if id <= 0 || kind != Audio && kind != Subtitle {
			continue
		}
		track := Track{
			ID: id, Kind: kind, Title: stringValue(data["title"]),
			Language: stringValue(data["lang"]), Codec: stringValue(data["codec"]),
		}
		track.Selected, _ = data["selected"].(bool)
		track.Default, _ = data["default"].(bool)
		track.Forced, _ = data["forced"].(bool)
		track.External, _ = data["external"].(bool)
		tracks = append(tracks, track)
	}
	return tracks, nil
}

// SelectTrack selects an audio or subtitle track by ID. Zero disables that
// track kind, and -1 restores mpv's automatic selection.
func (p *Player) SelectTrack(kind TrackKind, id int64) error {
	var property string
	switch kind {
	case Audio:
		property = "aid"
	case Subtitle:
		property = "sid"
	default:
		return errors.New("video: unknown track kind")
	}
	switch {
	case id == 0:
		return p.command("set", property, "no")
	case id == -1:
		return p.command("set", property, "auto")
	case id > 0:
		return p.command("set", property, strconv.FormatInt(id, 10))
	default:
		return errors.New("video: invalid track ID")
	}
}

// AddSubtitle loads an external subtitle file and optionally selects it.
func (p *Player) AddSubtitle(path string, selectTrack bool) error {
	if err := validPath(path); err != nil {
		return err
	}
	mode := "auto"
	if selectTrack {
		mode = "select"
	}
	return p.command("sub-add", path, mode)
}

// SetSubtitleOffset applies a timing offset. A positive offset delays subtitles.
func (p *Player) SetSubtitleOffset(offset time.Duration) error {
	return p.command("set", "sub-delay", seconds(offset))
}

// SubtitleStyle configures text subtitles. Unset fields leave their current
// value in place. OverrideASS also applies styling to authored ASS subtitles.
type SubtitleStyle struct {
	_                   [0]func()
	Font                string
	Size                float64
	Foreground, Outline *color.NRGBA
	OutlineWidth        *float64
	OverrideASS         bool
}

// SetSubtitleStyle applies subtitle styling to the player.
func (p *Player) SetSubtitleStyle(style SubtitleStyle) error {
	if style.Size < 0 || style.Size > 900 || math.IsNaN(style.Size) {
		return errors.New("video: subtitle size must be between 0 and 900")
	}
	if width := style.OutlineWidth; width != nil && (*width < 0 || *width > 100 || math.IsNaN(*width)) {
		return errors.New("video: subtitle outline width must be between 0 and 100")
	}
	var options []mpv.Option
	if style.Font != "" {
		options = append(options, mpv.Option{Name: "sub-font", Value: style.Font})
	}
	if style.Size > 0 {
		options = append(options, mpv.Option{Name: "sub-font-size", Value: decimal(style.Size)})
	}
	if style.Foreground != nil {
		options = append(options, mpv.Option{Name: "sub-color", Value: subtitleColor(*style.Foreground)})
	}
	if style.Outline != nil {
		options = append(options, mpv.Option{Name: "sub-border-color", Value: subtitleColor(*style.Outline)})
	}
	if style.OutlineWidth != nil {
		options = append(options, mpv.Option{Name: "sub-border-size", Value: decimal(*style.OutlineWidth)})
	}
	override := "no"
	if style.OverrideASS {
		override = "force"
	}
	options = append(options, mpv.Option{Name: "sub-ass-override", Value: override})
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.available(); err != nil {
		return err
	}
	for _, option := range options {
		if err := p.client.Command("set", option.Name, option.Value); err != nil {
			return fmt.Errorf("video: %w", err)
		}
	}
	return nil
}

func subtitleColor(c color.NRGBA) string {
	return fmt.Sprintf("#%02X%02X%02X%02X", c.A, c.R, c.G, c.B)
}
