# 视频播放

实验性 `github.com/tangoui/tango/video` 包在 macOS、Windows 和 Linux 上使用 libmpv 0.37 或更新版本。用 `video.New` 创建播放器，`Open` 接受本地路径或 URL，退出时调用 `Close`。启用 `video.Options.Video` 后，可在自绘窗口中用 `ui.Video(c, player, layout.Grow(1))` 显示画面。

## 播放事件与重绘

`video.Options.OnEvent` 在应用主线程执行。尺寸、暂停、时长、HDR 等状态变化由 `Changed` 通知，载入、播放结束和错误分别有 `Loaded`、`Finished` 和 `Error`。位置、缓冲状态和缓冲百分比由 `Progress` 通知。

普通 `Progress` 默认每 250 ms 合并一次，每秒最多更新四次。进度条和时间文字有稳定的更新频率，视频画面按帧独立刷新。设置正数 `ProgressInterval` 可更改间隔，零使用默认值，负值关闭节流。载入、seek 完成、播放结束会立即派发进度快照。`State()` 始终返回最近已观察到的状态。

原来在 `Changed` 分支读取位置或缓冲状态的应用，需要将这些控件的更新迁到 `Progress`。没有进度控件的页面可直接跳过这类事件。`ui.Video` 自行请求视频帧的重绘。

```go
opts := video.Options{
    Video: true,
    OnEvent: func(e video.Event) {
        switch e.Kind {
        case video.Progress:
            position = e.State.Position
        case video.Error:
            playbackError = e.Err
        }
        runner.Invalidate()
    },
}
```

这里的 `runner`、`position` 和 `playbackError` 是窗口自己的状态。完整用法见 [examples/video](https://github.com/tangoui/tango/tree/main/examples/video)。
