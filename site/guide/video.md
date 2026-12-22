# 视频播放

实验性 `github.com/tangoui/tango/video` 包在 macOS、Windows 和 Linux 上使用 libmpv 0.37 或更新版本。用 `video.New` 创建播放器，`Open` 接受本地路径或 URL，退出时调用 `Close`。启用 `video.Options.Video` 后，可在自绘窗口中用 `ui.Video(c, player, layout.Grow(1))` 显示画面。

## 接入与分发

先安装 libmpv，然后运行 `go run ./examples/video /path/to/video.mp4`。一个播放器在其生命周期内只绑定一个视频视图。默认保留完整画面；用 `.Fit(ui.VideoCover)` 裁切填满，或用 `.Body(fn)` 叠加自定义控件。关闭窗口时调用 `player.Close()`。

| 平台 | 渲染与运行库 |
| --- | --- |
| macOS | Metal 显示视频帧；开发时可使用 Homebrew 的 libmpv，分发时可将动态库放入应用包。 |
| Windows | 优先使用 D3D11，无法使用时回退到软件路径；可将 libmpv DLL 与程序放在一起。 |
| Linux | 使用 GtkGLArea 和系统的 `libmpv.so.2`；软件 GL 环境下可用 `TANGO_RENDERER=gpu` 运行示例。 |

Windows 与 Linux 的首次 `Open` 可能在 GPU 表面就绪前排队。打开后没有画面时，同时检查 `OnEvent` 的 `video.Error` 和 `player.VideoError()`；验证发布包时也要检查目标机器是否能加载 libmpv 及其依赖。见[随包原生库](./packaging#随包原生库)。

## 系统媒体控制

播放音视频不需要注册系统媒体会话。如果希望系统媒体键控制应用，或希望桌面显示正在播放的标题，在 `OnReady` 后用 `sys/nowplaying` 包的 `nowplaying.New(app, opts)` 创建会话。设置应用的 `ID`、`Name`，只为实际支持的操作提供回调，例如 `Play`、`Pause`、`Next` 或 `Seek`。回调在主线程执行；应用负责调用播放器，再用 `Session.Update` 报告曲名、播放状态和位置。停止提供媒体控制时调用 `Session.Close()`。后端不支持时可处理 `tango.ErrUnsupported`，继续使用应用内的播放控件。

## 播放事件与重绘

`video.Options.OnEvent` 在应用主线程执行。尺寸、暂停、时长、HDR 等状态变化由 `Changed` 通知，载入、播放结束和错误分别有 `Loaded`、`Finished` 和 `Error`。位置、缓冲状态和缓冲百分比由 `Progress` 通知。

普通 `Progress` 默认每 250 ms 合并一次，每秒最多更新四次。进度条和时间文字有稳定的更新频率，视频画面按帧独立刷新。设置正数 `ProgressInterval` 可更改间隔，零使用默认值，负值关闭节流。载入、seek 完成、播放结束会立即派发进度快照。`State()` 始终返回最近已观察到的状态。

原来在 `Changed` 分支读取位置或缓冲状态的应用，需要将这些控件的更新迁到 `Progress`。没有进度控件的页面可直接跳过这类事件。`ui.Video` 自行请求视频帧的重绘。

```go
import (
    "time"
    "github.com/tangoui/tango/ui"
    "github.com/tangoui/tango/video"
)

func playerOptions(position *ui.Signal[time.Duration], playbackError *ui.Signal[error]) video.Options {
    return video.Options{
    Video: true,
    OnEvent: func(e video.Event) {
        switch e.Kind {
        case video.Progress:
            position.Set(e.State.Position)
        case video.Error:
            playbackError.Set(e.Err)
        }
    },
    }
}
```

这里的 `position` 和 `playbackError` 是窗口的信号状态。完整用法见 [examples/video](https://github.com/tangoui/tango/tree/main/examples/video)。
