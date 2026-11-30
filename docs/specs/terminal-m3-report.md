# Tango 终端 M3 验收报告

分支为 `feat/terminal-m3`，工作树在 `/Users/admin/min/tango-term-m3`，基线是 Tango 本地 main `6770a5ad`。所有提交的作者和提交者均为 `tango <903300326@qq.com>`。交付方式为本地分支。

| 提交 | 内容 |
| --- | --- |
| `fb00e3ec` | M3 实施计划 |
| `00b632ec` | OSC 事件、VS Code 命令行解码、目录及提示符导航 |
| `96096cbd` | 同步输出与超时提交 |
| `c2e36847` | OSC 52 写入、读取和应用授权 |
| `f7e52abb` | OSC 颜色、扩展下划线、XTVERSION 和 XTGETTCAP |
| `66206f3f` | modifyOtherKeys、Kitty 按键、无障碍和移动端辅助键 |
| `69e008bb` | 同步帧损伤与 OSC 8 命中修复，减少快照副本 |
| `1c50d76e` | 三种 TUI 回放、下划线参考和性能测量入口 |
| `28aa6a56` | 验收报告与实机交接 |
| `b4f1aae7` | 记录全仓复测结果 |
| `960b7389` | 按需分配提示符标记，增加 100 MB 纯 ASCII 基准 |
| `344053b9` | 合并行的组合字符和提示符标记存储 |
| `b1642d72` | 按环形缓冲顺序标记滚动脏行 |
| `bdb306bf` | 记录短 ASCII 与单脏行的分配归因 |
| `aa349255` | 按行数扩容，消除短 ASCII 的额外扩容 |

报告提交可用 `git log --oneline 6770a5ad..feat/terminal-m3` 查看。

## 改动范围

- `ui/terminal/vt/**` 实现序列解析、同步帧发布、剪贴板请求、颜色与下划线、键盘协商、受限能力查询、事件和提示符位置。同步模式、键盘栈、颜色、当前目录及保留提示符可从 VT 状态遍历。
- `ui/terminal/**` 实现回调透传、提示符导航、剪贴板策略、画面及按键集成、辅助键行和播报。`api/go/ui_terminal.txt` 与 `api/go/ui_terminal_vt.txt` 已同步。
- `ui/terminal/vt/internal/refgen/**` 和 `ui/terminal/vt/testdata/replay/**` 提供参考生成和逐格比对。`examples/terminal/{main.go,scroll_bench.go,bench-xterm.html}` 提供辅助键用法及测量入口。
- `docs/superpowers/plans/2026-11-30-terminal-m3.md` 和本文件记录计划与验收。

`OSC 633;E` 独立上报 `EventCommandLine`，解码 VS Code 转义并限制为 4 KiB。A/B/C/D 与 E 按流中顺序上报。孤立 D、连续 C、无退出码及备用屏事件均有测试，命令耗时由应用根据开始和结束事件计算。提示符导航使用主屏标记。VT 写路径同步调用事件回调，调用方须立即返回且避免重入。

## 验证

| 实际命令 | 结果 |
| --- | --- |
| `go mod download` 与 `go test ./ui/terminal/... ./sys/pty/... ./examples/terminal/...` | 基线通过 |
| `go test -p 2 ./ui/terminal/vt -run '^(TestM3Events\|TestM3StringCompletion\|TestPromptMarksFollowBuffer\|TestTitleSafety)$' -count=1` | 先观察事件等 API 尚缺的失败，实现后通过 |
| `go test -p 2 ./ui/terminal -run '^TestPromptNavigationAndEventForwarding$' -count=1` 与 `go test -p 2 ./ui/terminal/... -count=1` | 导航 API 实现前失败，加入后涉及包全量通过 |
| `go test -p 2 ./ui/terminal/... -run '^TestSynchronizedOutput' -count=1` | mode 2026 实现前失败，实现后通过 |
| `go test -p 2 ./ui/terminal/... -run 'OSC52\|Synchronized' -count=1` | 先用 `-run OSC52` 复现剪贴板 API 缺失，接通 VT、视图和 Conn 后通过 |
| `go test -p 2 ./ui/terminal/... ./sys/shell -run 'OSC52\|TitleSafety\|M3StringCompletion\|Link\|Paste\|Scrollback\|StyleTable\|OpenURL' -count=1` | 终端通过。`sys/shell` 此正则无测试命中，后续全包命令覆盖 `TestAllowed` 和 `TestCalls` |
| `go test -p 2 ./ui/terminal/... -run 'OSCColors\|Underline\|Termcap\|TitleSafety\|TestReplay' -count=1` | 初次分别观察缺失 API、M2 回复差异。加入预期 M3 回复的差异处理与渲染后通过 |
| `go test -p 2 ./ui/terminal/... -run 'ModifyOtherKeys\|Kitty\|ProtocolInput\|Key\|Focus\|InputFastPath\|TestReplay' -count=1` | 初次键盘 API 未定义，最终通过 |
| `go test -p 2 ./ui/terminal -run '^Test(TerminalA11yOutput\|AuxKeys)$' -count=1` | 初次缺 API，中间修正辅助键的控件 ID 取法，最终通过 |
| `go test -p 2 ./ui/terminal/... -run 'SynchronizedOutput\|M3SecurityRegression\|Snapshot' -count=1` | 先复现同步开始前损伤未通报，以及冻结画面能命中未发布的 OSC 8 链接，修复后通过 |
| `go test -p 2 ./ui/terminal/vt -run TestReplay -count=1` | 所有参考屏幕通过，包括 Neovim、lazygit、btop 和扩展下划线。整批与 7 字节分片各比对一次 |
| `go test -p 2 ./ui/terminal/... ./sys/pty/... ./sys/shell ./examples/terminal/... ./examples/terminal-workspace/...` | 首轮 VT 的原有 SGR 表仍断言旧样式，更新对扩展字段的预期后通过 |
| `go test -race -p 2 ./ui/terminal/... ./sys/pty/...` | 通过 |
| `TANGO_E2E=1 TANGO_LAUNCH_BACKGROUND=1 go test -p 2 ./examples/terminal -run '^TestAccept' -count=1 -v` | `TestAccept`、`TestAcceptResize`、`TestAcceptFullscreenReplay` 均通过，共 88.440 秒 |
| `GOOS=linux go vet -p 2 ./...` 与 `GOOS=windows go vet -p 2 ./...` | 均通过 |
| `GOOS=android GOARCH=arm64 CGO_ENABLED=0 go vet -p 2 ./ui/terminal/... ./examples/terminal` 与同参数的 `GOOS=ios` | Android 平台绑定及 purego 需要 cgo，iOS 链接需要 cgo |
| `GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC=<NDK 的 aarch64-linux-android23-clang> go vet -p 2 ./ui/terminal/... ./examples/terminal` | 通过，NDK 28.2.13676358 |
| `GOOS=ios GOARCH=arm64 CGO_ENABLED=1 CC='<Xcode clang> -target arm64-apple-ios15.0-simulator -isysroot <iPhoneSimulator27.2.sdk>' go vet -p 2 ./ui/terminal/... ./examples/terminal` | 通过。现有 iOS 平台桥有 API 可用版本的 Clang 警告 |
| `GOFLAGS=-p=2 go run ./internal/cmd/apitxt -w` 与 `GOFLAGS=-p=2 go run ./internal/cmd/apitxt -check` | 刷新后 84 个 golden 均吻合 |
| `cd cmd/tan && GOWORK=off CGO_ENABLED=0 go build -p 2 -mod=readonly -o <工作树临时目录>/tan .` | 通过 |
| `go test -p 2 ./ui/terminal/vt -run '^$' -fuzz '^FuzzParser$' -fuzztime 30s -parallel 2` 与同参数的 `FuzzTerminal` | 均通过。分别执行 223,158 和 102,692 例 |
| `go test -p 2 -timeout 5m ./...` | `examples/ui-gallery.TestGalleryTextContrast` 和 `ui.TestPerfCollLarge/InfiniteScroll` 超时。`ui/editor.TestActiveGuideFirstCallFast` 的 5 ms 断言实测 5.40 ms。终端相关包通过，M2 报告已记录 Gallery 的基线问题 |
| `GOFLAGS=-p=2 go test -timeout 5m -skip '^TestGalleryTextContrast$' ./...` | Gallery 包通过。`ui.TestPerfProLargeRenderedAndScrolled/ProList` 超时。`ui/editor.TestManyCursorsUndoMultiChar` 的 undo 实测 54.65 ms，`TestManyCursorsTyping` 在 a.txt 中实测 110.12 ms，两者上限均为 50 ms。终端相关包通过 |
| `go test -p 2 ./ui/editor -run '^TestActiveGuideFirstCallFast$' -count=3` | 分支 2 次超过 5 ms，基线归档 3 次通过。`go list -deps -test ./ui/editor` 未列终端包 |
| `git diff --check 6770a5ad...HEAD` 与分支改动中全部 Go 文件的 `gofmt -l` | 通过 |
| `npm ci --no-audit --no-fund`，`node ui/terminal/vt/internal/refgen/refgen.mjs ui/terminal/vt/testdata/replay/m3_*.ops` | 生成四组参考数据通过 |
| `npm install --prefix <临时目录> --no-save --no-audit --no-fund @xterm/xterm@6.0.0 @xterm/addon-webgl@0.19.0` 及 Node 的模块脚本语法检查与文件存在检查 | 通过，浏览器 WebGL 实测待协调者安排 |

4.5 的回归包含 `TestOSC52Protocol`、`TestOSC52Policies`、`TestOSC52ViewLifecycle`、`TestViewOSC8OpenModifier`、`TestM3SecurityRegression`、`TestTitleSafety`、`TestM3StringCompletion`、`TestNativePasteCanBeDeferredAndRewritten`、`TestPasteStripsEmbeddedTerminators`、`TestScrollbackEvicts`、`TestOSC8LifetimeAndErase` 和 `TestTerminalStyleTableFull`。sys/shell 的 `TestAllowed` 覆盖链接 scheme 规则。VT 对剪贴板回传只拼接受限目标和 base64。视图允许应用延迟确认，将剪贴板操作放在 UI 线程并绑定到请求时的挂载。

录制使用 Debian trixie arm64 容器（镜像 digest `sha256:65d15c0ac2dd6639a130a05ffaf36b9d60697ef8d07125d79aecaaa9871bc97b`）、`TERM=xterm-256color`、`C.UTF-8`、80×24 和隔离配置。Neovim 0.10.4 和 lazygit 0.50.0+ds1-1+b2 来自 Debian，btop 1.4.8+87bb161 使用发行版静态二进制。录制命令为 `PYTHONDONTWRITEBYTECODE=1 python3 /refgen/capture_m3.py /replay`。最初 apt HTTP 镜像或 TLS 握手失败，临时容器改走 HTTPS 并保留仓库签名验证后安装成功。Debian 的 btop 1.3.2 录制退出码为 1，宿主 PTY 套接 Podman 的试跑也卡在进程等待。改在容器内直接录制 btop 1.4.8，得到通过比对的快照。Neovim 录制的 Kitty 查询桥与 headless xterm.js 的协议差异见 `ui/terminal/vt/testdata/replay/DIFFERENCES.md`。Claude Code 和 Codex 输出未录制。

## 全仓异常对照复测

在 `6770a5ad` 的独立归档目录和 M3 工作树依次执行同一命令。共用参数为 `go test -p 2 -timeout 5m -count=1 -v`，下表列包及其筛选参数。测试各自独立启动，避免前序全仓用例消耗同一包的超时预算。

| 包与筛选参数 | 基线 | M3 |
| --- | --- | --- |
| `./ui -run '^TestPerfCollLarge$/^InfiniteScroll$'` | 通过，23.91 s | 通过，23.63 s |
| `./ui -run '^TestPerfProLargeRenderedAndScrolled$/^ProList$'` | 通过，33.08 s | 通过，31.94 s |
| `./ui/editor -run '^(TestActiveGuideFirstCallFast\|TestManyCursorsUndoMultiChar\|TestManyCursorsTyping)$'` | 三项通过。首次 active guide 1.93 ms，撤销 1.04 ms，a.txt 输入 2.74 ms | 三项通过。首次 active guide 3.10 ms，撤销 1.76 ms，a.txt 输入 7.01 ms |
| `./examples/ui-gallery -run '^TestGalleryTextContrast$'` | 通过，193.66 s | 通过，199.43 s |

两边六项独立复跑均通过。基线的 M2 报告已有 Gallery 全仓超时记录。当前分支在受影响包的源码与依赖图上没有差异，`go list -deps -test ./ui ./ui/editor ./examples/ui-gallery` 也未列出终端包。UI 集合与编辑器的全仓超时和耗时断言暂时仅在组合运行中出现。

## 性能验证

在协调者放行后于 Apple M4（Mac16,10、10 核、macOS arm64、Go 1.27.2）测量。首轮在一分钟负载 8.56 开始，结束为 10.14。普通 VT 输入的 B/op 增幅均为 13.16%，超过 10% 门槛。提示符改为按需存储后，三项 B/op 增幅降至 7.86%。进一步将组合字符和提示符共用行的附加存储后，增幅降至 0.34%。滚动时直接遍历环形缓冲中的脏行区间，减少热路径的逐行查找。快照的渲染行和公开只读数据复用同一份不可变单元格与样式。

对 `6770a5ad` 和本分支分别执行 `go test -p 2 -c -o <输出文件> ./ui/terminal/vt` 与 `go test -p 2 -c -o <输出文件> ./ui/terminal`。使用同一 Go 版本和 `GOMAXPROCS=4`，交替执行两组测试二进制。每组用 `-test.run '^$' -test.benchmem`，Cat 用 `-test.bench '^BenchmarkTerminalCat$' -test.benchtime 400x`，其余用 `-test.bench '^(Benchmark(Terminal(ASCII|ANSI|PTYReplay)|ViewFrame(Idle|OneDirtyRow|Scroll)))$' -test.benchtime 250x`。共五轮，比较 ns/op、B/op 和 allocs/op 的中位数，门槛为基线 +10%，Cat 同时至少 200 MB/s。内存命令为 `TANGO_M3_HEAP=1 go test -p 2 ./ui/terminal/vt -run '^TestM3ScrollbackHeap$' -count=1 -v`。

100 MB 纯 ASCII 模拟器测试对两边二进制使用同一份基准源码，五轮交替执行 `-test.run '^$' -test.bench '^BenchmarkTerminalM3ASCII100MB$' -test.benchtime 3x -test.benchmem`。每次向模拟器写入 100 MB，内容与前台示例的文本一致。基线归档仅额外复制该测试文件。同步及扩展样式单独执行 `-test.run '^$' -test.bench '^(BenchmarkTerminalM3(Sync|Styled))$' -test.benchtime 400x -test.benchmem`。

提交 `b1642d72` 的第一组复测从一分钟负载 18.38 等到 13.19 后开始，期间升至 21.24，结束为 20.14。各项中位数如下，耗时增幅超过 10% 的项目保留在表中。

| 基准 | 基线耗时 | M3 耗时 | 耗时变化 | B/op 变化 | allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: |
| Cat 样式流 | 5.037 ms | 5.057 ms | +0.41% | −6.09% | 25 → 25 |
| 普通 ASCII | 1.990 ms | 1.816 ms | −8.76% | +0.34% | 4061 → 4062 |
| ANSI | 1.324 ms | 2.400 ms | +81.34% | +0.34% | 4062 → 4063 |
| PTY 回放 | 1.555 ms | 2.235 ms | +43.71% | +0.34% | 4062 → 4063 |
| 空闲帧 | 115.29 µs | 214.65 µs | +86.18% | 0.00% | 21 → 21 |
| 单脏行 | 272.84 µs | 505.13 µs | +85.14% | −6.59% | 393 → 391 |
| 滚动帧 | 224.54 µs | 316.67 µs | +41.03% | −6.47% | 395 → 393 |
| 100 MB 纯 ASCII | 163.11 ms | 142.81 ms | −12.45% | −6.09% | 3336 → 3336 |

100 MB 纯 ASCII 的中位吞吐为 700.22 MB/s，基线为 613.08 MB/s。Cat 样式流为 207.34 MB/s，基线为 208.19 MB/s。10,000 行 × 200 列回滚的 Go 堆增量为 18.47 MB，低于 30 MB 上限。同步输出和扩展样式专项分别为 116.80 和 168.78 MB/s。

用相同二进制和次数再做五轮，开始、常规基准结束、100 MB 基准结束的一分钟负载分别为 12.12、11.41、11.13。

| 基准 | 基线耗时 | M3 耗时 | 耗时变化 |
| --- | ---: | ---: | ---: |
| Cat 样式流 | 3.936 ms | 4.230 ms | +7.45% |
| 普通 ASCII | 1.329 ms | 2.028 ms | +52.51% |
| ANSI | 1.689 ms | 1.497 ms | −11.38% |
| PTY 回放 | 1.717 ms | 1.538 ms | −10.43% |
| 空闲帧 | 173.26 µs | 108.19 µs | −37.55% |
| 单脏行 | 360.15 µs | 347.27 µs | −3.58% |
| 滚动帧 | 584.77 µs | 281.02 µs | −51.94% |
| 100 MB 纯 ASCII | 230.87 ms | 199.65 ms | −13.52% |

这组 100 MB 的 M3 中位吞吐为 500.88 MB/s，Cat 为 247.91 MB/s，回滚堆增量仍为 18.47 MB。B/op 及 allocs/op 的最大增幅仍为 0.34% 和 0.02%。同步输出及扩展样式专项分别为 159.21 和 212.01 MB/s。两组不同负载的采样结果均保留，普通短 ASCII 单独复测以核实 +10% 门槛。

普通短 ASCII 单项交替再跑五轮，参数为 `-test.run '^$' -test.bench '^BenchmarkTerminalASCII$' -test.benchtime 250x -test.benchmem`，一分钟负载从 15.00 到 13.89。中位数为 1.342 ms → 2.485 ms（+85.11%），B/op 增加 0.34%，每次多 1 次分配。用 M3 测试二进制另跑 `-test.run '^$' -test.bench '^BenchmarkTerminalASCII$' -test.benchtime 750x -test.cpuprofile ascii-cpu.prof`，用 `go tool pprof -top -nodecount=15 current-view.test ascii-cpu.prof` 查看画像。CPU 时间主要落在运行时页回收、线程等待和滚动新增行的分配。这轮短 ASCII 超过 +10% 耗时门槛，随后用每边 30 个样本复核。100 MB 数据流、内存额度和两轮采样的分配门槛均已通过。

最终代码上重新运行了涉及包全量单测、race、Linux/Windows 全仓 vet 及 API golden 检查，均通过。同机基准和独立用例复跑原始日志留在工作树的忽略目录 `.superpowers/sdd/2026-11-30-terminal-m3/`。

### 短 ASCII 与单脏行的分配归因

对 `6770a5ad` 和当前 M3 代码 `b1642d72` 使用同版 Go 编译的测试二进制，以 `GOMAXPROCS=4` 分别运行两个基准。以下 B/op 和 allocs/op 为上一轮未开启剖析的五组中位数。本节剖析只用于归因，剖析运行中的耗时不用于比较。

| 基准 | 基线 B/op | M3 B/op | 基线 allocs/op | M3 allocs/op |
| --- | ---: | ---: | ---: | ---: |
| `BenchmarkTerminalASCII` | 4,794,612 | 4,810,939 | 4,061 | 4,062 |
| `BenchmarkViewFrameOneDirtyRow` | 27,227 | 25,433 | 393 | 391 |

- 短 ASCII 多出的 1 次分配来自 `ui/terminal/vt/screen.go:141` 的 `s.ring = append(s.ring, Line{})`。用分配对象调用图逐行比较，基线为 52 次，M3 为 65 次。12 次测量加 1 次 Go 测试校准，共 13 次完整写入，环形缓冲的每次写入扩容由 4 次变为 5 次。M3 将 `Line` 从 56 字节压缩为 40 字节。Go 1.27.2 的分配取整使基线的 slice capacity 序列为 1064、1609、2340、3218、4242，M3 为 1064、1638、2252、3072、4096、5324。4096 行输入含末尾换行，需 4097 个行槽，M3 会跨过 4096 的扩容边界。
- 滚动创建的单元格来自 `ui/terminal/vt/cell.go:242` 的 `make([]Cell, cols)`，基线对应 `cell.go:193`。两个完整分配剖析各记录 53,261 次该分配。短 ASCII 的分配调用图以函数为单位聚合后，终端路径的净新增全部来自环形缓冲扩容。累计分配字节在 `ScrollUp` 增加 208 KiB，在 `NewScreen` 减少 208 KiB。基准的计时区间从 `vt.New` 之后开始，因此常规 B/op 只计到 `ScrollUp` 的增加。
- 单脏行在 `ui/terminal/vt/snapshot.go:143` 复制单元格，在第 147 行让绘制和快照共用该副本。基线 `snapshot.go:117` 曾创建第二份副本。12 次测量加校准与视图初始化的调用图显示，去掉第二份副本后，共少 174 次分配与 152.25 KiB。初次绘制设置基色会分配 `Colors`，后续同色帧走已保存的方案。默认 OSC 事件回调在这两条基准路径中没有触发，也没有创建事件分配。

两边对每个基准使用 `-test.run '^$' -test.bench '^<基准名>$' -test.benchtime 12x -test.memprofilerate 1 -test.memprofile <文件> -test.benchmem`。调用图以 `go tool pprof -alloc_objects -dot -diff_base=<基线剖析> <M3 二进制> <M3 剖析>` 和 `-alloc_space` 生成，并用 `-top` 按函数汇总、`-list` 按行核查。另以 `-test.benchtime 1200x -test.cpuprofile <文件>` 对两条路径分别采样，使用同一 `-diff_base` 方式比较 CPU。短 ASCII 的主要 CPU 差额来自运行时等待、扫描和页回收，`printASCII` 的直接采样减少 20 ms。单脏行的最大差额为运行时唤醒的 30 ms。调用图中没有与此前所见耗时增幅同量级的新增终端热点。原始剖析及差分调用图在 `/tmp/tango-m3-perf.kxLiyYNa/profiles`。

### 30 个样本的交替计时

在同一台机器依次比较 `6770a5ad` 对 `b1642d72`、`6770a5ad` 对 `aa349255`。每组按基线、M3，再按 M3、基线顺序配对。每次启动使用 `GOMAXPROCS=4`、`-test.run '^$' -test.bench '^(BenchmarkTerminalASCII|BenchmarkViewFrameOneDirtyRow)$' -test.benchtime 250x -test.count 15 -test.benchmem`，每个基准每边 30 个样本。按要求等满 20 分钟后开始，此时一分钟负载仍为 16.38。优化前组负载由 16.38 降到 14.94，优化后组为 14.94 到 15.24。

用 `GOBIN=/tmp/tango-m3-perf.kxLiyYNa/bin go install golang.org/x/perf/cmd/benchstat@latest` 安装临时工具，解析版本为 `v0.0.0-20261117185222-4febdb082b2c`。对两组分别执行 `benchstat -confidence 0.95 <基线日志> <M3 日志>`。下表为中位耗时及 benchstat 的 95% 置信区间表示。

| 比较 | 基准 | 基线 | M3 | 中位变化 | p 值 |
| --- | --- | ---: | ---: | ---: | ---: |
| 扩容优化前 | 短 ASCII | 680.24 µs ± 7% | 686.23 µs ± 4% | +0.88% | 0.343 |
| 扩容优化前 | 单脏行 | 154.85 µs ± 2% | 150.96 µs ± 1% | −2.52% | 0.012 |
| 扩容优化后 | 短 ASCII | 688.08 µs ± 2% | 647.68 µs ± 3% | −5.87% | <0.001 |
| 扩容优化后 | 单脏行 | 154.87 µs ± 4% | 153.70 µs ± 2% | −0.75% | 0.406 |

优化前短 ASCII 的耗时差异不显著，单脏行略快。早期五样本结果的 +52%/+85% 在约束采样中未重现。按行扩容修复了剖析定位到的额外分配，短 ASCII 的耗时、B/op 和 allocs/op 均达到 +10% 门槛。优化后的单脏行耗时无显著差异，分配开销更低。

| 比较 | 基准 | 基线 B/op → M3 | 基线 allocs/op → M3 |
| --- | --- | ---: | ---: |
| 扩容优化前 | 短 ASCII | 4,794,582 → 4,810,898（+0.34%） | 4,061 → 4,062 |
| 扩容优化后 | 短 ASCII | 4,794,582 → 4,688,019（−2.22%） | 4,061 → 4,061 |
| 扩容优化后 | 单脏行 | 19,083 → 17,291（−9.39%） | 212 → 210 |

单脏行每个进程首次样本的分配次数与早期单次启动测量一致。进程后续样本复用热缓存，表内为 30 个样本的中位数。短 ASCII 的环形缓冲按约 1.5 倍行数增长，容量受配置的滚动上限约束。新增 `TestScrollbackRingGrowthBudget` 在修复前观察到 5 次扩容，修复后最多 4 次。终端包全量单测与 race 通过。计时原始样本与负载记录在 `/tmp/tango-m3-perf.kxLiyYNa/timed-before` 和 `/tmp/tango-m3-perf.kxLiyYNa/timed-fixed`。

## 前台实机交接

- 用 `go run ./examples/terminal -renderer gpu` 打开终端。实机进 Claude Code 测 Shift+Enter、审批提示、流式输出和退出。启动 Neovim、lazygit、btop，操作导航、编辑或面板，调整窗口，确认退出后主屏和普通按键恢复。Windows、Linux 实机以及移动端软键盘、辅助键、读屏由协调者验收。
- 连续三轮 `go run ./examples/terminal -renderer gpu -auto -quit-after 20s`，每轮 100 键，验收按键到上屏 p95 ≤16 ms。
- 连续三轮 `go run ./examples/terminal -renderer gpu -echo -bench-scroll 100000 -quit-after 35s`，采 600 个滚动帧间隔，验收 60 fps 与 p99 ≤33 ms。
- 在工作树根目录准备同一份 100 MB 输入并启动本地 WebGL 对照页。

```sh
m3_web=$(mktemp -d)
cp examples/terminal/bench-xterm.html "$m3_web/index.html"
python3 -c 'import sys; p=open(sys.argv[1],"wb"); line=b"x"*99+b"\n"; chunk=line*10000; [p.write(chunk) for _ in range(100)]' "$m3_web/ascii.txt"
npm install --prefix "$m3_web" --no-save @xterm/xterm@6.0.0 @xterm/addon-webgl@0.19.0
python3 -m http.server 8765 --bind 127.0.0.1 --directory "$m3_web"
```

浏览器打开 `http://127.0.0.1:8765/?cols=105&rows=37`。根据 Tango 窗口实际行列改 URL，字体 13px。点击运行并确认结果含 `WebGL`。另一进程在同样的环境下运行 `go run ./examples/terminal -renderer gpu -font-size 13 -bench-cat "$m3_web/ascii.txt" -quit-after 30s`。两者各跑三轮，比较第一批字节到结束标记的时间中位数，Tango ≤ xterm.js ×1.5。浏览器使用本地 HTTP 流，Tango 使用 PTY。报告实测时记录终端行列、设备像素比例、renderer、浏览器版本和两条数据通道。
