//go:build windows && (amd64 || arm64)

package d3d11

import (
	"errors"
	"image"
	"runtime"
	"testing"
	"unsafe"

	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/internal/render/gpu/internal/windowvideotest"
	"github.com/tangoui/tango/ui/paint"
)

func TestD3D11WindowVideo(t *testing.T) {
	d := newTestDevice(t)
	if reason := d.WindowVideoUnavailable(); reason != "" {
		t.Skip(reason)
	}
	windowvideotest.WindowVideo(t, d, func(ctx paint.WindowVideoContext, target paint.WindowVideoTarget, img *image.RGBA) error {
		if ctx.Backend != paint.WindowVideoD3D11 || ctx.D3D11Device != d.dev || ctx.D3D11Context != d.ctx {
			return errors.New("video callback borrowed the wrong D3D11 context")
		}
		comCall(ctx.D3D11Context, ctxUpdateSubresource, target.D3D11Texture, 0, 0,
			uintptr(unsafe.Pointer(&img.Pix[0])), uintptr(img.Stride), 0)
		runtime.KeepAlive(img)
		return nil
	}, d.ReadPixels, func() {
		setInjectHR(t, func(call string) uintptr {
			if call == "GetDeviceRemovedReason" {
				return dxgiErrorDeviceRemoved
			}
			return 0
		})
		if err := d.Execute(&gpu.Frame{Size: image.Pt(28, 24)}); !errors.Is(err, gpu.ErrDeviceLost) {
			t.Fatalf("device loss: %v", err)
		}
	}, d.Close)
}
