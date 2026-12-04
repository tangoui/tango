package platform

import "time"

type MediaAction uint32

const (
	MediaPlay MediaAction = 1 << iota
	MediaPause
	MediaToggle
	MediaNext
	MediaPrevious
	MediaSeek
)

type MediaCommand struct {
	Action   MediaAction
	Position time.Duration
}

type NowPlayingState struct {
	Title, Artist, Album, TrackID string
	Duration, Position            time.Duration
	Rate                          float64
	Playback                      uint8 // stopped, paused, playing
}

type NowPlayingBackend interface {
	NewNowPlaying(id, name string, actions MediaAction, receive func(MediaCommand)) (NowPlayingSession, error)
}

type NowPlayingSession interface {
	Update(NowPlayingState) error
	Close()
}
