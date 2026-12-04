//go:build windows && (amd64 || arm64)

package windows

import (
	"syscall"
	"unsafe"

	"github.com/tangoui/tango/internal/platform"
)

var (
	pointerWindowFromPoint = user32.NewProc("WindowFromPoint")
	pointerMonitor         = user32.NewProc("MonitorFromPoint")
	pointerAncestor        = user32.NewProc("GetAncestor")
	pointerScreenToClient  = user32.NewProc("ScreenToClient")
	pointerWindowClass     = user32.NewProc("GetClassNameW")
	pointerKeyState        = user32.NewProc("GetAsyncKeyState")
)

func (b *Backend) ReadPointer() (platform.PointerState, error) {
	var pt point
	if ok, _, err := wxGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); ok == 0 {
		return platform.PointerState{}, err
	}
	packed := uintptr(uint64(uint32(pt.X)) | uint64(uint32(pt.Y))<<32)
	monitor, _, _ := pointerMonitor.Call(packed, monitorDefaultToNearest)
	info := ixMonitorInfoEx{Size: uint32(unsafe.Sizeof(ixMonitorInfoEx{}))}
	var displayID string
	if ok, _, _ := procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info))); monitor != 0 && ok != 0 {
		displayID = syscall.UTF16ToString(info.Device[:])
	}
	pointer := pointerScreenState(int(pt.X), int(pt.Y), monitorDPI(monitor), displayID)
	swapped, _, _ := wxGetSystemMetrics.Call(23) // SM_SWAPBUTTON
	button, _, _ := pointerKeyState.Call(primaryMouseKey(swapped != 0))
	pointer.Down = button&0x8000 != 0
	hit, _, _ := pointerWindowFromPoint.Call(packed)
	root, _, _ := pointerAncestor.Call(hit, 2)
	if root == 0 {
		root = hit
	}
	pointer.OnWindow = root != 0
	if s := b.surfaces[root]; s != nil {
		pointer.Surface = s.id
		var client rect
		procGetClientRect.Call(root, uintptr(unsafe.Pointer(&client)))
		if ok, _, _ := pointerScreenToClient.Call(root, uintptr(unsafe.Pointer(&pt))); ok != 0 {
			pointer.X, pointer.Y = pxToDIP(int(pt.X), dpiOf(root)), pxToDIP(int(pt.Y), dpiOf(root))
			pointer.InContent = pt.X >= client.Left && pt.Y >= client.Top && pt.X < client.Right && pt.Y < client.Bottom
		}
	} else if root != 0 {
		var class [64]uint16
		pointerWindowClass.Call(root, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
		switch syscall.UTF16ToString(class[:]) {
		case "Progman", "WorkerW", "#32769":
			pointer.OnWindow = false
		}
	}
	return pointer, nil
}
