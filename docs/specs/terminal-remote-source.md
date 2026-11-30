# 终端远端数据源

ohssh 这类应用可以让 daemon 持有 PTY 和权威 VT，同时在窗口里复用 Tango 的标准终端控件。窗口用可信前导初始化自己的 VT，再按 daemon 的顺序处理增量和网格尺寸。宿主仍负责传输、版本协商和重连。[VT 状态重放](terminal-state-replay.md)

## API

在 experimental 包 `ui/terminal` 中调用 `NewRemote(options, remoteOptions) (*Terminal, error)`，再把返回值交给 `terminal.View`。`options.Conn` 要实现 `terminal.RemoteConn`。

```go
type RemoteConn interface {
    Conn
    ReadUpdate(dst []byte) (n int, update Update, err error)
}
```

`ReadUpdate` 每次返回一项，元数据项的 `n` 为零。字节更新只写入 `dst[:n]`，可以在任意字节边界拆开。更新和错误一起返回时先处理更新。没有数据时返回零字节和零值 `Update`。终端从读协程顺序消费，`Close` 必须唤醒被阻塞的 `ReadUpdate`、`Write` 和 `Resize`。普通 `New(Options)` 始终使用 `Conn.Read`。

| `Update.Kind` | 内容与顺序 |
| --- | --- |
| `UpdateStart` | 每条流的第一项。提供正整数 `Cols`、`Rows` 与可选物理像素 `WidthPx`、`HeightPx`，零像素表示未知。`Replay: false` 从空网格直接接收增量。`Replay: true` 后接前导。 |
| `UpdateReplay` | 来自已信任 daemon 的 `vt.AppendState` 分片。源端快照与订阅切点须位于同一终端临界区。 |
| `UpdateReplayEnd` | 前导结束。只有解码器已确认前导完整有效，候选 VT 才在此处发布。 |
| `UpdateOutput` | 切点之后的 PTY 原始字节。 |
| `UpdateResize` | `Cols`、`Rows` 和可选像素，从该项开始适用。随输出在同一队列中交付。 |

`vt.NewReplayTarget` 的新增方法 `WriteReplay(b []byte) error` 用于前导专用分片。最后一片中如有多出的字节，解码器在安装前拒绝。重放完成后由 `Write` 接收增量。已有 `Write` 仍支持在一次调用中携带前导和增量。

## 接入、回退和输入

- 每次 `UpdateStart` 用声明的尺寸创建空白 VT。同一个 `View` 在重连后继续使用此 `Terminal`。流替换会清空选择、搜索匹配、拖拽和旧剪贴板审批，并刷新绘制缓存与同步输出计时器。`Lock` 返回的 VT 指针仅在这一次持锁期间有效。
- 前导损坏、截断或缺少结束事件时，窗口丢弃候选并继续在空网格接收增量。`RemoteOptions.OnReplayError` 每条失败的流调用一次，在读协程上且 VT 锁已释放。可以在回调中读当前 VT，宿主可异步安排重新 attach。回调应尽快返回，同步调用 `Close` 会等待当前读协程。协议错误或永久读失败通过 `Options.OnExit` 上报。需要继续使用同一个 View 时，让 Conn 在重连期间维持读循环，并在新连接上交付 `UpdateStart`。
- `RemoteOptions.AllowReplies` 默认为 false，抑制 DA、DSR、颜色等自动查询回复，并关闭 OSC 52 的剪贴板读写。设为 true 可恢复自动回复，OSC 52 同时受 `Options` 中的剪贴板策略控制。键盘、粘贴、程序鼠标和焦点报告仍按当前 VT 模式通过 `Conn.Write` 发送。本地选择、复制、搜索和 Cmd 点击 OSC 8 链接可照常使用。
- 正常实时输出仍触发 `Options.OnEvent`，前导安装不产生该回调。窗口和 daemon 如果都注册实时事件监听会各收到一份，宿主需要自行去重。处理提醒的应用可只在 daemon 侧注册提醒监听。
- `Conn.Resize` 报告窗口本地视口的格数和物理像素。`Terminal.Start` 会先报一次格数和零像素，View 随后报告实际像素。只有有序流和其 VT 字节语义驱动网格。宿主决定哪个窗口的视口可以成为下一次权威尺寸，并在更新 daemon 与 PTY 后发布该项。

## 视口与限制

- 超宽网格从左侧显示，超高网格的实时画面与底部对齐，滚轮、翻页和滚动条可浏览被裁掉的活动行及历史。偏小网格右侧和底部使用终端背景。搜索覆盖完整缓冲区，纵向定位匹配，横向裁剪区中的匹配仍计数。当前没有横向平移。远端 `ViewW.Clear` 返回实时视口并清除选择。
- `CellAt` 和选择使用缓冲区行号。程序鼠标使用权威活动区坐标。留白和历史行不发起新的程序鼠标报告，已捕获的拖动或释放仍发送。SGR 像素坐标按权威像素宽高换算，零尺寸的轴用本地物理像素。同步输出仍按 VT 的冻结快照绘制。
- 一次权威尺寸最多 16 Mi 格。前导的二进制与历史限制沿用 VT 重放协议。每个窗口通常创建独立 `Terminal`，分别维护本地交互状态。宿主负责按流区分帧、检测丢帧并决定重连后的恢复方式。

运行 `go run ./examples/terminal -remote` 可查看同进程两个 VT 的示例。窗口接收先前画面和后续输出，键入内容会回显，Enter 让 daemon 在 48 列和 120 列间切换。改变窗口大小可观察裁剪与留白。[内存连接实现](../../examples/terminal/remote.go)

## 验证

| 命令 | 结果 |
| --- | --- |
| `go test -p 2 ./ui/terminal/... ./sys/pty/... ./sys/shell ./examples/terminal/... ./examples/terminal-workspace/... -count=1` | 终端、PTY、shell、两个终端示例以及 M1–M3 包内回归通过。 |
| `go test -p 2 ./ui/terminal/vt -run '^(TestReplay.*\|TestVttestRecordings\|TestStateReplay.*)$' -count=1 -v` | 参考回放、vttest 录制与状态前导回放通过。 |
| `go test -race -p 2 ./ui/terminal/... ./sys/pty/... ./examples/terminal/... -count=1` | 通过。 |
| `TANGO_E2E=1 TANGO_LAUNCH_BACKGROUND=1 go test -p 2 ./examples/terminal -run '^TestAccept' -count=1 -v` | 三项 macOS 后台窗口验收通过。 |
| `GOOS=linux go vet -p 2 ./...`、`GOOS=windows go vet -p 2 ./...` | 通过。 |
| `go run ./internal/cmd/apitxt -check` | 84 份 golden 通过。 |
| `cd cmd/tan && GOWORK=off CGO_ENABLED=0 go build -mod=readonly .` | 通过，可执行文件写入本地验证目录。 |
| 改动 Go 文件的 `gofmt -l`、`git diff --check 52c2aa3d` | 均无诊断。 |

新增测试覆盖前导逐字节和所有两段切点、实时 UTF-8 与转义分片、坏前导回退、交错 resize、同 View 重连、静默与显式查询回复、裁剪和留白中的本地交互、键鼠与焦点数据、SGR 像素转换和重连期间的旧剪贴板审批。Linux 和 Windows 的验证采用交叉 vet，窗口验收在本机 macOS 执行。

### 普通路径性能

Apple M4、Go 1.27.2 darwin/arm64、`GOMAXPROCS=4`。从 `52c2aa3d` 和 `1cb1526d` 分别用 `go test -p 2 -c` 构建 `./ui/terminal/vt` 与 `./ui/terminal`。两组二进制在同机交替运行 15 轮，每轮交换先后顺序。使用 `-test.run '^$' -test.benchmem`，Cat 每轮 400 次，100 MB ASCII 每轮 5 次，其余每轮 250 次。用 `benchstat -confidence 0.95` 比较，版本为 `v0.0.0-20261117185222-4febdb082b2c`。

| 基准 | 基线中位数 | 分支中位数 | 变化 |
| --- | ---: | ---: | ---: |
| TerminalCat | 3.131 ms | 2.962 ms | −5.4% |
| TerminalM3ASCII100MB | 145.6 ms | 143.5 ms | −1.4% |
| TerminalM3Styled | 21.68 µs | 21.94 µs | +1.2% |
| TerminalM3Sync | 46.64 µs | 46.77 µs | +0.3% |
| ParserASCII | 512.2 µs | 506.6 µs | −1.1% |
| TerminalASCII | 740.2 µs | 825.1 µs | +11.5% |
| TerminalANSI | 1.107 ms | 1.172 ms | +5.9% |
| TerminalPTYReplay | 961.6 µs | 927.2 µs | −3.6% |
| ViewFrameIdle | 95.03 µs | 93.74 µs | −1.4% |
| ViewFrameOneDirtyRow | 183.5 µs | 187.4 µs | +2.1% |
| ViewFrameScroll | 197.3 µs | 192.1 µs | −2.6% |

全量比较的 `TerminalASCII` 超出 +10% 门槛（p=0.325，两个样本组的中位数置信区间为 ±26% 和 ±38%）。其余 10 项通过门槛，Cat 吞吐为 337.6 MiB/s。使用相同二进制各单跑 `TerminalASCII` 15 轮，每轮 600 次，得到 666.2 → 624.5 µs（−6.3%，p=0.037），通过门槛。全部 11 项的分配次数中位数相同。两组 ASCII 结果均保留，组合测试中的变化仍有较大波动。原始日志、复测脚本和 benchstat 输出保存在本工作树的 `.superpowers/sdd/2026-11-30-terminal-remote-source/`。

## 交付

本地分支 `feat/terminal-remote-source`，基线 `52c2aa3d`。改动包括 `ui/terminal`、VT 前导入口、`examples/terminal`、实验性 API golden、计划与本报告。

- `d29cbd4f` docs(terminal): plan remote terminal source
- `f04ae23c` feat(vt): validate replay-only fragments
- `77e7cc7f` feat(terminal): consume ordered remote updates
- `661cfca6` feat(terminal): clip remote grids and map view input
- `5b4f26fd` example(terminal): demonstrate a remote VT observer
- `6bb4b853` fix(terminal): keep remote mouse and clipboard tied to the stream
- `9ef9213a` fix(terminal): release incomplete replay on close
- `1cb1526d` perf(terminal): preserve the ordinary VT write path
