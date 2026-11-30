# Tango 终端远端数据源实施计划

**基线**　`52c2aa3d`。在 `/Users/admin/min/tango-term-remote` 的 `feat/terminal-remote-source` 上工作。计划提交后通过 Orca 送审，获批后在当前会话按 TDD 实施。每项先运行定向测试确认红灯，再实施并跑绿，随后单独提交。提交身份为 `tango <903300326@qq.com>`。

## 文件结构与公开 API

| 路径 | 内容 |
| --- | --- |
| `ui/terminal/remote.go`、`remote_test.go`、`conn.go` | 远端构造、类型化读循环、重放回退、生命周期、权威网格和本地视口通知 |
| `ui/terminal/vt/state_replay.go`、`state_replay_test.go` | 重用 V1 解码器校验仅含前导的分片，隔离带尾随数据的前导 |
| `ui/terminal/{view,paint,search,query,select,link,mouse}.go`、`remote_view_test.go` | 流替换时的视图状态、裁剪、滚动、搜索、命中和输入 |
| `examples/terminal/{main,remote,remote_test}.go` | `-remote` 内存示例与验证 |
| `api/go/ui_terminal{,_vt}.txt`、`docs/specs/terminal-remote-source.md` | API golden、远端接入说明、限制与验收 |

`ui/terminal` 和 `ui/terminal/vt` 沿用 `api/tiers.txt` 中的 experimental 层级。

```go
type RemoteConn interface {
    Conn
    ReadUpdate(dst []byte) (n int, update Update, err error)
}

type UpdateKind uint8

const (
    UpdateOutput UpdateKind = iota
    UpdateStart
    UpdateReplay
    UpdateReplayEnd
    UpdateResize
)

type Update struct {
    Kind              UpdateKind
    Cols, Rows        int
    WidthPx, HeightPx int
    Replay            bool
}

type RemoteOptions struct {
    AllowReplies  bool
    OnReplayError func(error)
}

func NewRemote(o Options, remote RemoteOptions) (*Terminal, error)

// In package vt, on a terminal constructed by NewReplayTarget.
func (t *Terminal) WriteReplay(b []byte) error
```

## 接入设计

| 方案 | 取舍 |
| --- | --- |
| 显式 `NewRemote` 与单一 `ReadUpdate` | 构造时验证 `Options.Conn`，所有更新走同一个读泵，远端配置集中，`Conn`、`Options` 以及 `New` 的签名和普通读循环可以原样保留。ohssh 能直接映射其 `AttachStart`、`ReplayChunk`、`ReplayEnd`、`Output` 和 `GridResize`。选择此方案。 |
| 在 `New` 中自动识别 `ReadUpdate`，通过 `Options` 配置 | 调用最短，但同一个 Conn 会因方法集变化而切换语义。扩展 `Options` 字段会影响使用未命名复合字面量的调用方，连接包装也容易意外丢掉该能力。 |
| 保持 `Read`，由宿主单独推送重放和尺寸 | 现有适配容易加方法，但宿主还得协调 Read 批次边界、尺寸插入顺序和锁。复用普通 VT 控制序列做流标记又会把接入元数据与 PTY 字节混在一起。 |

### 数据流与失败语义

- `NewRemote` 从 `o.Conn` 取得 `RemoteConn` 并返回构造错误供宿主处理。远端路径以 `ReadUpdate` 取数据，写入、调整本地视口和关闭继续使用同一 Conn。成功的元数据更新可返回 `n=0`。`UpdateOutput` 和 `UpdateReplay` 仅使用 `dst[:n]`，`UpdateStart` 和 `UpdateResize` 仅使用尺寸字段，`Replay` 仅用于 `UpdateStart`，像素字段为零表示未知。一次读取最多交付一项更新，可以分多次交付任意字节边界上的数据。与 `io.Reader` 一样先处理有效结果再处理终止错误，`n=0` 的零值 `Update` 与终止错误一起返回时代表无数据。无效长度、非法权威尺寸、未知类型和未开始流即发来的数据经 `OnExit` 报协议错误。用重放既有的 16 Mi 格量级限制验证尺寸，乘法前先验边界。
- `UpdateStart` 总是开启新流，以其尺寸替换当前 VT 并清除上一条流的状态。`Replay=false` 直接进入 live-only。`Replay=true` 时以相同尺寸和保留的 VT 配置构建 `vt.NewReplayTarget`，在 VT 锁下向候选目标逐批写入。使用原回调拿到解码成功或错误，`UpdateReplayEnd` 验证完整性再公布候选 VT，发布的画面不含中途解码结果。`vt.WriteReplay` 共用 `consumeReplay`，拒绝前导分片中多出的字节，防止新 VT 将尾随内容当作增量执行。普通 `vt.Write` 保持允许前导与普通输出共用一次写入。
- 格式无效、尺寸校验失败、前导缺少结束标记、流提前终止或被新建流替代时，丢弃候选并以该流的空白网格进入 live-only。按流忽略后续前导分片及结束标记，继续处理后续输出和尺寸。缺少前导结束事件却已收到输出或尺寸时，先回退再处理这一项。`OnReplayError` 每条失败的流至多一次，在读协程释放 VT 锁后同步调用，宿主可安排重新 attach 或异步关闭。永久读取结束仍按普通 `OnExit` 语义处理。宿主管理传输重连、更新 ID、顺序检查和队列，暂时断线时保持 `ReadUpdate` 可恢复，并在同一 Conn 上发出新的 `UpdateStart`。
- 权威 resize 与增量由单一读泵在 VT 锁下依次应用。保留在输出字节内发生的 VT 行为，例如 daemon 同样解析的 DECCOLM，并避免将其反向发送为本地视口变更。远端 `Start` / `Resize` 仅经原 Conn 报告本地格数和物理像素，VT 查询使用权威更新中的像素。回复默认关闭，包括 DA、DSR、颜色及其他查询，同时忽略 OSC 52 读写。`AllowReplies` 恢复已有回复路径，OSC 52 继续受 `Options` 的剪贴板策略控制。现有 `OnEvent` 保留给 live 输出，键盘、粘贴、鼠标和焦点依照当前 VT 模式经写队列发出。
- 新流替换和安装重放时用独立的流状态标识识别 VT 替换，即使两条流的 `LayoutVersion` 和行 ID 相同，也会重新关联缓存、选择、搜索匹配、滚动、鼠标拖拽、焦点模式和剪贴板请求。保留字体与主题等视图配置，将基础颜色传给新 VT。停止旧 VT 的同步输出计时器，按当前 VT 重新建立计时，确保已启动的旧回调也无法结束新 VT 的同步批次。启用复制和搜索的公开查询先同步视图的流状态。

### 视口与坐标

- 网格宽度超出时从左起裁剪，网格偏窄或行数较少时右侧或底部填充终端背景。远端高网格在实时模式默认显示底部，向上滚动可先经过活动网格中被裁掉的行，再进入历史。VT 的历史偏移仍负责已保留的历史，视图记录活动网格内额外的垂直偏移，保证滚回实时位置时没有跳行。搜索按完整逻辑行匹配，纵向定位当前匹配，横向裁剪范围之外的匹配仍计数。滚轮、翻页和滚动条共用坐标映射。
- 画面、光标和 IME、辅助功能文本、链接命中、选择以及鼠标报告使用同一可见行列范围。垂直偏移分别映射到稳定的缓冲区行 ID 和程序所需的活动区行号，像素报告以权威网格左上为原点。留白不发起选择或新鼠标报告，已捕获的拖动或释放限制在可见边界内。绘制在视口内裁剪，包括截到最后一列的宽字、双尺寸行和光标。裁剪时的损伤声明覆盖布局或偏移变化，防止既有的局部重绘/滚动复用把网格外的内容带到视口。同步输出以冻结快照的尺寸绘制，释放冻结画面时刷新坐标与绘制。

## 实施与验证

### 1. 严格前导写入

- [ ] `TestWriteReplayRejectsTrailingOutput` 先断言可信前导按单字节切割能完成，含尾随 OSC、查询或可打印字节的前导返回错误，且无事件、回复或输出执行。`TestWriteReplayAfterCompletion` 断言完成后的后续前导分片返回错误，常规 `Write` 仍接受合法增量。
- [ ] 运行 `go test ./ui/terminal/vt -run '^(TestWriteReplay.*|TestStateReplay.*)$' -count=1`。实现并跑绿后生成及校验 API golden，提交。

### 2. 远端读泵、回复与生命周期

- [ ] `TestRemoteReplayAndSplitOutput` 从权威 VT 取前导，将前导和实时字节分别测试每个切点及逐字节分片。含 CJK、部分 CSI、部分 UTF-8、OSC 转义、已恢复的模式及同步状态，并检查最终快照、光标和样式。用数据与 EOF 共返回验证最后一段仍被消费。
- [ ] `TestRemoteReplayFallback` 覆盖损坏前导、尾随字节、尺寸不符、截断、缺少 `ReplayEnd`、传输 EOF 和重放中开启下一流。断言回退初始化同尺寸、成功前无候选状态公布、失败仅通知一次、通知时可通过 `Lock` 读取 VT，尾随重放被忽略且增量从空白继续。
- [ ] `TestRemoteResizeOrdering` 比较交错输出和尺寸后的网格，覆盖横向重排、备用屏与 DECCOLM。核对并发本地 resize 的格数、像素通知和权威网格的独立性。`TestRemoteReconnectAndClose` 在同一 Conn 依次接入至少三条流，验证每条流复位、旧同步计时器不影响新流、`Close` 解开读写阻塞。`TestRemoteProtocolErrors` 验证误配的 Conn、非法尺寸、无效长度及更新顺序经正确入口报告。
- [ ] `TestRemoteRepliesAndInput` 用默认和显式允许两种配置验证 DA、DSR、OSC 颜色及 OSC 52 读写，确认本地路径回复和剪贴板策略照常。验证实时事件和输入使用 `Conn.Write`。普通 `New` 即使用实现了 `ReadUpdate` 的 Conn 也继续经 `Read`。
- [ ] 先后执行 `go test ./ui/terminal/... -run 'TestRemote|TestConn|TestSynchronizedOutput|OSC52' -count=1` 和 `go test -race ./ui/terminal/... -count=1`。实现并跑绿后生成及校验 API golden，提交。

### 3. 同一 View 的重连、裁剪和输入

- [ ] `TestRemoteViewClipAndLetterbox` 用既有无头 UI 驱动验证右侧、底部留白，以及超出视口的标准行、宽字、双尺寸行和光标被裁剪。变更布局后核对显示与 VT 尺寸，以及同步输出期间的冻结画面。
- [ ] `TestRemoteViewSelectionMouseAndSearch` 在裁剪、留白及滚入历史后核对 `CellAt`、选择文本、宽字、链接、滚动条、搜索结果和位置。检查普通和 SGR 像素鼠标报告，对留白无新报告，拖曳进留白及出界的释放能结束现有报告。验证 `View` 实际发送应用方向键、括号粘贴、鼠标和焦点报告。
- [ ] `TestRemoteViewReconnectClearsState` 保持控件 ID，通过相同布局版本和行号的连续接入检查搜索匹配、选择、缓存、拖拽和剪贴板审批失效。在重新绘制前通过公开查询检查，恢复后验证新流可用。
- [ ] 运行 `go test ./ui/terminal -run 'TestRemoteView|TestView|TestSearch|TestMouse|TestSynchronizedOutput' -count=1` 与 `go test -race ./ui/terminal/... -count=1`，通过后提交。

### 4. 内存示例与文档

- [ ] `TestRemoteDemo` 用窗口侧 Terminal 消费假 daemon 产生的前导、带模式的增量、至少一次权威 resize，验证本地视口通知、用户输入经写路径到 daemon、`Close` 唤醒挂起读取。增加 `go run ./examples/terminal -remote`，沿用一个标准终端控件。示例的第二个 VT 充当 daemon，由其在同一有序队列生成快照、尺寸和增量。
- [ ] 运行 `go test ./examples/terminal/...`，如需窗口验收使用 `TANGO_E2E=1 TANGO_LAUNCH_BACKGROUND=1` 及 Tango 自动化通道。提交示例。综合验证后在 `docs/specs/terminal-remote-source.md` 记录 API、语义、限制、提交与测试实测值，报告的相对链接留在仓库内。

### 5. 分支验收与性能

- [ ] `go test -p 2 ./ui/terminal/... ./sys/pty/... ./sys/shell ./examples/terminal/... ./examples/terminal-workspace/... -count=1` 覆盖本机普通 Conn、平台 PTY 及全部 M1–M3 自动测试。另跑 `go test -p 2 ./ui/terminal/vt -run '^(TestReplay.*|TestVttestRecordings|TestStateReplay.*)$' -count=1 -v` 核对回放命中。用 `TANGO_E2E=1 TANGO_LAUNCH_BACKGROUND=1 go test -p 2 ./examples/terminal -run '^TestAccept' -count=1 -v` 回归 M1–M3 后台验收。`go test -race -p 2 ./ui/terminal/... ./sys/pty/... ./examples/terminal/... -count=1` 核对并发。
- [ ] 在独立基线归档和分支上分别用 `go test -p 2 -c` 构建 `./ui/terminal/vt` 和 `./ui/terminal`，在同一台机器设 `GOMAXPROCS=4`，每轮反转基线与分支的先后顺序，共至少五轮。用 `-test.run '^$' -test.benchmem`，Cat 每轮 400x，`TerminalM3ASCII100MB` 5x，其余 250x。覆盖 `TerminalCat`、`TerminalM3{ASCII100MB,Styled,Sync}`、`ParserASCII`、`Terminal{ASCII,ANSI,PTYReplay}`、`ViewFrame{Idle,OneDirtyRow,Scroll}`。用 `benchstat -confidence 0.95` 报告中位数、分配及样本数，对每个普通路径耗时应用 +10% 门槛。性能测量单独运行，避开同机前台测量或并行重编译。
- [ ] 检查相对基线全部改动 Go 文件的 `gofmt -l` 和 `git diff --check 52c2aa3d`。运行 `GOOS=linux go vet ./...`、`GOOS=windows go vet ./...`、`go run ./internal/cmd/apitxt -check` 和在 `cmd/tan` 下运行 `GOWORK=off CGO_ENABLED=0 go build -mod=readonly .`。核对工作树、提交作者和实际修改范围，提交验收报告，通过 Orca 回报。
