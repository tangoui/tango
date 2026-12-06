//go:build linux || darwin

package gl

import (
	"errors"
	"image"
	"strings"

	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/ui/paint"
)

type windowVideoImage struct {
	slot   gpu.WindowVideoSlot
	target renderTex
}

func (d *Device) initWindowVideo() {
	d.windowContext = paint.WindowVideoContext{
		Backend: paint.WindowVideoGL, GLProc: d.externalContext.Proc,
		GLVendor: d.f.GetString(glVENDOR), GLRenderer: d.f.GetString(glRENDERER), GLVersion: d.f.GetString(glVERSION),
	}
	d.videoReason = windowVideoReason(d.windowContext)
}

func windowVideoReason(ctx paint.WindowVideoContext) string {
	if ctx.GLProc == nil {
		return "no supported OpenGL context"
	}
	renderer := strings.ToLower(ctx.GLRenderer)
	for _, unsupported := range []string{"llvmpipe", "softpipe", "swrast", "virgl", "software rasterizer"} {
		if strings.Contains(renderer, unsupported) {
			return "unsupported OpenGL renderer: " + ctx.GLRenderer
		}
	}
	return ""
}

func (d *Device) WindowVideoUnavailable() string { return d.videoReason }

func (d *Device) applyWindowVideo(frame *gpu.Frame) error {
	for _, id := range frame.ImageFrees {
		d.freeWindowVideo(id)
	}
	for _, bind := range frame.ExternalBinds {
		if bind.Handle != 0 || bind.Video == nil {
			continue
		}
		if d.videoReason != "" {
			return &gpu.WindowVideoError{Source: bind.Video.Source, Err: errors.New(d.videoReason)}
		}
		if d.windowVideo == nil {
			d.windowVideo = make(map[int]*windowVideoImage)
		}
		target := d.windowVideo[bind.ID]
		if target == nil {
			target = &windowVideoImage{}
			d.windowVideo[bind.ID] = target
		}
		d.resetForExternal()
		size := image.Pt(bind.W, bind.H)
		if target.target.size != size {
			tex, err := newRenderTex(d.f, gpu.TexImage, size)
			if err != nil {
				return d.allocFailed(err)
			}
			target.target.release(d.f)
			target.target = tex
			d.resetForExternal()
		}
		err := target.slot.Draw(bind.Video, bind.Gen, d.windowContext, paint.WindowVideoTarget{
			Size: size, GLFramebuffer: target.target.fbo,
		})
		d.resetForExternal()
		if err != nil {
			if glErr := d.frameError(); errors.Is(glErr, gpu.ErrDeviceLost) {
				return glErr
			}
			return &gpu.WindowVideoError{Source: bind.Video.Source, Err: err}
		}
	}
	return nil
}

func (d *Device) freeWindowVideo(id int) {
	if v := d.windowVideo[id]; v != nil {
		d.resetForExternal()
		v.slot.Close()
		v.target.release(d.f)
		delete(d.windowVideo, id)
	}
}

func (d *Device) releaseWindowVideo() {
	for id := range d.windowVideo {
		d.freeWindowVideo(id)
	}
}
