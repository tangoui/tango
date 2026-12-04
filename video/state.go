package video

import (
	"time"
)

// Phase describes the lifecycle of the current source.
type Phase uint8

const (
	Idle Phase = iota
	Loading
	Ready
	Ended
	Failed
)

// HDR describes the source's reported color metadata. Luminance and light
// levels are in cd/m². Zero represents unavailable metadata.
type HDR struct {
	Active                                bool
	Transfer, Primaries                   string
	MinLuminance, MaxLuminance            float64
	MaxContentLight, MaxFrameAverageLight float64
}

// State is a snapshot of playback. Position and Duration are zero when
// unavailable. BufferPercent is mpv's cache fill percentage before resuming
// playback, from 0 to 100, or zero when unavailable.
type State struct {
	Source             string
	Phase              Phase
	Position, Duration time.Duration
	BufferPercent      float64
	Paused, Buffering  bool
	Width, Height      int
	HDR                HDR
}

// EventKind identifies a playback notification.
type EventKind uint8

const (
	// Changed reports changes such as pause, source, duration, dimensions,
	// HDR metadata, or track selection. Progress has its own event.
	Changed EventKind = iota
	Loaded
	Finished
	Error
	// Progress reports position, buffering state, or buffer percentage.
	// A snapshot also accompanies Loaded, Finished, and a completed seek.
	Progress
)

// Event carries the playback snapshot at the time of dispatch scheduling.
// Err is set for Error events. Consecutive Changed events and ordinary
// Progress events may be coalesced while the app's main thread is busy.
type Event struct {
	Kind  EventKind
	State State
	Err   error
}

// State returns the latest playback snapshot.
func (p *Player) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state
}

var observedProperties = []string{
	"pause", "time-pos", "duration", "paused-for-cache", "cache-buffering-state", "video-params", "track-list",
}

func progressProperty(name string) bool {
	return name == "time-pos" || name == "paused-for-cache" || name == "cache-buffering-state"
}

func (p *Player) updateProperty(name string) {
	if name == "track-list" {
		return
	}
	value, err := p.client.Property(name)
	switch name {
	case "pause":
		p.state.Paused, _ = value.(bool)
	case "time-pos":
		// libmpv can clear time-pos at EOF before the event is read.
		if err == nil && value != nil {
			p.state.Position = time.Duration(number(value) * float64(time.Second))
		}
	case "duration":
		p.state.Duration = time.Duration(number(value) * float64(time.Second))
	case "paused-for-cache":
		p.state.Buffering, _ = value.(bool)
	case "cache-buffering-state":
		p.state.BufferPercent = number(value)
	case "video-params":
		params, _ := value.(map[string]any)
		p.state.Width = int(number(params["w"]))
		p.state.Height = int(number(params["h"]))
		transfer := stringValue(params["gamma"])
		p.state.HDR = HDR{
			Active:   transfer == "pq" || transfer == "hlg",
			Transfer: transfer, Primaries: stringValue(params["primaries"]),
			MinLuminance: number(params["min-luma"]), MaxLuminance: number(params["max-luma"]),
			MaxContentLight: number(params["max-cll"]), MaxFrameAverageLight: number(params["max-fall"]),
		}
	}
}

func number(value any) float64 {
	switch n := value.(type) {
	case int64:
		return float64(n)
	case float64:
		return n
	}
	return 0
}

func stringValue(value any) string {
	s, _ := value.(string)
	return s
}
