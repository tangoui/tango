//go:build windows && (amd64 || arm64)

package d3d11

import (
	"errors"
	"github.com/tangoui/tango/internal/videoview"

	"image"
	"sync/atomic"
)

var videoTextureID atomic.Uintptr

// VideoTexture is a render target that the Tango compositor can sample.
// The caller holds its frame lease from publication through submission.
type VideoTexture struct {
	d      *Device
	Handle uintptr
	t      texture // guarded by d.mu
}

func (r *presenterRenderer) VideoDevice() videoview.D3D11Device { return r.p.d }

// VideoContext serializes access to the device's immediate context with Tango.
// The callback owns any COM references it retains beyond this call.
func (d *Device) VideoContext(fn func(device uintptr) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return ErrClosed
	}
	if d.health.lost != nil {
		return d.health.lost
	}
	if isWARP(d.dev) {
		return errors.New("d3d11: video requires a hardware adapter")
	}
	comCall(d.ctx, ctxClearState)
	return fn(d.dev)
}

func (d *Device) NewVideoTexture(size image.Point) (videoview.D3D11Texture, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil, ErrClosed
	}
	t, err := newTexture(d.dev, size, layerSpec, nil, 0)
	if err != nil {
		return nil, err
	}
	// BGRA frame sources use increasing positive handles in the low range.
	v := &VideoTexture{d: d, Handle: videoTextureID.Add(1) | (^(^uintptr(0) >> 1)), t: t}
	if d.videoTextures == nil {
		d.videoTextures = make(map[uintptr]*VideoTexture)
	}
	d.videoTextures[v.Handle] = v
	return v, nil
}

func (v *VideoTexture) TextureHandle() uintptr { return v.Handle }

// Render invokes fn with the native render target under the context lock.
func (v *VideoTexture) Render(fn func(texture uintptr) error) error {
	d := v.d
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || v.t.tex == 0 {
		return ErrClosed
	}
	if d.health.lost != nil {
		return d.health.lost
	}
	comCall(d.ctx, ctxClearState)
	return fn(v.t.tex)
}

func (v *VideoTexture) Close() {
	v.d.mu.Lock()
	defer v.d.mu.Unlock()
	delete(v.d.videoTextures, v.Handle)
	v.t.release()
}
