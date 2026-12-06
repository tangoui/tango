//go:build linux && !android

package gl

import (
	"errors"
	"image"
	"testing"
	"unsafe"

	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/internal/render/gpu/internal/windowvideotest"
	"github.com/tangoui/tango/ui/paint"
)

func TestGLWindowVideo(t *testing.T) {
	d := newTestDevice(t)
	if d.windowContext.GLProc == nil {
		t.Skip(d.videoReason)
	}
	t.Logf("OpenGL renderer %s, capability %q", d.windowContext.GLRenderer, d.videoReason)
	// Exercise the native target on test VMs even when the application uses CPU.
	d.videoReason = ""
	windowvideotest.WindowVideo(t, d, func(ctx paint.WindowVideoContext, target paint.WindowVideoTarget, img *image.RGBA) error {
		if ctx.Backend != paint.WindowVideoGL || ctx.GLProc("glBindFramebuffer") == 0 || ctx.GLRenderer == "" {
			return errors.New("video callback borrowed the wrong GL context")
		}
		d.f.BindFramebuffer(glFRAMEBUFFER, target.GLFramebuffer)
		// A texture upload followed by an unfiltered blit tests FBO ownership
		// and the row orientation expected by paint.ExternalTexture.
		tmp, err := newRenderTex(d.f, gpu.TexImage, target.Size)
		if err != nil {
			return err
		}
		defer tmp.release(d.f)
		w, h := int32(target.Size.X), int32(target.Size.Y)
		d.f.TexSubImage2D(glTEXTURE_2D, 0, 0, 0, w, h, glRGBA, glUNSIGNED_BYTE, unsafe.Pointer(&img.Pix[0]))
		d.f.BindFramebuffer(glREAD_FRAMEBUFFER, tmp.fbo)
		d.f.BindFramebuffer(glDRAW_FRAMEBUFFER, target.GLFramebuffer)
		d.f.BlitFramebuffer(0, 0, w, h, 0, 0, w, h, glCOLOR_BUFFER_BIT, glNEAREST)
		return nil
	}, d.ReadPixels, func() {
		setInjectGLError(t, func() uint32 { return glOUT_OF_MEMORY })
		if err := d.Execute(&gpu.Frame{Size: image.Pt(28, 24)}); !errors.Is(err, gpu.ErrDeviceLost) {
			t.Fatalf("device loss: %v", err)
		}
	}, d.Close)
}
