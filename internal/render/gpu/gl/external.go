//go:build linux || darwin

package gl

import (
	"image"
	"runtime"

	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/internal/videoview"
)

type externalImage struct {
	session   videoview.GLSession
	target    renderTex
	needsDraw bool
}

func (d *Device) SamplesExternal() bool { return d.externalContext.Proc != nil }

var _ gpu.ExternalSampler = (*Device)(nil)

func (d *Device) initExternalContext() {
	if runtime.GOOS == "linux" && !d.es {
		d.externalContext.Proc, _ = glProc()
		d.externalContext.Renderer = d.f.GetString(glRENDERER)
	}
	d.initWindowVideo()
}

func (d *Device) applyExternal(binds []gpu.ExternalBind) error {
	clear(d.externalImages)
	for handle, source := range d.externalSessions {
		if videoview.GLSource(handle) == nil {
			d.resetForExternal()
			source.session.Close()
			source.target.release(d.f)
			delete(d.externalSessions, handle)
		}
	}
	if len(binds) == 0 {
		return nil
	}
	if d.externalImages == nil {
		d.externalImages = make(map[int]*externalImage)
		d.externalSessions = make(map[uintptr]*externalImage)
	}
	for _, b := range binds {
		if b.Handle == 0 {
			continue
		}
		source := d.externalSessions[b.Handle]
		if source == nil {
			open := videoview.GLSource(b.Handle)
			if open == nil {
				continue
			}
			d.resetForExternal()
			session, err := open(d.externalContext)
			if err != nil {
				return err
			}
			source = &externalImage{session: session}
			d.externalSessions[b.Handle] = source
		}
		d.resetForExternal()
		f := d.f
		size := image.Pt(b.W, b.H)
		if source.target.size != size {
			target, err := newRenderTex(f, gpu.TexImage, size)
			if err != nil {
				return err
			}
			f.ColorMask(1, 1, 1, 1)
			clearBound(f, [4]float32{})
			source.target.release(f)
			source.target = target
			source.needsDraw = true
			d.resetForExternal()
		}
		if err := source.session.Draw(videoview.GLTarget{FBO: source.target.fbo, Size: size}, source.needsDraw); err != nil {
			return err
		}
		source.needsDraw = false
		d.externalImages[b.ID] = source
	}
	return nil
}

// libmpv expects default state. Tango restores its own drawing state in
// pipeline.bind and rebinding the textures before the first batch.
func (d *Device) resetForExternal() {
	f := d.f
	f.BindFramebuffer(glFRAMEBUFFER, 0)
	f.UseProgram(0)
	f.BindVertexArray(0)
	f.BindBuffer(glARRAY_BUFFER, 0)
	f.BindBuffer(glPIXEL_UNPACK_BUFFER, 0)
	f.BindBuffer(glPIXEL_PACK_BUFFER, 0)
	restoreUnpack(f)
	for unit := range d.pipe.samplers {
		f.ActiveTexture(glTEXTURE0 + uint32(unit))
		f.BindTexture(glTEXTURE_2D, 0)
		f.BindSampler(uint32(unit), 0)
	}
	f.ActiveTexture(glTEXTURE0)
	f.Disable(glBLEND)
	f.Disable(glSCISSOR_TEST)
	f.ColorMask(1, 1, 1, 1)
}

func (d *Device) releaseExternal() {
	d.releaseWindowVideo()
	for _, source := range d.externalSessions {
		d.resetForExternal()
		source.session.Close()
		source.target.release(d.f)
	}
	clear(d.externalSessions)
	clear(d.externalImages)
}
