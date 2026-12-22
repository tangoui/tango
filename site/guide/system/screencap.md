# screencap 屏幕采集

`github.com/tangoui/tango/sys/screencap` 可以截取桌面显示器或它的一块区域，也可以连续采集画面。先用 `screen.All(app)` 获取显示器 ID，再从 goroutine 调用采集函数。

## 截图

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

`Region` 是相对所选显示器左上角的逻辑像素坐标。零值表示整屏。区域与显示器边缘相交时会裁剪，完全在屏外时返回 `ErrInvalidOptions`。`DisplayID` 为空时采集主屏，Wayland 则由系统选择器选屏。

`Frame.BGRA` 按从上到下的顺序存放像素。每像素四字节，顺序为蓝、绿、红、透明度。每行占 `Stride` 字节。`Width`、`Height` 是物理像素，`Scale` 是物理像素与逻辑像素的比值。`Snapshot` 返回的像素由调用方持有。

## 连续采集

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

`Record` 串行调用回调，像素缓冲区会在回调之间复用。异步编码或排队时，请在回调返回前复制像素。用 `frame.Timestamp.Sub(firstTimestamp)` 计算单调的相对时间。画面静止或编码器处理较慢时，收到的帧率可能低于 `MaxFPS`。取消上下文或从回调返回错误会停止，`Record` 在释放后端资源后返回。采集目标拔出或变更尺寸时，可用 `errors.Is(err, screencap.ErrDisplayChanged)` 判断。

## 权限与平台

用 `permission.Check(app, permission.ScreenRecording)` 查询权限，用 `permission.Request(app, permission.ScreenRecording)` 触发系统授权。采集被拒绝时返回 `screencap.ErrPermissionDenied`。

| 平台 | 权限与后端 |
|---|---|
| macOS 12.3+ | ScreenCaptureKit。系统在「隐私与安全性 → 屏幕录制」管理权限。授权后如系统要求重启应用，请重启。 |
| Windows | Windows.Graphics.Capture 和 D3D11。支持屏幕采集的系统通常无需单独授权。隐藏光标及排除窗口需要 Windows 10 2004 或更新版本。 |
| Linux X11 | MIT-SHM。开启光标需要 XFixes。 |
| Linux Wayland | xdg-desktop-portal ScreenCast 和 PipeWire。由系统选择器授权一块显示器，权限按会话管理。指定显示器 ID 时请在选择器中选对应屏幕。 |
| 移动端与极简后端 | 返回 `ErrUnsupported`。 |

macOS 和 Windows 支持 `ExcludeOwnWindows`。Windows 在排除模式采集期间会设置本应用窗口的系统显示亲和性，采集结束后恢复。两种 Linux 会话对该选项返回 `ErrUnsupported`。

示例可以保存 PNG，或将 BGRA 帧通过标准输入交给已安装的 FFmpeg 写入 MP4。

```sh
go run ./examples/screencap -request -out screen.png
go run ./examples/screencap -request -record 5s -out screen.mp4
```
