//go:build windows && (amd64 || arm64)

package windows

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/tangoui/tango/internal/platform"
	win "golang.org/x/sys/windows"
)

var (
	capD3D11          = systemDLL("d3d11.dll")
	capCreateDevice   = capD3D11.NewProc("D3D11CreateDevice")
	capDeviceFromDXGI = capD3D11.NewProc("CreateDirect3D11DeviceFromDXGIDevice")
	capRoUninitialize = combase.NewProc("RoUninitialize")
	capEnumWindows    = user32.NewProc("EnumWindows")
	capGetAffinity    = user32.NewProc("GetWindowDisplayAffinity")
	capSetAffinity    = user32.NewProc("SetWindowDisplayAffinity")

	capIIDSessionStatics = guid("2224a540-5974-49aa-b232-0882536f4cb5")
	capIIDItemInterop    = guid("3628e81b-3cac-4c60-b7f4-23ce0e0c3356")
	capIIDItem           = guid("79c3f95b-31f7-4ec2-a464-632ef5d30760")
	capIIDPoolStatics2   = guid("589b103f-6bbc-5df5-a991-02e28b3b66d5")
	capIIDSession2       = guid("2c39ae40-7d2e-5044-804e-8b6799d4cf9e")
	capIIDDXGIDevice     = guid("54ec77fa-1377-44e6-8c32-88fd5f44c84c")
	capIIDDXGIAccess     = guid("a9b3d012-3df2-4ee3-b8d1-8695f457d3c1")
	capIIDTexture        = guid("6f15aaf2-d208-4e89-9ab4-489535d34f9c")
	capIIDClosable       = guid("30d5a829-7fa4-4026-83bb-d75bae4ea99e")
)

const (
	capB8G8R8A8           = 87
	capExcludeFromCapture = 0x11 // WDA_EXCLUDEFROMCAPTURE, Windows 10 2004+
)

func (b *Backend) CheckPermission(p platform.Permission, done func(platform.PermissionStatus, error)) {
	if p != platform.PermScreenRecording || !sxWinRT() {
		done(platform.StatusNotDetermined, platform.ErrUnsupported)
		return
	}
	factory, hr := sxActivationFactory("Windows.Graphics.Capture.GraphicsCaptureSession", &capIIDSessionStatics)
	if factory == 0 {
		done(platform.StatusNotDetermined, capHRESULT("GraphicsCaptureSession", hr))
		return
	}
	defer release(factory)
	supported, hr := comOut[uint8](factory, 6) // IsSupported
	if failed(hr) {
		done(platform.StatusNotDetermined, capHRESULT("IsSupported", hr))
	} else if supported == 0 {
		done(platform.StatusNotDetermined, platform.ErrUnsupported)
	} else {
		done(platform.StatusGranted, nil)
	}
}

func (b *Backend) RequestPermission(p platform.Permission, done func(platform.PermissionStatus, error)) {
	b.CheckPermission(p, done)
}

func (b *Backend) PrepareScreenCapture(o platform.ScreenCaptureOptions) (platform.ScreenCapture, error) {
	display, err := platform.CaptureDisplay(b.Displays(), o.DisplayID)
	if err != nil {
		return nil, err
	}
	for _, monitor := range ixState.monitors {
		info, ok := captureMonitorInfo(monitor)
		if ok && syscall.UTF16ToString(info.Device[:]) == display.ID {
			return func(ctx context.Context, emit func(platform.ScreenFrame) error) error {
				return runWindowsCapture(ctx, monitor, info.Monitor, display.Scale, o, emit)
			}, nil
		}
	}
	return nil, platform.ErrDisplayChanged
}

func captureMonitorInfo(monitor uintptr) (ixMonitorInfoEx, bool) {
	info := ixMonitorInfoEx{Size: uint32(unsafe.Sizeof(ixMonitorInfoEx{}))}
	ok, _, _ := procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info)))
	return info, ok != 0
}

func capHRESULT(op string, hr uintptr) error {
	var kind error
	switch uint32(hr) {
	case 0x80070005, 0x800704ec: // E_ACCESSDENIED, ERROR_ACCESS_DISABLED_BY_POLICY
		kind = platform.ErrPermissionDenied
	case 0x80004002, 0x80040154, 0x8000000f, 0x887a0004: // missing interface/class, metadata or DXGI support
		kind = platform.ErrUnsupported
	case 0x887a0005, 0x887a0007, 0x887a0026, 0x80000013: // device removed/reset, access lost, object closed
		kind = platform.ErrDisplayChanged
	default:
		return hresultError(op, hr)
	}
	return fmt.Errorf("%w: %v", kind, hresultError(op, hr))
}

func capClose(object uintptr) {
	if closer := queryInterface(object, &capIIDClosable); closer != 0 {
		comCall(closer, 6)
		release(closer)
	}
	release(object)
}

type captureSize struct{ Width, Height int32 }

type captureTextureDesc struct {
	Width, Height, MipLevels, ArraySize, Format uint32
	SampleCount, SampleQuality                  uint32
	Usage, BindFlags, CPUAccessFlags, Misc      uint32
}

type captureMapped struct {
	Data                 unsafe.Pointer
	RowPitch, DepthPitch uint32
}

func runWindowsCapture(ctx context.Context, monitor uintptr, initial rect, scale float64, o platform.ScreenCaptureOptions, emit func(platform.ScreenFrame) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !has(sxProcRoInitialize) || !has(capRoUninitialize) || !has(capCreateDevice) || !has(capDeviceFromDXGI) {
		return platform.ErrUnsupported
	}
	hr, _, _ := sxProcRoInitialize.Call(1) // RO_INIT_MULTITHREADED
	if failed(hr) {
		return capHRESULT("RoInitialize", hr)
	}
	defer capRoUninitialize.Call()

	itemFactory, hr := sxActivationFactory("Windows.Graphics.Capture.GraphicsCaptureItem", &capIIDItemInterop)
	if itemFactory == 0 {
		return capHRESULT("GraphicsCaptureItem interop", hr)
	}
	defer release(itemFactory)
	var item uintptr
	hr = comCall(itemFactory, 4, monitor, uintptr(unsafe.Pointer(&capIIDItem)), uintptr(unsafe.Pointer(&item)))
	if failed(hr) {
		if info, ok := captureMonitorInfo(monitor); !ok || info.Monitor != initial {
			return platform.ErrDisplayChanged
		}
		return capHRESULT("CreateForMonitor", hr)
	}
	defer release(item)
	size, hr := comOut[captureSize](item, 7)
	if failed(hr) {
		return capHRESULT("GraphicsCaptureItem.Size", hr)
	}
	if size.Width <= 0 || size.Height <= 0 {
		return platform.ErrDisplayChanged
	}

	var device, immediate uintptr
	hr, _, _ = capCreateDevice.Call(0, 1, 0, 0x20, 0, 0, 7, // HARDWARE, BGRA_SUPPORT, D3D11_SDK_VERSION
		uintptr(unsafe.Pointer(&device)), 0, uintptr(unsafe.Pointer(&immediate)))
	if failed(hr) {
		return capHRESULT("D3D11CreateDevice", hr)
	}
	defer release(device)
	defer release(immediate)
	dxgi := queryInterface(device, &capIIDDXGIDevice)
	if dxgi == 0 {
		return platform.ErrUnsupported
	}
	defer release(dxgi)
	var winrtDevice uintptr
	hr, _, _ = capDeviceFromDXGI.Call(dxgi, uintptr(unsafe.Pointer(&winrtDevice)))
	if failed(hr) {
		return capHRESULT("CreateDirect3D11DeviceFromDXGIDevice", hr)
	}
	defer release(winrtDevice)
	factory, hr := sxActivationFactory("Windows.Graphics.Capture.Direct3D11CaptureFramePool", &capIIDPoolStatics2)
	if factory == 0 {
		return capHRESULT("CaptureFramePool activation", hr)
	}
	defer release(factory)
	var pool uintptr
	// SizeInt32 is an eight-byte plain struct passed in a register on both
	// supported Windows architectures.
	packed := uintptr(uint64(uint32(size.Width)) | uint64(uint32(size.Height))<<32)
	hr = comCall(factory, 6, winrtDevice, capB8G8R8A8, 2, packed, uintptr(unsafe.Pointer(&pool)))
	if failed(hr) {
		return capHRESULT("CreateFreeThreaded", hr)
	}
	defer capClose(pool)
	var session uintptr
	if hr = comCall(pool, 10, item, uintptr(unsafe.Pointer(&session))); failed(hr) {
		return capHRESULT("CreateCaptureSession", hr)
	}
	defer capClose(session)
	if !o.IncludeCursor {
		v2 := queryInterface(session, &capIIDSession2)
		if v2 == 0 {
			return platform.ErrUnsupported
		}
		defer release(v2)
		if hr = comCall(v2, 7, 0); failed(hr) {
			return capHRESULT("IsCursorCaptureEnabled", hr)
		}
	}

	affinity, err := beginCaptureAffinity(o.ExcludeOwn)
	if err != nil {
		return err
	}
	defer affinity.end()
	desc := captureTextureDesc{
		Width: uint32(size.Width), Height: uint32(size.Height), MipLevels: 1, ArraySize: 1,
		Format: capB8G8R8A8, SampleCount: 1, Usage: 3, CPUAccessFlags: 0x20000, // STAGING, READ
	}
	var staging uintptr
	if hr = comCall(device, 5, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&staging))); failed(hr) {
		return capHRESULT("CreateTexture2D", hr)
	}
	defer release(staging)
	if hr = comCall(session, 6); failed(hr) {
		return capHRESULT("StartCapture", hr)
	}

	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-timer.C:
		}
		now := time.Now()
		if info, ok := captureMonitorInfo(monitor); !ok || info.Monitor != initial {
			return platform.ErrDisplayChanged
		}
		changed, err := affinity.refresh()
		if err != nil {
			return err
		}
		nativeFrame, err := capLatestFrame(pool)
		if err != nil {
			return err
		}
		if nativeFrame != 0 {
			if changed {
				// Discard queued content from before a native window was excluded.
				capClose(nativeFrame)
			} else if err := capEmitFrame(nativeFrame, immediate, staging, size, scale, now, emit); err != nil {
				return err
			}
		}
		timer.Reset(max(0, time.Until(now.Add(o.Interval))))
	}
}

func capLatestFrame(pool uintptr) (uintptr, error) {
	var latest uintptr
	for range 2 { // frame pool capacity
		f, hr := comOut[uintptr](pool, 7) // TryGetNextFrame
		if failed(hr) {
			if latest != 0 {
				capClose(latest)
			}
			return 0, capHRESULT("TryGetNextFrame", hr)
		}
		if f == 0 {
			break
		}
		if latest != 0 {
			capClose(latest)
		}
		latest = f
	}
	return latest, nil
}

func capEmitFrame(frame, immediate, staging uintptr, size captureSize, scale float64, stamp time.Time, emit func(platform.ScreenFrame) error) error {
	defer capClose(frame)
	actual, hr := comOut[captureSize](frame, 8)
	if failed(hr) {
		return capHRESULT("CaptureFrame.ContentSize", hr)
	}
	if actual != size {
		return platform.ErrDisplayChanged
	}
	surface, hr := comOut[uintptr](frame, 6)
	if failed(hr) {
		return capHRESULT("CaptureFrame.Surface", hr)
	}
	defer release(surface)
	access := queryInterface(surface, &capIIDDXGIAccess)
	if access == 0 {
		return platform.ErrUnsupported
	}
	defer release(access)
	var texture uintptr
	if hr = comCall(access, 3, uintptr(unsafe.Pointer(&capIIDTexture)), uintptr(unsafe.Pointer(&texture))); failed(hr) {
		return capHRESULT("IDirect3DDxgiInterfaceAccess.GetInterface", hr)
	}
	defer release(texture)
	comCall(immediate, 47, staging, texture) // CopyResource
	var mapped captureMapped
	if hr = comCall(immediate, 14, staging, 0, 1, 0, uintptr(unsafe.Pointer(&mapped))); failed(hr) { // Map, D3D11_MAP_READ
		return capHRESULT("Map capture texture", hr)
	}
	defer comCall(immediate, 15, staging, 0) // Unmap
	if mapped.Data == nil || mapped.RowPitch < uint32(size.Width)*4 {
		return platform.ErrNotAvailable
	}
	stride := int(mapped.RowPitch)
	return emit(platform.ScreenFrame{
		Pixels: unsafe.Slice((*byte)(mapped.Data), stride*int(size.Height)), Width: int(size.Width), Height: int(size.Height),
		Stride: stride, Scale: scale, Timestamp: stamp,
	})
}

// Display affinity is a property of each HWND. Share the lease among
// exclusion streams, and preserve each window's original affinity.
var captureAffinity struct {
	sync.Mutex
	ordinary, excluded int
	saved              map[uintptr]uint32
	changed            bool
	err                error
}

type captureAffinityLease struct{ excludes bool }

func beginCaptureAffinity(exclude bool) (captureAffinityLease, error) {
	captureAffinity.Lock()
	defer captureAffinity.Unlock()
	lease := captureAffinityLease{exclude}
	if !exclude {
		if captureAffinity.excluded > 0 {
			return lease, fmt.Errorf("%w: a capture with window exclusion is active", platform.ErrNotAvailable)
		}
		captureAffinity.ordinary++
		return lease, nil
	}
	if captureAffinity.ordinary > 0 {
		return lease, fmt.Errorf("%w: a capture without window exclusion is active", platform.ErrNotAvailable)
	}
	if win.RtlGetVersion().BuildNumber < 19041 || !has(capSetAffinity) || !has(capGetAffinity) {
		return lease, platform.ErrUnsupported
	}
	if captureAffinity.excluded == 0 {
		captureAffinity.saved = make(map[uintptr]uint32)
		captureApplyAffinity()
		if err := captureAffinity.err; err != nil {
			restoreCaptureAffinity()
			return lease, err
		}
	}
	captureAffinity.excluded++
	return lease, nil
}

func (l captureAffinityLease) end() {
	captureAffinity.Lock()
	defer captureAffinity.Unlock()
	if !l.excludes {
		captureAffinity.ordinary--
		return
	}
	captureAffinity.excluded--
	if captureAffinity.excluded == 0 {
		restoreCaptureAffinity()
	}
}

func restoreCaptureAffinity() {
	for hwnd, old := range captureAffinity.saved {
		var pid uint32
		canvasGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid == uint32(os.Getpid()) {
			capSetAffinity.Call(hwnd, uintptr(old))
		}
	}
	captureAffinity.saved, captureAffinity.err, captureAffinity.changed = nil, nil, false
}

func (l captureAffinityLease) refresh() (bool, error) {
	if !l.excludes {
		return false, nil
	}
	captureAffinity.Lock()
	defer captureAffinity.Unlock()
	captureApplyAffinity()
	changed := captureAffinity.changed
	captureAffinity.changed = false
	return changed, captureAffinity.err
}

var captureWindowCallback = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
	var pid uint32
	canvasGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == uint32(os.Getpid()) {
		if visible, _, _ := canvasIsWindowVisible.Call(hwnd); visible != 0 {
			captureExcludeWindowLocked(hwnd)
		}
	}
	return 1
})

func captureApplyAffinity() {
	capEnumWindows.Call(captureWindowCallback, 0)
}

func captureExcludeNewWindow(hwnd uintptr) {
	captureAffinity.Lock()
	defer captureAffinity.Unlock()
	if captureAffinity.excluded > 0 {
		captureExcludeWindowLocked(hwnd)
	}
}

func captureExcludeWindowLocked(hwnd uintptr) {
	if _, ok := captureAffinity.saved[hwnd]; ok {
		return
	}
	var old, actual uint32
	got, _, _ := capGetAffinity.Call(hwnd, uintptr(unsafe.Pointer(&old)))
	if got == 0 {
		captureAffinity.err = platform.ErrUnsupported
		return
	}
	set, _, _ := capSetAffinity.Call(hwnd, capExcludeFromCapture)
	if set == 0 {
		captureAffinity.err = platform.ErrUnsupported
		return
	}
	captureAffinity.saved[hwnd] = old
	got, _, _ = capGetAffinity.Call(hwnd, uintptr(unsafe.Pointer(&actual)))
	if got == 0 || actual != capExcludeFromCapture {
		captureAffinity.err = platform.ErrUnsupported
	}
	captureAffinity.changed = true
}
