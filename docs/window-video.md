# Window video sources

`paint.ExternalTexture` can sample an application frame in the window's
normal paint order. It respects the same clip, opacity, and destination
rectangle as an external image. The window video API in `ui/paint` is
experimental.

Keep one `WindowVideoSource` per stream. Each renderable frame carries
immutable callbacks and a generation. Publish a new generation when the
image changes and invalidate the runner. A change to the destination
rectangle can reuse the last generation. A change to the physical source
size closes the current session and opens a new one.

```go
source := &paint.WindowVideoSource{
    Open: func(ctx paint.WindowVideoContext) (paint.WindowVideoSession, error) {
        return openCompositor(ctx)
    },
}

// In the view's paint callback, submit the frame selected by the app.
list.External(paint.ExternalTexture{
    W: frame.Width, H: frame.Height, Gen: frame.Generation, Rect: bounds,
    Video: &paint.WindowVideoFrame{
        Source: source,
        Acquire: frame.Acquire,
        Draw: func(session paint.WindowVideoSession, target paint.WindowVideoTarget) error {
            return session.(*compositor).draw(target, frame)
        },
        CPU: func(reason string) *image.RGBA {
            return frame.CPUImage()
        },
    },
})
```

On Windows, `Open` borrows an `ID3D11Device` and its
`ID3D11DeviceContext`. `Draw` borrows an `ID3D11Texture2D` and
`ID3D11RenderTargetView` on the same device. Tango serializes these calls
with its immediate context. The draw callback can upload inputs, set
its pipeline, and render into the supplied target.

On Linux, the OpenGL context is current for all callbacks. Use
`ctx.GLProc` to load function addresses and `target.GLFramebuffer` as
the destination. Keep targets in RGBA8 UNORM, premultiply RGB by alpha,
and write the first image row at framebuffer y=0. Leave global context
state outside your pipeline intact.

On macOS, submit the IOSurface pointer in `Handle` and use
`ExternalTextureLease` to retain the IOSurface through Metal submission
and completion. To attach the same CPU fallback, populate `Video.CPU`.

The draw lease pins input buffers through command submission. An application
that uses a CPU staging pool must manage native GPU fences before reusing any
resources read asynchronously by its own commands. Tango orders sampling
after the draw in the same context. `Close` releases application GPU
resources while the device still owns the context. All callbacks must avoid
calling back into the window or renderer.

Tango uses the CPU frame under WARP, software OpenGL, the incompatible virgl
path, or if the compositor callback fails. The callback can return nil to
use the texture's fallback color. Cache expensive CPU composition per
generation if the same fallback may be read more than once.
