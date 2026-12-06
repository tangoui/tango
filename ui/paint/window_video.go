package paint

import "image"

// WindowVideoBackend identifies the native renderer owning the video target.
type WindowVideoBackend string

const (
	WindowVideoD3D11 WindowVideoBackend = "d3d11"
	WindowVideoGL    WindowVideoBackend = "opengl"
)

// WindowVideoContext describes borrowed native GPU objects on the renderer's
// owning thread. The application must not release them or use them from
// another thread. D3D11 calls are serialized with the immediate context.
type WindowVideoContext struct {
	Backend                         WindowVideoBackend
	D3D11Device, D3D11Context       uintptr
	GLProc                          func(name string) uintptr
	GLVendor, GLRenderer, GLVersion string
}

// WindowVideoTarget is an RGBA8 UNORM target sized in physical texels. Draw
// must write premultiplied RGBA. Row zero is displayed at the top, including
// for GL (write it at framebuffer y=0). Native handles are borrowed for Draw.
type WindowVideoTarget struct {
	Size                   image.Point
	D3D11Texture, D3D11RTV uintptr
	GLFramebuffer          uint32
}

// WindowVideoSource identifies a logical image stream. Keep the same source
// pointer across generations and use a different source for each stream in
// a display list. The renderer calls Open lazily on a supported GPU. The
// callbacks may run on a render thread and must not call into the renderer.
type WindowVideoSource struct {
	Open func(WindowVideoContext) (WindowVideoSession, error)
}

// WindowVideoSession owns application GPU resources created in Open. Close
// runs on the owning device after a target resize, on failure, on eviction
// when the source stops being used, or on device destruction. The next
// compatible device or target size calls Open again.
type WindowVideoSession interface {
	Close()
}

// WindowVideoFrame supplies immutable callbacks for one ExternalTexture.Gen.
// Renderers may retain the frame across paints. A successful draw is reused
// for the same source, dimensions and generation. Acquire, if supplied,
// pins inputs for the duration of Draw. Draw must submit its reads or copy
// CPU inputs before it returns. CPU receives the reason for fallback and
// may return immutable premultiplied pixels for this generation.
type WindowVideoFrame struct {
	Source  *WindowVideoSource
	Acquire func() (release func())
	Draw    func(WindowVideoSession, WindowVideoTarget) error
	CPU     func(reason string) *image.RGBA
}

// CPUOp resolves the portable fallback in paint order. The returned op is
// nil for an omitted texture.
func (t ExternalTexture) CPUOp(reason string) Op {
	if t.Handle == 0 && (t.Video == nil || t.Video.Source == nil) {
		return nil
	}
	if t.Video != nil && t.Video.CPU != nil {
		if img := t.Video.CPU(reason); img != nil {
			return Image{Img: img, Rect: t.Rect, Radii: t.Radii}
		}
	}
	return FillRect{Rect: t.Rect, Radii: t.Radii, Color: t.Fallback}
}
