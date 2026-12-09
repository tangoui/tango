//go:build darwin && !ios

package darwin

import (
	"errors"
	"testing"

	"github.com/tangoui/tango/internal/platform"
)

func TestScreenCapturePermissionErrors(t *testing.T) {
	for _, code := range []int{-3801, -3803} {
		if !errors.Is(scFailureKind(code), platform.ErrPermissionDenied) {
			t.Errorf("error %d was not classified as a permission denial", code)
		}
	}
	if !errors.Is(scFailureKind(-3815), platform.ErrDisplayChanged) {
		t.Fatal("capture source disappeared")
	}
}
