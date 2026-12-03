package tango

import "github.com/tangoui/tango/internal/platform"

// PointerState is the primary mouse button and cursor in logical desktop coordinates.
// Surface is zero when the foreground window under the cursor is outside the app.
type PointerState struct {
	// Surface is the Tango surface ID. OnWindow also reports hits on windows
	// owned by another application. Both are zero on the desktop background.
	Surface          uint64
	OnWindow         bool
	ScreenX, ScreenY int
	// DisplayID identifies the cursor's monitor when reported by the backend.
	DisplayID string
	// X and Y are content-relative logical coordinates when InContent is true.
	X, Y            int
	Down, InContent bool
}

// Pointer returns a native hit and cursor position in the same sample.
// It is supported on macOS, Windows and X11. Wayland does not expose a
// global cursor or a foreground-window hit and returns ErrUnsupported.
func (a *App) Pointer() (PointerState, error) {
	reader, ok := a.Backend().(platform.PointerReader)
	if !ok {
		return PointerState{}, platform.ErrUnsupported
	}
	type result struct {
		state platform.PointerState
		err   error
		ran   bool
	}
	r := Await(a, func() result {
		state, err := reader.ReadPointer()
		return result{state, err, true}
	})
	if !r.ran {
		return PointerState{}, ErrNotRunning
	}
	s := r.state
	return PointerState{Surface: uint64(s.Surface), OnWindow: s.OnWindow,
		ScreenX: s.ScreenX, ScreenY: s.ScreenY, DisplayID: s.DisplayID, X: s.X, Y: s.Y, Down: s.Down, InContent: s.InContent}, r.err
}
