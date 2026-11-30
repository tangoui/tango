# 终端状态重放

Tango 终端可将当前状态编码成一段前导流。接收端使用相同的列数和行数创建终端，将前导流及同一切点后的 PTY 字节依次交给现有的 `Write`。应用可以用它在窗口接入或重连时恢复状态。

## API

```go
type StateOptions struct {
	MaxHistory int
}

func (t *Terminal) AppendState(dst []byte, options StateOptions) ([]byte, error)
func NewReplayTarget(o Options, done func(error)) *Terminal
```

源端在持有终端访问锁时调用 `AppendState`，并用同一临界区确定后续 PTY 字节的起点。编码保留 dst 中已有的前缀，返回错误时保留其原始长度。接收端通过 `Write` 写入可信前导流，支持任意分片和前导流与后续输出共用一次 `Write`。done 可省略，提供时在安装成功或拒绝时同步调用一次，回调禁止重入终端。断线前没有收全前导流时，宿主应丢弃本次接收终端。

`MaxHistory` 为零时保留全部历史，正数保留最近 N 行，负数省略全部历史。历史容量沿用源端。以 10,000 行历史的远端会话为例，`MaxHistory`: 1000 会在接收端留下最近 1,000 行，`Evicted` 增加 9,000，视口偏移至多为 1,000。保留行的绝对行 ID 和提示符列不变。当前同步输出批次的冻结视口独立存储，即使冻结时显示了此上限之外的历史，也照常显示到批次结束。

## 私有控制串与版本

V1 使用一条私有控制串 DCS >1+z <Base64> ST。空格用于分隔记号，实际序列为 ESC、P、>1+z、负载、ESC 和反斜杠。每个非空帧携带至多 48 KiB 的二进制数据，使用带填充的标准 Base64。空帧提交整段前导流。记录顺序为终端元数据、链接表、主屏、可选备用屏、可选冻结视口和解析器。总负载上限为 128 MiB，实时双屏、历史和冻结视口合计上限为 16,777,216 格。

逐行省略行尾默认空白格。相邻同样式、同宽度的格子共用一次样式索引和宽度，rune 以 varint 存储。样式化空白、写入的空格、宽字符尾格和组合 rune 各自保留。压缩只用 Go 标准库。

宿主从可信守护进程通道取得前导流，收到完整前导流后再转交 PTY 原始输出。只有 `NewReplayTarget` 从首字节开始接受这条私有控制串。普通终端及已完成重放的终端按未知 DCS 处理。状态整体校验后一次性安装，安装过程无回复、通知、铃声及剪贴板回调。未知版本、尺寸不匹配或格式无效时，接收端报告错误且保留安装前的状态。

相同协议版本跨 Tango 版本沿用同一记录格式。不兼容格式使用新版本。旧接收端收到更高版本时会拒绝，宿主可丢弃该前导流，以一个同尺寸的空白终端清屏并只转交切点后的 PTY 增量。协商双方支持的版本和恢复全量画面的策略由传输层决定。

## 一致性

等价断言比较终端字段和正常读取结果。录制续写用例同时对照切点后的终端回复。

| 类别 | 一致的状态 |
| --- | --- |
| 网格和历史 | 主、备用屏及活动屏身份。保留行的单元格字符与宽度、组合 rune、实际样式与样式表、软换行、双宽/双高行属性、提示符坐标、视口偏移、历史容量、长度与 `Evicted` |
| 光标及字符处理 | 当前与非活动屏光标、待换行、当前画笔、DECSC 和 SCO 两屏保存位置、1049 单独保存点、样式和可见性、正在拼接的字形簇、制表位、G0–G3 指派、GL/GR 和单移 |
| 模式 | DEC/ANSI 模式及已保存的 DEC 模式、滚动范围和左右边距、原点、鼠标追踪与编码、焦点、括号粘贴、alternate scroll、modifyOtherKeys 和两屏 Kitty 键盘栈 |
| OSC | 4/10/11/12 覆盖色、标题、工作目录、OSC 8 正在使用的 ID 和有效映射、已过期链接的空结果 |
| 续写 | 解析器状态、有效 CSI/DCS 参数与中间字节、UTF-8 尾部、未结束的 OSC/DCS 负载，以及已读 ESC 待确认字符串终止的状态 |
| 同步输出 | mode 2026 的实时状态与已发布的冻结 `Snapshot`。即使批次中发生 resize 或切换屏幕，接收端仍展示冻结时的画面。后续 ?2026l 或 `EndSynchronizedOutput` 发布实时状态 |

接收端会请求一次全量重绘。脏行与滚动通知、缓存和本地代数由接收端重新记账。窗口像素尺寸、基础主题色与宿主回调由接收端提供。未启用的保存槽或已弹出的栈项没有续写作用。启用 `MaxHistory` 时，省略行及其提示符、偏移截断、增加的 `Evicted` 和依赖这段历史的未来重排属于截断例外。

## 性能

Apple M4，Go 1.27.2 darwin/arm64，GOMAXPROCS=4。每种用例有 200 列、10,000 行保留历史及 30 行活动区，表中为五轮中位数。满行内容每行 200 个 ASCII 字符，包含三段不同前景色、扩展下划线及下划线色。稀疏 shell 每行 36 个字符，带一段有色提示符。空历史用 CRLF 产生 10,000 条已保留空行。

| 历史内容 | 线上字节 | 编码复用 / 冷分配 | 编码分配量和次数，复用 / 冷分配 | 重放耗时 | 重放分配量和次数 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 满行样式文本 | 2,875,864 | 7.02 / 7.29 ms | 10,670,362 B、36 次 / 24,484,612 B、51 次 | 9.17 ms | 29,921,714 B、10,053 次 |
| 稀疏 shell | 629,056 | 2.62 / 2.77 ms | 2,544,836 B、30 次 / 5,536,513 B、39 次 | 3.36 ms | 20,222,337 B、10,046 次 |
| 空历史 | 67,348 | 1.43 / 1.61 ms | 211,791 B、21 次 / 285,440 B、23 次 | 2.04 ms | 18,559,337 B、10,041 次 |

以 10,030 × 200 × 7 字节再做 Base64 的 18,722,668 字节作为固定单元格基准，满行样式文本缩小约 6.5 倍，稀疏 shell 历史缩小约 29.8 倍，空历史缩小约 278 倍。三组编码 ≤ 50 ms、重放 ≤ 100 ms。

现有基准从 `4b2dbf54` 归档和任务分支分别用 `go test -p 2 -c` 构建 VT 与视图测试二进制。在同一 M4 上用 `GOMAXPROCS=4` 和 `-test.run '^$' -test.benchmem` 交替运行五轮，每轮反转先后顺序。Cat 用 400x，100 MB ASCII 用 5x，其余用 250x。benchstat 版本为 `v0.0.0-20261117185222-4febdb082b2c`，使用 `-confidence 0.95`。五个样本不足以估计中位数的 95% 置信区间，按任务规定的中位耗时门槛判断。

| 已有基准 | 基线 → 分支中位数 | 变化 |
| --- | ---: | ---: |
| TerminalCat | 2.711 → 2.692 ms | −0.7% |
| TerminalM3ASCII100MB | 121.2 → 126.2 ms | +4.2% |
| TerminalM3Styled | 20.73 → 20.96 μs | +1.1% |
| TerminalM3Sync | 43.73 → 43.95 μs | +0.5% |
| ParserASCII | 477.0 → 481.3 μs | +0.9% |
| TerminalASCII | 647.2 → 663.9 μs | +2.6% |
| TerminalANSI | 920.2 → 958.9 μs | +4.2% |
| TerminalPTYReplay | 788.4 → 827.0 μs | +4.9% |
| ViewFrameIdle | 90.54 → 91.09 μs | +0.6% |
| ViewFrameOneDirtyRow | 173.7 → 173.8 μs | +0.1% |
| ViewFrameScroll | 176.9 → 178.0 μs | +0.6% |

各项通过 +10% 门槛，各基准分配次数的中位数一致。

## 验证

| 命令 | 结果 |
| --- | --- |
| `go test ./ui/terminal/... -count=1` | 通过 |
| `go test ./ui/terminal/vt -run '^(TestStateReplay.*\|TestReplay.*\|TestVttestRecordings)$' -count=1` | 通过。29 份录制各验证两个端点和八个可复现的随机切点 |
| `go test -p 2 ./ui/terminal/... -run 'TestReplay.*\|TestVttestRecordings\|SynchronizedOutput\|OSC52\|Link\|TitleSafety\|M3StringCompletion\|ModifyOtherKeys\|Kitty\|OSCColors\|Underline\|Termcap\|Snapshot\|Prompt' -count=1` | M2/M3 定向测试通过 |
| `go test -p 2 ./ui/terminal/... ./sys/pty/... ./sys/shell ./examples/terminal/... ./examples/terminal-workspace/...` | 通过 |
| `go test -race -p 2 ./ui/terminal/... ./sys/pty/...` | 通过 |
| `go test ./ui/terminal/vt -run '^$' -fuzz '^FuzzStateReplay$' -fuzztime 1m -parallel 2` | 通过，386,579 例 |
| `go test ./ui/terminal/vt -run '^$' -fuzz '^FuzzStateReplayFrames$' -fuzztime 1m -parallel 2` | 通过，1,517,724 例 |
| `go test ./ui/terminal/vt -run '^$' -fuzz '^FuzzParser$' -fuzztime 30s -parallel 2` | 通过，237,733 例 |
| `go test ./ui/terminal/vt -run '^$' -fuzz '^FuzzTerminal$' -fuzztime 30s -parallel 2` | 通过，296,600 例 |
| `go test -p 2 -c` 构建 VT 与视图基线和分支二进制，`benchstat -confidence 0.95 hot-base.log hot-head.log` | 交替性能测试通过 |
| `GOMAXPROCS=4 vt-head.test -test.run='^$' -test.bench='^BenchmarkStateReplay' -test.benchmem -test.count=5` | 三种历史的重放基准通过 |
| `gofmt -l` 检查全部改动的 Go 文件，`git diff --check 4b2dbf54` | 均无输出 |
| `GOOS=linux go vet ./...`、`GOOS=windows go vet ./...` | 均通过 |
| `go run ./internal/cmd/apitxt -w`、`go run ./internal/cmd/apitxt -check` | 更新 VT golden，84 份 golden 全部通过 |
| `cd cmd/tan && GOWORK=off CGO_ENABLED=0 go build -mod=readonly .` | 通过 |
| `cd site && node tools/checklinks.mjs` | `^docs/` 诊断为 0。未生成站点资产时退出 1，报告 541 条 `site/` 诊断，与基线一致 |

## 交付

分支 `feat/vt-state-replay`，基线 `4b2dbf54`。实现提交如下，报告随同分支提交。

- 6db1349c docs(vt): plan terminal state replay
- 8b15d12a feat(vt): encode and restore terminal state
- 233940af feat(vt): resume partial input and synchronized output
- 559328b7 test(vt): cover replay recordings and benchmark restoration

改动覆盖 ui/terminal/vt 中的重放编解码、普通 `Write` 入口、包文档、回归和模糊测试与基准，以及 API golden、计划和本报告。客户端、守护进程、SSH 传输接入与版本协商属于后续工作。
