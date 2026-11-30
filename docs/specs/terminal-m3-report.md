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

## 性能验证

按任务要求，同机基准要等协调者单独放行。已准备 `BenchmarkTerminalM3Sync`、`BenchmarkTerminalM3Styled`、`TestM3ScrollbackHeap` 及基线交替的参数。快照的渲染行和只读公开数据复用同一份不可变单元格与样式，保留基线的按行复用路径。此处暂未填入测量值。

对 `6770a5ad` 和本分支分别执行 `go test -p 2 -c -o <输出文件> ./ui/terminal/vt` 与 `go test -p 2 -c -o <输出文件> ./ui/terminal`。使用同一 Go 版本和 `GOMAXPROCS=4`，交替执行两组测试二进制。每组用 `-test.run '^$' -test.benchmem`，Cat 用 `-test.bench '^BenchmarkTerminalCat$' -test.benchtime 400x`，其余用 `-test.bench '^(Benchmark(Terminal(ASCII|ANSI|PTYReplay)|ViewFrame(Idle|OneDirtyRow|Scroll)))$' -test.benchtime 250x`。共五轮，比较 ns/op、B/op 和 allocs/op 的中位数，门槛为基线 +10%，Cat 同时至少 200 MB/s。内存命令为 `TANGO_M3_HEAP=1 go test -p 2 ./ui/terminal/vt -run '^TestM3ScrollbackHeap$' -count=1 -v`。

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
