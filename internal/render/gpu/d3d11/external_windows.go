//go:build windows && (amd64 || arm64)

package d3d11

import (
	"fmt"
	"github.com/tangoui/tango/internal/videoview"
	"image"
	"unsafe"

	"github.com/tangoui/tango/internal/render/gpu"
)

var externalSpec = textureSpec{
	format: formatB8G8R8A8Unorm, usage: usageDynamic, cpu: cpuAccessWrite,
	bind: bindShaderResource, views: viewSRV,
}

var _ gpu.ExternalSampler = (*Device)(nil)

func (*Device) SamplesExternal() bool { return true }

func (d *Device) applyExternals(binds []gpu.ExternalBind) error {
	for _, b := range binds {
		if b.Handle == 0 && b.Video != nil {
			if err := d.drawWindowVideo(b); err != nil {
				return err
			}
			continue
		}
		t := d.images[b.ID]
		create, upload := t.external.uploadFor(b)
		if !upload {
			continue
		}
		if video := d.videoTextures[b.Handle]; video != nil {
			if video.t.size != image.Pt(b.W, b.H) {
				return fmt.Errorf("d3d11: mismatched video texture size %dx%d", b.W, b.H)
			}
			if t.tex != video.t.tex {
				t.release()
				t = video.t
				addRef(t.tex)
				addRef(t.srv)
				addRef(t.rtv)
			}
			t.external = externalImageKey{handle: b.Handle, gen: b.Gen, size: video.t.size}
			d.images[b.ID] = t
			continue
		}
		frame, release, err := acquireExternalPixels(b)
		if err != nil {
			return err
		}
		if create {
			t, err = newTexture(d.dev, frame.Size, externalSpec, nil, 0)
			if err != nil {
				release()
				return d.failed(&allocError{Err: err})
			}
		}
		err = d.copyExternal(t, frame)
		release()
		if err != nil {
			t.release()
			// A successful WRITE_DISCARD can have discarded the old contents.
			if !create {
				delete(d.images, b.ID)
			}
			return d.failed(err)
		}
		if create {
			old := d.images[b.ID]
			old.release()
		}
		t.external = externalImageKey{handle: b.Handle, gen: b.Gen, size: frame.Size}
		d.images[b.ID] = t
	}
	return nil
}

func (d *Device) copyExternal(t texture, frame videoview.ExternalBGRA) error {
	// Each update fully replaces the texture. WRITE_DISCARD lets the
	// driver rename storage while queued draws still use the old frame.
	var mapped mappedSubresource
	hr := comCall(d.ctx, ctxMap, t.tex, 0, mapWriteDiscard, 0, uintptr(unsafe.Pointer(&mapped)))
	if err := hrError("Map external BGRA", hr); err != nil {
		return err
	}
	defer comCall(d.ctx, ctxUnmap, t.tex, 0)
	rowBytes := frame.Size.X * 4
	pitch := int(mapped.RowPitch)
	if mapped.Data == 0 || pitch < rowBytes {
		return fmt.Errorf("d3d11: invalid mapped BGRA texture %v", frame.Size)
	}
	dst := unsafe.Slice((*byte)(foreign(mapped.Data)), (frame.Size.Y-1)*pitch+rowBytes)
	for y := range frame.Size.Y {
		srcStart, dstStart := y*frame.Stride, y*pitch
		copy(dst[dstStart:dstStart+rowBytes], frame.Pix[srcStart:srcStart+rowBytes])
	}
	return nil
}
