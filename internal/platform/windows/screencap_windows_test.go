//go:build windows && (amd64 || arm64)

package windows

import (
	"errors"
	"testing"
	"unsafe"

	"github.com/tangoui/tango/internal/platform"
)

func TestCaptureHRESULT(t *testing.T) {
	for code, want := range map[uintptr]error{
		0x80070005: platform.ErrPermissionDenied,
		0x800704ec: platform.ErrPermissionDenied,
		0x80040154: platform.ErrUnsupported,
		0x887a0026: platform.ErrDisplayChanged,
	} {
		if got := capHRESULT("capture", code); !errors.Is(got, want) {
			t.Errorf("HRESULT %#x: %v, want %v", code, got, want)
		}
	}
	if unsafe.Sizeof(captureTextureDesc{}) != 44 || unsafe.Sizeof(captureMapped{}) != 16 {
		t.Fatal("unexpected D3D11 structure layout")
	}
}
