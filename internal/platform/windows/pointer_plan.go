package windows

import "github.com/tangoui/tango/internal/platform"

func pointerScreenState(x, y, monitorDPI int, displayID string) platform.PointerState {
	return platform.PointerState{
		ScreenX: pxToDIP(x, monitorDPI), ScreenY: pxToDIP(y, monitorDPI), DisplayID: displayID,
	}
}

func primaryMouseKey(swapped bool) uintptr {
	if swapped {
		return 2 // VK_RBUTTON
	}
	return 1 // VK_LBUTTON
}
