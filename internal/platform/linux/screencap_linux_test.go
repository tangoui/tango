//go:build linux && !android

package linux

import (
	"errors"
	"image"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/tangoui/tango/internal/platform"
)

func TestPortalPermissionErrors(t *testing.T) {
	if !errors.Is(portalResponseError("Start", 1), platform.ErrPermissionDenied) {
		t.Fatal("canceled picker did not report a permission error")
	}
	if !errors.Is(portalBusError(dbus.Error{Name: "org.freedesktop.portal.Error.NotAllowed"}), platform.ErrPermissionDenied) {
		t.Fatal("portal denied capture")
	}
	if !errors.Is(portalBusError(dbus.Error{Name: "org.freedesktop.DBus.Error.UnknownInterface"}), platform.ErrUnsupported) {
		t.Fatal("portal lacks ScreenCast")
	}
}

func TestPortalMonitorPair(t *testing.T) {
	v := dbus.MakeVariant([]any{int32(-1920), int32(1080)})
	if got, ok := portalPair(v); !ok || got != image.Pt(-1920, 1080) {
		t.Fatal(got, ok)
	}
	if _, ok := portalPair(dbus.Variant{}); ok {
		t.Fatal("absent property parsed as a pair")
	}
}

func TestPipeWireFormatPod(t *testing.T) {
	w, h, format, err := readPipeWireFormat(pipeWireFormatPod(time.Second / 30))
	if w != 1920 || h != 1080 || format != platform.ScreenBGRX || err != nil {
		t.Fatal(w, h, format, err)
	}
}

func TestCompositeXCursorClipsAtDisplayEdge(t *testing.T) {
	src := []uintptr{0xffff0000, 0xff00ff00, 0xff0000ff}
	dst := make([]byte, 8)
	compositeXCursor(dst, 8, image.Rect(100, 20, 102, 21), &captureCursor{x: 100, y: 20, xhot: 1, width: 3, height: 1, pixels: &src[0]})
	if dst[1] != 255 || dst[4] != 255 || dst[2] != 0 || dst[6] != 0 {
		t.Fatal(dst)
	}
}
