//go:build darwin && !ios

package darwin

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/tangoui/tango/internal/platform"
)

type mediaKey struct {
	command, action string
	kind            platform.MediaAction
}

var mediaKeys = []mediaKey{
	{"playCommand", "tangoPlay:", platform.MediaPlay},
	{"pauseCommand", "tangoPause:", platform.MediaPause},
	{"togglePlayPauseCommand", "tangoToggle:", platform.MediaToggle},
	{"nextTrackCommand", "tangoNext:", platform.MediaNext},
	{"previousTrackCommand", "tangoPrevious:", platform.MediaPrevious},
	{"changePlaybackPositionCommand", "tangoSeek:", platform.MediaSeek},
}

var mediaPlayer struct {
	sync.Mutex
	once        sync.Once
	err         error
	targetClass objc.Class
	session     *nowPlayingSession
	keys        map[string]id
}

type nowPlayingSession struct {
	target, info id
	receive      func(platform.MediaCommand)
	commands     []id
}

func loadMediaPlayer() error {
	mediaPlayer.once.Do(func() {
		lib, err := purego.Dlopen(frameworksDir+"MediaPlayer.framework/MediaPlayer", purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if err != nil {
			mediaPlayer.err = fmt.Errorf("%w: MediaPlayer: %v", platform.ErrUnsupported, err)
			return
		}
		mediaPlayer.keys = make(map[string]id)
		for _, name := range []string{"MPMediaItemPropertyTitle", "MPMediaItemPropertyArtist", "MPMediaItemPropertyAlbumTitle",
			"MPMediaItemPropertyPlaybackDuration", "MPNowPlayingInfoPropertyElapsedPlaybackTime", "MPNowPlayingInfoPropertyPlaybackRate"} {
			value := id(constPtr(lib, name))
			if value == 0 {
				mediaPlayer.err = fmt.Errorf("%w: MediaPlayer has no %s", platform.ErrUnsupported, name)
				return
			}
			mediaPlayer.keys[name] = value
		}
		methods := make([]objc.MethodDef, 0, len(mediaKeys))
		for _, key := range mediaKeys {
			methods = append(methods, method(key.action, func(self id, _ objc.SEL, event id) int {
				return handleMediaKey(self, event, key.kind)
			}))
		}
		mediaPlayer.targetClass, mediaPlayer.err = objc.RegisterClass("TangoNowPlayingTarget", objc.GetClass("NSObject"), nil, nil, methods)
	})
	return mediaPlayer.err
}

func (b *backend) NewNowPlaying(_, _ string, actions platform.MediaAction, receive func(platform.MediaCommand)) (platform.NowPlayingSession, error) {
	if err := loadMediaPlayer(); err != nil {
		return nil, err
	}
	mediaPlayer.Lock()
	defer mediaPlayer.Unlock()
	if mediaPlayer.session != nil {
		return nil, errors.New("nowplaying: macOS already has a session for this app")
	}
	s := &nowPlayingSession{receive: receive}
	withPool(func() {
		s.info = send(class("MPNowPlayingInfoCenter"), "defaultCenter")
		center := send(class("MPRemoteCommandCenter"), "sharedCommandCenter")
		if s.info == 0 || center == 0 {
			return
		}
		s.target = send(id(mediaPlayer.targetClass), "new")
		for _, key := range mediaKeys {
			if actions&key.kind == 0 {
				continue
			}
			command := send(center, key.command)
			if command != 0 {
				send(command, "addTarget:action:", uintptr(s.target), uintptr(sel(key.action)))
				send(command, "setEnabled:", 1)
				s.commands = append(s.commands, command)
			}
		}
	})
	if s.target == 0 {
		return nil, platform.ErrUnsupported
	}
	mediaPlayer.session = s
	return s, nil
}

func handleMediaKey(target, event id, action platform.MediaAction) int {
	const commandFailed = 200
	mediaPlayer.Lock()
	s := mediaPlayer.session
	mediaPlayer.Unlock()
	if s == nil || s.target != target {
		return commandFailed
	}
	command := platform.MediaCommand{Action: action}
	if action == platform.MediaSeek {
		seconds := objc.Send[float64](event, sel("positionTime"))
		if !(seconds >= 0 && seconds < float64(time.Duration(1<<63-1))/float64(time.Second)) {
			return commandFailed
		}
		command.Position = time.Duration(seconds * float64(time.Second))
	}
	s.receive(command)
	return 0
}

func (s *nowPlayingSession) Update(state platform.NowPlayingState) error {
	withPool(func() {
		info := send(class("NSMutableDictionary"), "dictionary")
		put := func(key string, value id) {
			send(info, "setObject:forKey:", uintptr(value), uintptr(mediaPlayer.keys[key]))
		}
		number := func(n float64) id { return objc.Send[id](id(class("NSNumber")), sel("numberWithDouble:"), n) }
		put("MPMediaItemPropertyTitle", nsString(state.Title))
		put("MPMediaItemPropertyArtist", nsString(state.Artist))
		put("MPMediaItemPropertyAlbumTitle", nsString(state.Album))
		if state.Duration > 0 {
			put("MPMediaItemPropertyPlaybackDuration", number(state.Duration.Seconds()))
		}
		put("MPNowPlayingInfoPropertyElapsedPlaybackTime", number(state.Position.Seconds()))
		var rate float64
		status := uintptr(3) // MPNowPlayingPlaybackStateStopped
		if state.Playback == 2 {
			rate, status = state.Rate, 1
		} else if state.Playback == 1 {
			status = 2
		}
		put("MPNowPlayingInfoPropertyPlaybackRate", number(rate))
		send(s.info, "setNowPlayingInfo:", uintptr(info))
		if send(s.info, "respondsToSelector:", uintptr(sel("setPlaybackState:"))) != 0 {
			send(s.info, "setPlaybackState:", status)
		}
	})
	return nil
}

func (s *nowPlayingSession) Close() {
	mediaPlayer.Lock()
	mediaPlayer.session = nil
	mediaPlayer.Unlock()
	for _, command := range s.commands {
		send(command, "removeTarget:", uintptr(s.target))
		send(command, "setEnabled:", 0)
	}
	send(s.info, "setNowPlayingInfo:", 0)
	send(s.target, "release")
}
