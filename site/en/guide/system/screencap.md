# Screen capture

Use `github.com/tangoui/tango/sys/screencap` to take a screenshot or capture a stream of desktop frames. Get display IDs from `screen.All(app)` and call capture functions from a goroutine while the app is running.

## Take a screenshot

<!-- go-imports: github.com/tangoui/tango/sys/screencap image github.com/tangoui/tango github.com/tangoui/tango/sys/screen -->
<!-- go-imports: context -->
<!-- go-params: app *tango.App, ctx context.Context, display screen.Display -->
<!-- go-use: err frame -->
<!-- snippet -->
```go
opts := screencap.Options{
    DisplayID: display.ID,
    Region:    image.Rect(100, 100, 740, 580),
}
frame, err := screencap.Snapshot(ctx, app, opts)
```

The region is in logical pixels relative to the display's top-left corner. Leave it empty for the whole display. A region that overlaps an edge is clipped. A region outside the display returns `ErrInvalidOptions`. An empty display ID selects the primary display, or opens the system picker on Wayland.

`Frame.BGRA` contains top-down pixel rows in blue, green, red and alpha byte order, with `Stride` bytes per row. `Width` and `Height` are physical pixels, and `Scale` is the physical-to-logical pixel ratio. The caller owns the buffer returned by `Snapshot`.

## Capture a stream

<!-- go-imports: context github.com/tangoui/tango/sys/screencap github.com/tangoui/tango -->
<!-- go-params: app *tango.App -->
<!-- go-use: err -->
<!-- go-imports: time -->
<!-- go-params: ctx context.Context, opts screencap.Options, encoder interface{ WriteFrame([]byte, time.Time) error } -->
<!-- snippet -->
```go
ctx, stop := context.WithCancel(ctx)
defer stop()
opts.MaxFPS = 30
opts.IncludeCursor = true
err := screencap.Record(ctx, app, opts, func(frame screencap.Frame) error {
    return encoder.WriteFrame(frame.BGRA, frame.Timestamp)
})
```

`Record` calls the handler serially and reuses the pixel buffer between calls. Copy the pixels before returning if another goroutine or an encoder needs to retain them. Use `frame.Timestamp.Sub(firstTimestamp)` for elapsed time on the monotonic clock. A static desktop or a slow consumer may get fewer frames than `MaxFPS`. Cancel the context or return an error from the handler to stop. `Record` returns after releasing native resources. A missing display or changing capture dimensions can be detected with `errors.Is(err, screencap.ErrDisplayChanged)`.

## Permissions and platforms

Check access with `permission.Check(app, permission.ScreenRecording)`. Use `permission.Request(app, permission.ScreenRecording)` to request access. A refused capture returns `screencap.ErrPermissionDenied`.

| Platform | Capture and permission |
|---|---|
| macOS 12.3+ | ScreenCaptureKit. Manage access in Privacy & Security under Screen Recording. The OS may ask you to restart the app after granting access. |
| Windows | Windows.Graphics.Capture and D3D11. Supported systems generally require no separate permission prompt. Hiding the cursor or excluding windows requires Windows 10 version 2004 or later. |
| Linux X11 | MIT-SHM. Including the cursor requires XFixes. |
| Linux Wayland | xdg-desktop-portal ScreenCast and PipeWire. The user grants access to one display in the system picker. When passing a display ID, choose that display in the picker. |
| Mobile and minimal backends | Return `ErrUnsupported`. |

macOS and Windows support `ExcludeOwnWindows`. Windows sets display affinity on the app's windows for the duration of capture and restores it afterward. The Linux backends return `ErrUnsupported` when this option is enabled.

The example saves PNG screenshots or sends BGRA frames to an installed FFmpeg to write MP4.

```sh
go run ./examples/screencap -request -out screen.png
go run ./examples/screencap -request -record 5s -out screen.mp4
```
