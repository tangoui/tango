//go:build windows && (amd64 || arm64)

package d3d11

import (
	"errors"
	"image"

	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/ui/paint"
)

func (d *Device) WindowVideoUnavailable() string { return d.videoReason }

func (d *Device) drawWindowVideo(b gpu.ExternalBind) error {
	if d.videoReason != "" {
		return &gpu.WindowVideoError{Source: b.Video.Source, Err: errors.New(d.videoReason)}
	}
	size := image.Pt(b.W, b.H)
	t := d.images[b.ID]
	_, draw := t.external.uploadFor(b)
	if !draw {
		return nil
	}
	comCall(d.ctx, ctxClearState)
	if t.size != size {
		newTarget, err := newTexture(d.dev, size, layerSpec, nil, 0)
		if err != nil {
			return d.failed(err)
		}
		t.release()
		t = newTarget
		d.images[b.ID] = t
	}
	if d.windowVideo == nil {
		d.windowVideo = make(map[int]*gpu.WindowVideoSlot)
	}
	slot := d.windowVideo[b.ID]
	if slot == nil {
		slot = &gpu.WindowVideoSlot{}
		d.windowVideo[b.ID] = slot
	}
	err := slot.Draw(b.Video, b.Gen, paint.WindowVideoContext{
		Backend: paint.WindowVideoD3D11, D3D11Device: d.dev, D3D11Context: d.ctx,
	}, paint.WindowVideoTarget{Size: size, D3D11Texture: t.tex, D3D11RTV: t.rtv})
	// Unbind the render target before it is sampled by the UI.
	comCall(d.ctx, ctxClearState)
	if err != nil {
		if lost := d.removed(); lost != nil {
			d.releaseWindowVideo()
			return d.failed(lost)
		}
		return &gpu.WindowVideoError{Source: b.Video.Source, Err: err}
	}
	t.external = externalImageKey{gen: b.Gen, size: size}
	d.images[b.ID] = t
	return nil
}

func (d *Device) releaseWindowVideo() {
	for id, slot := range d.windowVideo {
		slot.Close()
		delete(d.windowVideo, id)
	}
}
