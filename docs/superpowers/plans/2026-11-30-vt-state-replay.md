# 终端状态重放实施计划

**目标**　窗口以服务端当前尺寸新建 `vt.Terminal`，先写入状态重放流，再写入同一切点后的 PTY 原始字节。两端在后续输出和 resize 中保持等价。

**设计**　使用带版本的一次性 Tango DCS 前导流，将状态完整安装到接收终端，再把同一次 `Write` 中剩余的字节交给原有解析器。标准画面控制序列适合近似重绘，精确表达重排后的单元格、解析器中间态及同步输出的双份状态需要私有格式。整段 PTY 日志会随会话增长，还需要复现过去的 resize 和回调，因此采用有界的状态编码。

**依据**　T8 任务 `/Users/admin/min/outputs/agent-terminal-design/tasks/t8-vt-replay.md`，公共规则 `/Users/admin/min/outputs/agent-terminal-design/tasks/common-rules.md`，Agent 终端设计第 7.2 节 `/Users/admin/min/outputs/agent-terminal-design/2026-11-30-agent-terminal-design.md`。

## 文件和 API

| 路径 | 责任 |
| --- | --- |
| `ui/terminal/vt/state_replay.go` | `AppendState`、`NewReplayTarget`、DCS 分片、一次性接收门控和最终安装 |
| `ui/terminal/vt/state_replay_codec.go` | 二进制布局、读写边界、终端元数据和解析器中间态 |
| `ui/terminal/vt/state_replay_grid.go` | 主屏与备用屏、样式表、行和冻结视口的编解码 |
| `ui/terminal/vt/terminal.go` | `Write` 入口的一次性分派和接收状态字段 |
| `ui/terminal/vt/state_replay_test.go` | 等价性断言、表驱动用例、字节边界、语料和 fuzz |
| `ui/terminal/vt/state_replay_bench_test.go` | 有样式的 10,000×200 历史编码、重放基准 |
| `ui/terminal/vt/doc.go`、`api/go/ui_terminal_vt.txt` | 包协议说明与实验层 API golden |
| `docs/specs/terminal-state-replay.md` | 使用合同、协议、验证、性能及交付说明 |

```go
type StateOptions struct { MaxHistory int }
func (t *Terminal) AppendState(dst []byte, options StateOptions) ([]byte, error)
func NewReplayTarget(o Options, done func(error)) *Terminal
```

- `AppendState` 将前导流追加到 `dst`，保留其原有前缀。遇到大小上限时返回原切片长度及错误。调用方把它与 `Write`、resize 及其他终端访问串行化，并在同一临界区确定首条增量的切点。`MaxHistory` 为零时保留全部历史，正数保留最近 N 行，负数只保留活动网格。截断增加 `Evicted`、收窄偏移范围，保留滚动历史容量和已有冻结视口。
- `NewReplayTarget` 创建同尺寸的接收终端。状态和增量均使用现有 `(*Terminal).Write`。`done` 可为 nil，提供时在成功安装或拒绝前导流的 `Write` 中同步调用一次，禁止重入。调用方分开传输可信状态和 PTY 增量，只在收完可信状态后转交增量，连接中断时丢弃未完成的接收终端。编码携带源端滚动历史容量，以保持后续滚动的保留行为。

## 流格式和信任边界

- 唯一私有控制串是 `ESC P >1+z <Base64> ESC \`。`>` 为私有标记，`1` 为版本，`+` 为中间字节，`z` 为最终字节，图示中的空格仅用于分隔记号。每个非空串承载至多 48 KiB 解码数据，各自使用带填充的标准 Base64，空串结束前导流。正常 VT 的 DCS handler 会忽略这个命令，其他终端可依照 DCS 规则丢弃它。当前分片上限低于现有解析器 1 MiB 的 DCS 上限。
- 显式接收从第一字节起要求上述串连续出现。先缓冲并校验前导流，再在一次提交中安装状态。成功后立即关闭入口，同次 `Write` 的余字节交给恢复的解析器。遇到未知版本、坏帧、尺寸不符或无效记录时保留原空状态、释放缓冲并报告错误，调用方销毁接收终端。普通 `New` 及完成交接的终端都只走现有解析语义。前导流无需发查询、通知、铃声、OSC 52 或触发链接动作。
- 授权来自宿主构造及来源隔离。宿主从受信任的本机或远端守护进程接收 `AppendState` 输出，PTY 原始字节在交接之后才进入这个接收终端。原始 PTY 输出无法启用门控，嵌在解析器挂起状态中的字节继续按普通 VT 输入处理。常规 OSC 8、OSC 133、OSC 633 原有行为继续由现有 handler 处理。
- 二进制使用定义明确的字段顺序与宽度，避免直接复制 Go 对象布局。顺序为终端元数据、链接注册表、主屏、可选备用屏、可选冻结视口、解析器。整数派生长度用无符号 varint，小端定宽值用于单元格、颜色等批量字段。解码后的总量上限为 128 MiB。构造单元格切片、样式表、标记和字符串前，验证记录长度、尺寸乘积及剩余字节。逐行布局避免按声明的历史长度一次性分配大网格。完整安装前核对终止位置并拒绝多余记录。
- 屏幕块保存历史容量和长度、视口偏移、移除计数及样式表，然后按从最旧保留历史到最后一行的顺序编码网格。每行保存软换行和 `RowSize`，省略行尾默认空白格。相邻同样式、同宽度单元格按游程存储，rune 用 varint，并另存组合 rune 和提示符列。所有网格合计最多 16,777,216 格，约束空白压缩后的展开分配。保留样式表顺序、`backoff`、`refused`、`evicted`，以保留满表压缩和拒绝新样式的行为。保留 OSC 8 ID 原值、全部有效映射及分配游标，过期 ID 继续解析为空。复用 VT 原有颜色、行、cursor 和链接结构来安装经校验的字段。
- 服务端的 `Parser` 直接序列化继续解析所用的状态，包括尚未提交的 OSC/DCS 内容及 `afterString`。不保留已执行的原始前缀，避免重复执行 CSI 中的 C0 控制字符。恢复时重绑定接收端的 handler。前导流识别在终端入口完成，避免在 `Parser.step` 内替换正在执行的解析器或在每个输入字节上增加分支。

## 等价性及可见的例外

`assertStateEqual(t *testing.T, want, got *Terminal)` 逐项比较下表，叶级报错带字段、屏幕、行和列。比较使用解码外的现有终端字段和读 API，避免只比较重新编码后的表示。

| 类别 | 参与比较的字段 |
| --- | --- |
| 两个屏幕和历史 | 主屏、备用屏是否存在、活动屏、尺寸、历史行数及容量、`Evicted` 和 `ViewOffset`。每行 `Wrapped`、`Size`、提示符列。每格 `Rune`、`Width`、组合 rune 顺序及 `Style` 全值，含前景、背景、属性、扩展下划线种类、下划线颜色与 `LinkID`。比较两屏各自的完整样式字典及影响未来压缩的计数 |
| 光标和画笔 | `cx`、`cy`、`pending`、形状、可见性、当前 `pen`。活动及非活动屏各自的实时和 DECSC 保存状态，包括位置、待换行、画笔、字符集、自动换行、原点，以及两屏 SCO 位置。`altSaved` 有效时比较 1049 单独保存点。比较 `joinable` 和活动的 `graphemeState`，覆盖续写组合字符、旗帜、字形选择符或 ZWJ |
| 模式和寻址 | 整个 `Modes`。`insertMode`、`newlineMode`、`allowColumns`、`keepColumns`、`columnMode`、`reverseWrap`、DEC 私有模式保存表。边距上下左右、水平边距启用、原点模式，G0–G3 指派、GL/GR 调用和单移状态，及全部自定义制表位 |
| 输入扩展 | `Modes` 中的鼠标跟踪及编码、焦点、括号粘贴、alternate scroll、modifyOtherKeys 等，以及主屏和备用屏各自有效的 Kitty flags、栈深度和在栈值。未来 pop 时对照结果 |
| OSC | 4/10/11/12 覆盖色、标题、OSC 7 或 633 工作目录、提示符绝对位置，以及 OSC 8 的有效 `id → (params, URL)`、活动 ID、分配游标、命中与过期行为。后续日志比较目录/提示符等正常事件 |
| 解析器 | `state`、`afterString`、挂起 UTF-8 的有效字节，及有意义的 `params.k/n/v/skip`、中间字节、私有标记、DCS final、`tooLong`、缓冲区有效字节。忽略 ground 的残留字段和数组未使用部分 |
| 同步输出 | 比较 `Modes.SyncOutput`、实时双屏及冻结 `Snapshot`。冻结视口保留冻结时的几何、行 ID、光标、模式、标题、颜色、历史及偏移、单元格与实际样式。重放时 `Snapshot()` 首次仍返回冻结画面，实时网格继续消费后续 PTY 字节，`?2026l` 或宿主调用 `EndSynchronizedOutput` 后发布实时网格。包含批次内 resize、滚动和屏幕切换 |

已消费的脏行及滚动通知、代数和缓存是本终端实例内的记账状态。接收方在安装后报告一次全量重绘，冻结时通过 `syncDirty` 报告。编码保留 `Evicted` 和视口偏移，允许接收宿主随后独立调整视口。快照索引和行版本可从恢复的行重建。`Reply`、`OnEvent`、`Clipboard`、基础主题色和窗口像素尺寸属于宿主，续写查询的对照用例在两端设置相同的主题和像素尺寸。比较时忽略无效的 1049 保存槽、失效的画笔缓存、已弹出的 Kitty 槽和数据结构的容量与环形起点。

安装复用接收端最初的主屏对象以保留已取得的 `Screen` 指针，同时修正 `StyleTable.screen` 的归属。按活动屏标志重连 `t.s`，保留接收端回调和宿主设置，清空快照缓存并重建冻结视口索引。写入状态帧时保持源端只读。

## 任务 1　接入一次性 DCS 和状态编码

涉及 `state_replay.go`、`state_replay_codec.go`、`state_replay_grid.go`、`state_replay_test.go`、`terminal.go`、`doc.go` 和 VT API golden。

- [ ] 增加表驱动 `TestStateReplayRoundTrip`。覆盖默认终端、历史环头跨界和不同历史容量、主备屏及三种保存光标、原点和两轴边距、列模式保存与恢复、四个字符集、制表位、所有输入模式和两屏 Kitty push/pop、三类 DEC 行属性、带宽度变化的组合簇、各类 SGR、OSC 4/7/8/10/11/12、历史提示标记、链接淘汰和样式表满载。每例核对源端编码前后等价、`dst` 已有前缀不受影响、重放后等价以及用于揭露隐藏状态的继续输入后等价。
- [ ] 增加 `TestStateReplayAuthorization` 和 `TestStateReplayInvalidFrames`。对照携带普通提示符、有效 OSC 8 链接和剪贴板回调的终端，证明完整私有流无法替换普通终端或重放完毕终端的状态。验证已存在主屏指针、成功回调、零历史事件、同次 `Write` 上的增量；验证错尺寸、版本、非法 Base64、越界索引、过大长度、未完成帧及结束后的多余二进制字段，以及错误后可观察的原始空状态。独立对照前导流与同样种类的未知 DCS 对普通解析器的影响。
- [ ] 运行 `go test ./ui/terminal/vt -run '^(TestStateReplayRoundTrip|TestStateReplayAuthorization|TestStateReplayInvalidFrames)$' -count=1`，确认 API 不存在的红灯。按文件职责实现元数据、屏幕、帧及安装。实现接口后按用例分次验证失败原因与修复。新增文档及 `go run ./internal/cmd/apitxt -w`，检查 golden diff 仅有重放方法、构造器及选项类型。
- [ ] 复跑上述筛选与 `go test ./ui/terminal/... -count=1`，通过后提交 `feat(vt): encode and restore terminal state`。

## 任务 2　恢复解析器中间态与同步输出

涉及 `state_replay_codec.go`、`state_replay_grid.go`、`state_replay.go`、`state_replay_test.go` 和 `doc.go`。

- [ ] 增加 `TestStateReplayEveryByteBoundary`，对 UTF-8（含非法后续字节及未完成组合簇）、CSI（含 C0 和溢出参数）、ESC 中间字节、OSC BEL/ST、DCS ST、待确认 ST 后改为新 ESC、CAN/SUB、被忽略和超长的字符串测试恢复。短序列逐字节切分，超过 1 MiB 的序列覆盖临界点以及终止/重新同步附近，避免二次方工作量。重放帧也逐字节分片检查一次。比较切点的 parser 状态、续写后的全状态和切点之后的回调或查询回复。增加 `TestStateReplaySynchronizedOutput`，冻结后继续输出及 resize 后分别重放，前后对照冻结和实时画面，断言接收方在 `?2026l` 到达时正确发布。
- [ ] 运行 `go test ./ui/terminal/vt -run '^TestStateReplay(EveryByteBoundary|SynchronizedOutput)$' -count=1`，确认缺少 parser 与冻结画面还原的红灯。实现活动状态的完整保存、冻结快照编解码和 `Write` 的余字节转交。校验保存点与缓存字段的有效条件，保留解析器对字符串溢出的原有处理。
- [ ] 复跑上述筛选和 `go test ./ui/terminal/... -count=1`，通过后提交 `feat(vt): resume partial input and synchronized output`。

## 任务 3　全语料、模糊测试和基准

涉及 `state_replay_test.go`、`state_replay_bench_test.go`，以及测量或回归定位要求的编解码文件。

- [ ] 增加 `TestStateReplayRecordings`。复用 `readSteps` 和 `readSize` 动态枚举 `testdata/replay` 的全部 `.vt` 和 `.ops`，记录种子及切点。每个语料至少选八个可复现的随机字节切点，覆盖写入内部和 resize 边界。在源和恢复端执行相同的剩余操作，比较重放当下和完整续写状态及切点后的回复。保留原录制测试的参考对照。
- [ ] 增加 `FuzzStateReplay`，以 OSC/CSI/DCS 的部分序列、非法 UTF-8、软换行、宽单元格、同步输出、备用屏为种子，变异 PTY 字节、切点、帧分片方式和 resize 时序。测试限定网格与历史以控制 fuzz 成本。在重放前后各安排 resize，比较接收即时状态及续写状态。另加 `FuzzStateReplayFrames`，变异 DCS 前导流，检查畸形输入不会 panic、半安装或发出历史事件。
- [ ] 运行 `go test ./ui/terminal/vt -run '^(TestStateReplay.*|TestReplay.*|TestVttestRecordings)$' -count=1`，并分别用 `go test ./ui/terminal/vt -run '^$' -fuzz '^FuzzStateReplay$' -fuzztime 1m -parallel 2` 及同参数的 `FuzzStateReplayFrames`。补跑 `FuzzParser`、`FuzzTerminal` 各 30 秒。保留复现语料并用最小失败输入做红绿验证。
- [ ] 实现 `BenchmarkStateReplayEncode` 和 `BenchmarkStateReplayWrite`。固定 200 列、全量 10,000 行历史、混合默认/索引/RGB 与下划线样式，填满每行并断言历史数量。稳态编码复用调用方输出切片，另测冷分配。重放每次安装到新的接收端，构造在计时外，独立检查成功。命令为 `go test ./ui/terminal/vt -run '^$' -bench '^BenchmarkStateReplay' -benchmem -count=5`。报告 `ns/op`、`wire-B/op`、分配量及 M4 上编码 ≤ 50 ms、重放 ≤ 100 ms 的结果，超标时说明热点和可行优化。
- [ ] 用同一 Go 版本在临时基线归档 `4b2dbf54` 与本分支分别执行 `go test -p 2 -c`，构建 `./ui/terminal/vt`、`./ui/terminal` 测试二进制。以 `GOMAXPROCS=4`、`-test.run '^$' -test.benchmem` 交替各五组，Cat 用 `-test.bench '^BenchmarkTerminalCat$' -test.benchtime 400x`，M2/M3 ASCII、ANSI、PTYReplay、ViewFrame 及 M3 Sync/Styled 用 `-test.benchtime 250x`。`BenchmarkTerminalM3ASCII100MB` 用固定 `-test.benchtime 5x` 单独交替，控制总数据量。`benchstat -confidence 0.95` 比较耗时及分配数据，耗时门槛为基线 +10%。若超过，空闲时重复同机交替并定位调用路径的变化。记录命令、Go/benchstat 版本、轮数和数据。
- [ ] 测试与基准步骤通过后提交 `test(vt): cover replay recordings and benchmark restoration`，并按问题拆出必要修复提交。

## 任务 4　验收和报告

- [ ] 跑 `go test -p 2 ./ui/terminal/... ./sys/pty/... ./sys/shell ./examples/terminal/... ./examples/terminal-workspace/...` 和 `go test -race -p 2 ./ui/terminal/... ./sys/pty/...`。定向覆盖 `TestReplay.*|TestVttestRecordings|SynchronizedOutput|OSC52|Link|TitleSafety|M3StringCompletion|ModifyOtherKeys|Kitty|OSCColors|Underline|Termcap|Snapshot|Prompt`。如运行桌面验收，使用 `TANGO_E2E=1 TANGO_LAUNCH_BACKGROUND=1 go test -p 2 ./examples/terminal -run '^TestAccept' -count=1 -v`。
- [ ] 对全部改动 Go 文件运行 `gofmt -l`，包括带构建标签的文件，输出应为空。运行 `git diff --check`、`GOOS=linux go vet ./...`、`GOOS=windows go vet ./...`、`go run ./internal/cmd/apitxt -check`、`(cd cmd/tan && GOWORK=off CGO_ENABLED=0 go build -mod=readonly .)`。若 Go 工作区自动改写校验和，确认来源后从交付 diff 去掉该次无关改动。
- [ ] 新建 `docs/specs/terminal-state-replay.md`。列 API 和调用顺序、信任边界与私有 DCS、字段等价性及例外、同步输出案例、基准实测、分支及实现提交、改动范围、验证命令与结果、以及推迟项。仓库外路径使用代码格式。应用、守护进程和传输集成属于后续工作。
- [ ] 在 `site` 下运行 `node tools/checklinks.mjs` 并保留退出码与输出，`^docs/` 开头的失效链接为 0。基线未生成站点资产时有 541 条 `site/` 诊断，按需要使用独立 worktree 生成资产或记录基线。报告检查通过后提交 `docs(vt): report terminal state replay verification`。交接时列完整提交及报告路径。

## 工作树和评审

评审补充的验收项是三类 10,000×200 历史的线上体积（满行样式文本、稀疏 shell、空行）、稀疏 shell 相比 7 字节固定单元格方案至少缩小 5 倍、截断历史的等价性例外，以及拒绝高版本后宿主以空终端接续 PTY 增量。用 `TestStateReplayCompressesSparseRows`、`TestStateReplayHistoryLimit`、`TestStateReplayInvalidFrames/higher_version` 和性能报告验收。

在 `/Users/admin/min/tango-vt-replay` 的 `feat/vt-state-replay` 上工作，基线 `4b2dbf54`。提交作者及提交者均为 `tango <903300326@qq.com>`，提交范围限该分支，不合并 main、不推送。逐任务先证实失败再实现，关键节点使用 `agent-progress note`。计划提交后按 T8 指定的 Orca `ask` 送审并结束本轮，收到通过回复后自行实施。
