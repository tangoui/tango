//go:build windows && (amd64 || arm64)

package windows

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tangoui/tango/internal/platform"
)

var (
	smtcInteropIID         = guid("ddb0472d-c911-4a1f-86d9-dc3d71a95f5a")
	smtcControlsIID        = guid("99fa3ff4-1742-42a6-902e-087d41f965ec")
	smtcControls2IID       = guid("ea98d2f6-7f3c-4af2-a586-72889808efb1")
	smtcButtonHandlerIID   = guid("0557e996-7b23-5bae-aa81-ea0d671143a4")
	smtcPositionHandlerIID = guid("44e34f15-bdc0-50a7-ace4-39e91fb753f1")
)

// Slots are relative to IInspectable, which occupies the first six entries.
// See Windows.Media.h and SystemMediaTransportControlsInterop.h in the SDK.
const (
	smtcGetForWindow       = 6
	smtcSetStatus          = 7
	smtcGetDisplayUpdater  = 8
	smtcSetEnabled         = 11
	smtcSetPlayEnabled     = 13
	smtcSetPauseEnabled    = 17
	smtcSetPreviousEnabled = 25
	smtcSetNextEnabled     = 27
	smtcAddButton          = 32
	smtcRemoveButton       = 33

	smtc2SetRate        = 11
	smtc2UpdateTimeline = 12
	smtc2AddPosition    = 13
	smtc2RemovePosition = 14

	smtcDisplaySetType    = 7
	smtcDisplaySetMediaID = 9
	smtcDisplayGetVideo   = 13
	smtcDisplayClear      = 16
	smtcDisplayUpdate     = 17

	smtcVideoSetTitle    = 7
	smtcVideoSetSubtitle = 9

	smtcTimelineSetStart    = 7
	smtcTimelineSetEnd      = 9
	smtcTimelineSetMinSeek  = 11
	smtcTimelineSetMaxSeek  = 13
	smtcTimelineSetPosition = 15
)

const (
	smtcStatusClosed  = 0
	smtcStatusStopped = 2
	smtcStatusPlaying = 3
	smtcStatusPaused  = 4
	smtcVideo         = 2
)

var mediaSession *smtcSession // main apartment; the system interface is per window

type smtcSession struct {
	setRate                      func(uintptr, float64) uintptr
	controls, controls2, display uintptr
	buttonToken, positionToken   int64
	hasButton, hasPosition       bool
}

func (*Backend) NewNowPlaying(_, _ string, actions platform.MediaAction, receive func(platform.MediaCommand)) (platform.NowPlayingSession, error) {
	if mediaSession != nil {
		return nil, errors.New("nowplaying: Windows already has a session for this app")
	}
	if !sxWinRT() {
		return nil, platform.ErrUnsupported
	}
	hwnd, err := sxWindow()
	if err != nil {
		return nil, err
	}
	interop, hr := sxActivationFactory("Windows.Media.SystemMediaTransportControls", &smtcInteropIID)
	if interop == 0 {
		return nil, fmt.Errorf("%w: %v", platform.ErrUnsupported, hresultError("SMTC activation", hr))
	}
	defer release(interop)
	s := &smtcSession{}
	hr = comCall(interop, smtcGetForWindow, hwnd, uintptr(unsafe.Pointer(&smtcControlsIID)), uintptr(unsafe.Pointer(&s.controls)))
	if failed(hr) || s.controls == 0 {
		return nil, fmt.Errorf("%w: %v", platform.ErrUnsupported, hresultError("SMTC GetForWindow", hr))
	}
	if err := s.bind(actions, receive); err != nil {
		s.Close()
		return nil, err
	}
	mediaSession = s
	return s, nil
}

func (s *smtcSession) bind(actions platform.MediaAction, receive func(platform.MediaCommand)) error {
	var hr uintptr
	s.display, hr = comOut[uintptr](s.controls, smtcGetDisplayUpdater)
	if failed(hr) || s.display == 0 {
		return hresultError("SMTC DisplayUpdater", hr)
	}
	s.controls2 = queryInterface(s.controls, &smtcControls2IID)
	if s.controls2 != 0 {
		purego.RegisterFunc(&s.setRate, comMethod(s.controls2, smtc2SetRate))
	}
	for _, control := range []struct {
		slot   int
		action platform.MediaAction
	}{
		{smtcSetPlayEnabled, platform.MediaPlay | platform.MediaToggle},
		{smtcSetPauseEnabled, platform.MediaPause | platform.MediaToggle},
		{smtcSetPreviousEnabled, platform.MediaPrevious},
		{smtcSetNextEnabled, platform.MediaNext},
	} {
		var enabled uintptr
		if actions&control.action != 0 {
			enabled = 1
		}
		if err := smtcSet("SMTC control availability", s.controls, control.slot, enabled); err != nil {
			return err
		}
	}
	if actions&^platform.MediaSeek != 0 {
		handler := sxNewDelegate(smtcButtonHandlerIID, func(_, args uintptr) {
			button, hr := comOut[int32](args, 6)
			if failed(hr) {
				return
			}
			if action := smtcAction(button, actions); action != 0 {
				receive(platform.MediaCommand{Action: action})
			}
		})
		hr = comCall(s.controls, smtcAddButton, handler, uintptr(unsafe.Pointer(&s.buttonToken)))
		release(handler)
		if failed(hr) {
			return hresultError("SMTC add ButtonPressed", hr)
		}
		s.hasButton = true
	}
	if actions&platform.MediaSeek != 0 && s.controls2 != 0 {
		handler := sxNewDelegate(smtcPositionHandlerIID, func(_, args uintptr) {
			ticks, hr := comOut[int64](args, 6)
			if !failed(hr) && ticks >= 0 && ticks <= int64(time.Duration(1<<63-1)/(100*time.Nanosecond)) {
				receive(platform.MediaCommand{Action: platform.MediaSeek, Position: time.Duration(ticks) * 100 * time.Nanosecond})
			}
		})
		hr = comCall(s.controls2, smtc2AddPosition, handler, uintptr(unsafe.Pointer(&s.positionToken)))
		release(handler)
		if failed(hr) {
			return hresultError("SMTC add PlaybackPositionChangeRequested", hr)
		}
		s.hasPosition = true
	}
	return smtcSet("SMTC IsEnabled", s.controls, smtcSetEnabled, 1)
}

func smtcAction(button int32, actions platform.MediaAction) platform.MediaAction {
	var action platform.MediaAction
	switch button {
	case 0:
		action = platform.MediaPlay
	case 1:
		action = platform.MediaPause
	case 6:
		action = platform.MediaNext
	case 7:
		action = platform.MediaPrevious
	}
	if (action == platform.MediaPlay || action == platform.MediaPause) && actions&action == 0 {
		action = platform.MediaToggle
	}
	return actions & action
}

func (s *smtcSession) Update(state platform.NowPlayingState) error {
	if err := s.metadata(state); err != nil {
		return err
	}
	if s.controls2 != 0 {
		if hr := s.setRate(s.controls2, state.Rate); failed(hr) {
			return hresultError("SMTC PlaybackRate", hr)
		}
		if err := s.timeline(state); err != nil {
			return err
		}
	}
	status := [...]uintptr{smtcStatusStopped, smtcStatusPaused, smtcStatusPlaying}[state.Playback]
	return smtcSet("SMTC PlaybackStatus", s.controls, smtcSetStatus, status)
}

func (s *smtcSession) metadata(state platform.NowPlayingState) error {
	if err := smtcSet("SMTC display type", s.display, smtcDisplaySetType, smtcVideo); err != nil {
		return err
	}
	video, hr := comOut[uintptr](s.display, smtcDisplayGetVideo)
	if failed(hr) || video == 0 {
		return hresultError("SMTC VideoProperties", hr)
	}
	defer release(video)
	subtitle := state.Artist
	if state.Album != "" {
		if subtitle != "" {
			subtitle += " · "
		}
		subtitle += state.Album
	}
	for _, field := range []struct {
		object uintptr
		slot   int
		value  string
	}{
		{s.display, smtcDisplaySetMediaID, state.TrackID},
		{video, smtcVideoSetTitle, state.Title},
		{video, smtcVideoSetSubtitle, subtitle},
	} {
		value := sxHString(field.value)
		err := smtcSet("SMTC metadata", field.object, field.slot, value)
		sxFreeHString(value)
		if err != nil {
			return err
		}
	}
	return smtcSet("SMTC display update", s.display, smtcDisplayUpdate)
}

func (s *smtcSession) timeline(state platform.NowPlayingState) error {
	timeline, hr := sxActivate("Windows.Media.SystemMediaTransportControlsTimelineProperties")
	if timeline == 0 {
		return hresultError("SMTC activate timeline", hr)
	}
	defer release(timeline)
	end := max(state.Duration, state.Position)
	for _, field := range []struct {
		slot  int
		value time.Duration
	}{
		{smtcTimelineSetStart, 0}, {smtcTimelineSetEnd, end},
		{smtcTimelineSetMinSeek, 0}, {smtcTimelineSetMaxSeek, end},
		{smtcTimelineSetPosition, state.Position},
	} {
		if err := smtcSet("SMTC set timeline", timeline, field.slot, uintptr(field.value/(100*time.Nanosecond))); err != nil {
			return err
		}
	}
	return smtcSet("SMTC update timeline", s.controls2, smtc2UpdateTimeline, timeline)
}

func (s *smtcSession) Close() {
	if s.hasPosition {
		comCall(s.controls2, smtc2RemovePosition, uintptr(s.positionToken))
	}
	if s.hasButton {
		comCall(s.controls, smtcRemoveButton, uintptr(s.buttonToken))
	}
	if s.display != 0 {
		comCall(s.display, smtcDisplayClear)
		comCall(s.display, smtcDisplayUpdate)
		release(s.display)
	}
	comCall(s.controls, smtcSetStatus, smtcStatusClosed)
	comCall(s.controls, smtcSetEnabled, 0)
	release(s.controls2)
	release(s.controls)
	if mediaSession == s {
		mediaSession = nil
	}
}

//go:uintptrescapes
func smtcSet(name string, object uintptr, slot int, args ...uintptr) error {
	if hr := comCall(object, slot, args...); failed(hr) {
		return hresultError(name, hr)
	}
	return nil
}
