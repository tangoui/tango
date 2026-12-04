//go:build linux && !android

package linux

import (
	"crypto/sha256"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/tangoui/tango/internal/platform"
)

const (
	mprisPath    = "/org/mpris/MediaPlayer2"
	mprisRoot    = "org.mpris.MediaPlayer2"
	mprisPlayer  = mprisRoot + ".Player"
	mprisNoTrack = mprisPath + "/TrackList/NoTrack"
)

const mprisRootXML = `<node><interface name="org.mpris.MediaPlayer2">
<method name="Raise"/>
<method name="Quit"/>
<property name="CanQuit" type="b" access="read"/>
<property name="CanRaise" type="b" access="read"/>
<property name="HasTrackList" type="b" access="read"/>
<property name="Identity" type="s" access="read"/>
<property name="DesktopEntry" type="s" access="read"/>
<property name="SupportedUriSchemes" type="as" access="read"/>
<property name="SupportedMimeTypes" type="as" access="read"/>
</interface></node>`

const mprisPlayerXML = `<node><interface name="org.mpris.MediaPlayer2.Player">
<method name="Play"/>
<method name="Pause"/>
<method name="PlayPause"/>
<method name="Next"/>
<method name="Previous"/>
<method name="Stop"/>
<method name="Seek"><arg name="Offset" type="x" direction="in"/></method>
<method name="SetPosition"><arg name="TrackId" type="o" direction="in"/><arg name="Position" type="x" direction="in"/></method>
<method name="OpenUri"><arg name="Uri" type="s" direction="in"/></method>
<signal name="Seeked"><arg name="Position" type="x"/></signal>
<property name="PlaybackStatus" type="s" access="read"/>
<property name="Metadata" type="a{sv}" access="read"/>
<property name="Rate" type="d" access="read"/>
<property name="MinimumRate" type="d" access="read"/>
<property name="MaximumRate" type="d" access="read"/>
<property name="Volume" type="d" access="read"/>
<property name="Position" type="x" access="read"/>
<property name="CanGoNext" type="b" access="read"/>
<property name="CanGoPrevious" type="b" access="read"/>
<property name="CanPlay" type="b" access="read"/>
<property name="CanPause" type="b" access="read"/>
<property name="CanSeek" type="b" access="read"/>
<property name="CanControl" type="b" access="read"/>
</interface></node>`

type mprisSession struct {
	conn              ptr
	busName, id, name string
	actions           platform.MediaAction
	receive           func(platform.MediaCommand)
	state             platform.NowPlayingState
	updated           time.Time
	unexport          []func()
}

type mprisRootObject mprisSession
type mprisPlayerObject mprisSession

func (b *backend) NewNowPlaying(id, name string, actions platform.MediaAction, receive func(platform.MediaCommand)) (platform.NowPlayingSession, error) {
	conn, err := bus(gBusTypeSession)
	if err != nil {
		return nil, err
	}
	s := &mprisSession{
		conn: conn, id: id, name: name, busName: mprisRoot + "." + id,
		actions: actions, receive: receive, state: platform.NowPlayingState{Rate: 1},
	}
	for _, item := range []struct {
		iface, xml string
		object     dbusObject
	}{
		{mprisRoot, mprisRootXML, (*mprisRootObject)(s)},
		{mprisPlayer, mprisPlayerXML, (*mprisPlayerObject)(s)},
	} {
		stop, err := exportObject(conn, mprisPath, item.iface, item.xml, item.object)
		if err != nil {
			s.unregister()
			return nil, err
		}
		s.unexport = append(s.unexport, stop)
	}
	reply, err := s.nameCall("RequestName", "("+gvString(s.busName)+", uint32 4)")
	if err != nil {
		s.unregister()
		return nil, err
	}
	code := gvChild(reply, 0)
	primary := gVariantGetUint32(code) == 1 // DBUS_REQUEST_NAME_REPLY_PRIMARY_OWNER
	gVariantUnref(code)
	gVariantUnref(reply)
	if !primary {
		s.unregister()
		return nil, fmt.Errorf("nowplaying: D-Bus name %s is already in use", s.busName)
	}
	return s, nil
}

func (s *mprisSession) nameCall(method, args string) (ptr, error) {
	return dbusCall(s.conn, "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", method, args, 3000)
}
func (s *mprisSession) unregister() {
	for _, fn := range s.unexport {
		fn()
	}
	s.unexport = nil
}
func (s *mprisSession) Close() {
	s.unregister()
	if reply, err := s.nameCall("ReleaseName", "("+gvString(s.busName)+",)"); err == nil {
		gVariantUnref(reply)
	}
}

func (s *mprisSession) Update(state platform.NowPlayingState) error {
	old := s.state
	oldPosition := s.position()
	s.state, s.updated = state, time.Now()
	o := (*mprisPlayerObject)(s)
	var props []string
	for _, name := range []string{"PlaybackStatus", "Rate", "MinimumRate", "MaximumRate", "Metadata"} {
		if v := o.value(name); v != (*mprisPlayerObject)(&mprisSession{state: old}).value(name) {
			props = append(props, gvString(name)+": <"+v+">")
		}
	}
	if len(props) != 0 {
		emit(s.conn, mprisPath, "org.freedesktop.DBus.Properties", "PropertiesChanged",
			"("+gvString(mprisPlayer)+", {"+strings.Join(props, ", ")+"}, @as [])")
	}
	if s.trackPath() != mprisNoTrack && mediaTrackPath(old) == s.trackPath() && (oldPosition-state.Position).Abs() > time.Second {
		emit(s.conn, mprisPath, mprisPlayer, "Seeked", fmt.Sprintf("(int64 %d,)", state.Position.Microseconds()))
	}
	return nil
}

func (*mprisRootObject) call(_ string, _ ptr, inv ptr) { mprisUnsupported(inv) }
func (o *mprisRootObject) property(name string) ptr {
	switch name {
	case "CanQuit", "CanRaise", "HasTrackList":
		return propValue("false")
	case "Identity":
		return propValue(gvString(o.name))
	case "DesktopEntry":
		return propValue(gvString(o.id))
	case "SupportedUriSchemes", "SupportedMimeTypes":
		return propValue("@as []")
	}
	return 0
}

func (o *mprisPlayerObject) property(name string) ptr { return propValue(o.value(name)) }
func (o *mprisPlayerObject) value(name string) string {
	s := (*mprisSession)(o)
	switch name {
	case "PlaybackStatus":
		return gvString([...]string{"Stopped", "Paused", "Playing"}[s.state.Playback])
	case "Metadata":
		if path := s.trackPath(); path != mprisNoTrack {
			state := s.state
			return fmt.Sprintf("{'mpris:trackid': <objectpath %s>, 'mpris:length': <int64 %d>, 'xesam:title': <%s>, 'xesam:artist': <[%s]>, 'xesam:album': <%s>}",
				gvString(path), state.Duration.Microseconds(), gvString(state.Title), gvString(state.Artist), gvString(state.Album))
		}
		return "{'mpris:trackid': <objectpath " + gvString(mprisNoTrack) + ">}"
	case "Rate":
		return gvDouble(s.state.Rate)
	case "MinimumRate":
		return gvDouble(min(1, s.state.Rate))
	case "MaximumRate":
		return gvDouble(max(1, s.state.Rate))
	case "Volume":
		return "double 1.0"
	case "Position":
		return fmt.Sprintf("int64 %d", s.position().Microseconds())
	case "CanGoNext":
		return mprisBool(s.actions&platform.MediaNext != 0)
	case "CanGoPrevious":
		return mprisBool(s.actions&platform.MediaPrevious != 0)
	case "CanPlay":
		return mprisBool(s.actions&platform.MediaPlay != 0)
	case "CanPause":
		return mprisBool(s.actions&platform.MediaPause != 0)
	case "CanSeek":
		return mprisBool(s.actions&platform.MediaSeek != 0)
	case "CanControl":
		return mprisBool(s.actions != 0)
	}
	return ""
}

func (o *mprisPlayerObject) call(method string, params, inv ptr) {
	s := (*mprisSession)(o)
	var command platform.MediaCommand
	switch method {
	case "Play":
		command.Action = platform.MediaPlay
	case "Pause":
		command.Action = platform.MediaPause
	case "PlayPause":
		command.Action = platform.MediaToggle
		if s.actions&command.Action == 0 {
			command.Action = platform.MediaPlay
			if s.state.Playback == 2 {
				command.Action = platform.MediaPause
			}
		}
	case "Next":
		command.Action = platform.MediaNext
	case "Previous":
		command.Action = platform.MediaPrevious
	case "Seek":
		command.Action = platform.MediaSeek
		offset := gvChild(params, 0)
		micros := float64(s.position().Microseconds()) + float64(gd.vInt64(offset))
		gVariantUnref(offset)
		command.Position = s.clampMicros(micros)
	case "SetPosition":
		command.Action = platform.MediaSeek
		track := gvChild(params, 0)
		path := goStr(gVariantGetString(track, 0))
		gVariantUnref(track)
		pos := gvChild(params, 1)
		micros := gd.vInt64(pos)
		gVariantUnref(pos)
		if path == mprisNoTrack || path != s.trackPath() || micros < 0 ||
			s.state.Duration > 0 && micros > s.state.Duration.Microseconds() {
			returnValue(inv, "")
			return
		}
		command.Position = s.clampMicros(float64(micros))
	}
	if s.actions&command.Action == 0 {
		mprisUnsupported(inv)
		return
	}
	returnValue(inv, "")
	s.receive(command)
}

func (s *mprisSession) position() time.Duration {
	if s.state.Playback != 2 {
		return s.state.Position
	}
	return s.clampMicros(float64(s.state.Position.Microseconds()) + float64(time.Since(s.updated).Microseconds())*s.state.Rate)
}
func (s *mprisSession) clampMicros(micros float64) time.Duration {
	limit := float64(math.MaxInt64 / int64(time.Microsecond))
	if s.state.Duration > 0 {
		limit = float64(s.state.Duration.Microseconds())
	}
	return time.Duration(min(limit, max(0, micros))) * time.Microsecond
}
func (s *mprisSession) trackPath() string { return mediaTrackPath(s.state) }
func mediaTrackPath(state platform.NowPlayingState) string {
	track := state.TrackID
	if track == "" {
		track = state.Title + "\x00" + state.Artist + "\x00" + state.Album
		if track == "\x00\x00" && state.Playback == 0 {
			return mprisNoTrack
		}
	}
	return fmt.Sprintf("%s/Track/%x", mprisPath, sha256.Sum256([]byte(track)))
}
func mprisUnsupported(inv ptr) {
	gd.invReturnError(inv, "org.freedesktop.DBus.Error.NotSupported", "Command is not available")
}
func mprisBool(on bool) string {
	if on {
		return "true"
	}
	return "false"
}
