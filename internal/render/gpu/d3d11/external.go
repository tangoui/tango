package d3d11

import (
	"fmt"
	"github.com/tangoui/tango/internal/videoview"
	"image"

	"github.com/tangoui/tango/internal/render/gpu"
)

type externalImageKey struct {
	handle uintptr
	gen    uint64
	size   image.Point
}

func (k externalImageKey) uploadFor(b gpu.ExternalBind) (create, upload bool) {
	create = k.handle != b.Handle || k.size != image.Pt(b.W, b.H)
	return create, create || k.gen != b.Gen
}

func acquireExternalPixels(b gpu.ExternalBind) (videoview.ExternalBGRA, func(), error) {
	f, release, ok := videoview.AcquireExternalBGRA(b.Handle, b.Gen)
	if !ok {
		return videoview.ExternalBGRA{}, nil, fmt.Errorf("d3d11: external source %d has no frame at generation %d", b.Handle, b.Gen)
	}
	size := image.Pt(b.W, b.H)
	rowBytes := size.X * 4
	if f.Size != size || size.X <= 0 || size.Y <= 0 || f.Stride < rowBytes ||
		len(f.Pix) < rowBytes || (len(f.Pix)-rowBytes)/f.Stride < size.Y-1 {
		release()
		return videoview.ExternalBGRA{}, nil, fmt.Errorf("d3d11: invalid BGRA data for external source %d", b.Handle)
	}
	return f, release, nil
}
