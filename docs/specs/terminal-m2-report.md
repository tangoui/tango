# Tango 终端 M2 验收报告

分支为 `feat/terminal-m2`，基于本地 `main` 的 `166d18ac`。工作树位于 `/Users/admin/min/tango-term-m2`。

## 交付范围

`ui/terminal/vt` 保存主屏、备用屏、回滚、保存光标、滚动区域、制表位、字符集、输入模式和链接状态。改变列宽时主屏重排，备用屏保留固定网格。快照在原屏幕身份或坐标失效时更新布局版本，视图据此重算现有搜索查询和选区坐标。终端输入通道处理应用键盘、鼠标、焦点、备用屏滚轮和括号粘贴。视图绘制 DEC 线框、块字符和双高行，通过应用回调打开 OSC 8 链接。 `sys/pty` 增加子进程信号接口。终端及 PTY 的 API golden 已同步。

实际路径范围为 `ui/terminal/**`、`sys/pty/**`、公共 UI 的 `ui/{context,input_hook,input_hook_test,runner}.go`、三个 API golden、`examples/terminal/e2e_test.go`、实施计划和本报告。

| 提交 | 内容 |
| --- | --- |
| `75e512d4` | 提交计划供 Orca 审查 |
| `3f4521ac` | 双屏、光标保存与快照 |
| `63809b4f` | 上下及左右边距、区域滚动、插删 |
| `5d2f547b` | DEC/ANSI 模式、应用小键盘、字符集、制表位和绘制 |
| `4ddbace5` | 流式字形簇与 Unicode 15.1 数据 |
| `819793c1` | 主屏重排及搜索坐标 |
| `bbe6feda` | 鼠标、焦点和备用屏滚轮 |
| `3a2a5b8f` | 设备回复、OSC 8 链接和 PTY Signal |
| `cc30da56` | 七种程序的参考回放、后台 Vim 测试及重排回归 |
| `fcebcc38` | 50 页原生 xterm 参考和解析热路径 |
| `9b1a6920` | 实验性 `Context.TerminalFocus`，修复卸载、共享终端和窗口复焦的上报 |

报告提交可在 `git log --oneline 166d18ac..HEAD` 查到。作者与提交者使用 `tango <903300326@qq.com>`。

## vttest

Linux vttest 版本为 `2.7+20221229-1`，参考为 XTerm 379。容器内的 Xvfb 接收脚本键鼠事件，xterm 原生 Media Copy 输出参考页。Tango 以 7 字节分块回放对应 PTY 字节，并比较每页行数和每一列的文字。DEC 双宽与双高形状另由 `TestDoubleSizedRows` 与 `TestViewDoubleHeightClips` 核对，鼠标报告字节由 `TestMouseModeFormatMatrix`、`TestMouseRangeAndArbitration` 和视图路由测试核对。滚动和平移的逐帧动画仍需实机验证。

| 菜单路径 | 页数 | 结果 |
| --- | ---: | --- |
| 1 光标移动 | 6 | 参考页全部匹配 |
| 2 屏幕特性 | 15 | 参考页全部匹配，含 80/132 列和滚动区域 |
| 3 → 8 VT100 字符集 | 1 | 参考页匹配，SI/SO 与 G0–G3 另有定向用例 |
| 4 双宽与双高 | 6 | 参考页全部匹配 |
| 8 VT102 插删 | 14 | 参考页全部匹配 |
| 11 → 8 → 5 → 3/4/6/7 鼠标 tracking | 4 | X10、normal、any-event 和 button-event 参考页匹配 |
| 11 → 8 → 5 → 1 循环坐标格式，进入 4 | 4 | UTF-8、SGR、urxvt 和 SGR-pixel 参考页匹配 |

冻结资产在 `ui/terminal/vt/testdata/vttest`，运行 `go test -p 4 ./ui/terminal/vt -run '^TestVttestRecordings$' -v` 可复验。参考图及生成过程日志在本工作树的忽略目录 `.superpowers/sdd/2026-11-30-terminal-m2/tango-vttest`。VT52、DEC Locator 和 1001 highlight tracking 属于 vttest 的其他菜单。原生参考用于 132 列、DEC 字符集和双高等无头参考存在差异的页面。

## 实际程序与后台验收

Podman 临时容器使用 2 核及 2 GiB 内存。基础镜像 Debian bookworm-slim 的 digest 为 `sha256:311f7a192fd9a92b165a86b32fa3aae9005b11849bfb1db2d4fd784559ee464f`。本机 Podman 只能同时启动一台 VM。录制借用现有 VM 的受限容器，验证后移除容器和本任务创建的停机 VM，既有服务持续运行。

运行环境使用 `C.UTF-8`、`TERM=xterm-256color`、初始 80×24 和私有 PTY。捕获保留用户输入、应用输出、尺寸事件与检查点。无头 `@xterm/headless@6.0.0` 与 `@xterm/addon-unicode-graphemes@0.4.0` 独立生成黄金快照，比较字符、宽度、样式、软换行、光标及回复。每个录制按原写入块和 7 字节块各验一次。生成命令见 `ui/terminal/vt/internal/refgen/README.md`。

| 程序及 Debian 包版本 | 检查内容 | 结果 |
| --- | --- | --- |
| Vim `2:9.0.1378-2+deb12u2` | 打开、编辑并撤销、调宽度、退出 | 逐格通过 |
| htop `3.2.2-2` | 打开、改变排序、刷新、退出 | 逐格通过 |
| tmux `3.3a-3` | 独立 socket、分屏、调宽度、detach | 逐格通过 |
| less `590-2.1~deb12u2` | 打开、翻页、搜索、退出 | 逐格通过 |
| man-db `2.11.2-2` | 打开测试手册、翻页、退出 | 逐格通过 |
| nano `7.2-1+deb12u1` | 打开、编辑、报告位置、退出 | 逐格通过 |
| procps top `2:4.0.2-3` | 打开、切换 CPU 显示、刷新、退出 | 逐格通过 |

macOS 后台 Tango 自动化通过 shell 操作、滚动、粘贴、复制、退出、窗口 resize，以及实跑 Vim 的备用屏进入、编辑和主屏恢复。

## 性能

Apple M4、Go 1.27.2。用同一套输入和基线提交交替复测，编译后的测试二进制以 `GOMAXPROCS=2` 执行，每轮检查一分钟 load average，超过 30 时等待。每组中位耗时、B/op 和 allocs/op 的允许增长为 10%。Cat 还要求 ≥200 MB/s，且吞吐至少为基线的 90%。

| 场景 | 基线中位时间 | M2 中位时间 | M2 分配变化 |
| --- | ---: | ---: | --- |
| VT ASCII | 1.399 ms | 1.470 ms | +1 B/op，allocs/op 持平 |
| VT ANSI | 2.596 ms | 1.389 ms | +27 B/op，allocs/op 持平 |
| VT PTY replay | 1.870 ms | 1.407 ms | +28 B/op，allocs/op 持平 |
| Idle frame | 128.2 µs | 91.3 µs | +32 B/op，allocs/op 持平 |
| 单脏行 | 300.4 µs | 216.9 µs | +64 B/op，allocs/op 持平 |
| 滚动 frame | 326.1 µs | 202.0 µs | +65 B/op，allocs/op 持平 |
| Cat 最终复测 | 3.520 ms | 3.269 ms | +1 B/op，25 allocs/op 持平 |

首轮自适应跑法的 Cat 中位数为 196.14 MB/s。固定迭代并限制运行时核数的第一组中位数为 284.81 MB/s，对该组基线的 327.29 MB/s 仍慢约 13%。优化普通 ASCII 打印、整屏滚动检查以及完整 `CSI 0 m` 的解析后，五轮交替 Cat 复测中位数为 **320.72 MB/s**，该组基线为 **297.91 MB/s**。普通 10,000×200 回滚使用 17.77 MiB Go 堆增量。每个格写入 32 个重复组合码点的压力样本为 233.10 MiB，每格仍限制保留 16 个附加码点。该压力样本和滚动重排的瞬时内存峰值值得在后续性能任务分别测量。

焦点回调补丁复跑三组 500 次 `BenchmarkViewFrameIdle`，补丁前后均为 960 B/op、21 allocs/op，中位耗时从 88.32 µs 到 89.06 µs。未注册焦点回调的普通 UI 帧在分配测试中为 0 allocs/op。

## 验证命令

| 命令 | 结果 |
| --- | --- |
| `go test -p 4 ./ui/terminal/... ./sys/pty/... ./examples/terminal ./examples/terminal-workspace` | 通过 |
| `go test -race -p 4 ./ui/terminal/... ./sys/pty/...` | 通过 |
| `go test -p 4 ./ui/terminal/vt -run '^(TestReplay|TestVttestRecordings)$'` | 通过 |
| `go test -p 4 ./ui/terminal/vt -run '^TestReplay'` | 通过，含七种程序及检查点完整性 |
| `TANGO_E2E=1 TANGO_LAUNCH_BACKGROUND=1 go test -p 4 ./examples/terminal -run '^TestAccept' -count=1 -v` | 焦点补丁前原有两个后台验收用例通过，新增 Vim 用例单跑通过。补丁后的重跑在窗口打开后找不到 Terminal 无障碍节点。在补丁前的 `f469e044` 单跑 `TestAcceptFullscreenReplay` 同时复现该故障 |
| `go test -p 4 ./ui/terminal/vt -run '^$' -fuzz '^FuzzParser$' -fuzztime 30s -parallel 2` 及 `FuzzTerminal` | 两项各 30 秒通过，最终复跑分别执行 292,372 和 323,214 例 |
| `GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -p 4 -c -o vt-linux386.test ./ui/terminal/vt`，在录制容器运行测试二进制 | 通过 |
| `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -p 4 -c -o pty.test.exe ./sys/pty` | 交叉编译通过 |
| `GOOS=linux go vet -p 4 ./...` 和 `GOOS=windows go vet -p 4 ./...` | 通过 |
| `GOFLAGS=-p=4 go run ./internal/cmd/apitxt -check` | 84 个 golden 通过 |
| `cd cmd/tan && GOWORK=off CGO_ENABLED=0 go build -p 4 -mod=readonly -o /tmp/tan .` | 通过 |
| `gofmt -l` 和 `git diff --check 166d18ac...HEAD` | 改动中的 Go 源文件与文本差异通过 |
| `go test -p 4 ./...` | 首轮发现 terminal-workspace 隐藏输出的重排回归，已修复并复测通过 |
| `go test -p 4 -timeout 90s ./...` | 全仓复跑的 `examples/ui-gallery`、`ui` 和 `ui/editor` 超时。本地 main 对这三包复跑时 Gallery、UI 各在 120 秒超时，editor 用时 109.9 秒 |
| `go test -p 4 -timeout 5m ./...` | 仅 `examples/ui-gallery` 的 `TestGalleryTextContrast` 在 5 分钟超时，其余包通过 |
| `go test -p 4 -timeout 5m -skip '^TestGalleryTextContrast$' ./...` | 焦点补丁后的全仓复跑通过 |
| `go test -p 4 ./ui ./ui/terminal/... -run '^Test(TerminalFocusUnregisteredFrameAllocations|ViewFocusReports|ViewFocusReportsOnUnmount|SharedTerminalFocusTransfer)$' -count=1` | 通过。修复前已复现终端卸载漏报和双视图切换重复上报 |
| 上述焦点定向测试在 `./ui` 和 `./ui/terminal` 以 `-count=10` 和 `-race -count=1` 复跑 | 通过 |

性能复跑先将基线和分支各自用 `go test -p 4 -c` 构建 `ui/terminal/vt` 和 `ui/terminal` 测试二进制。分别以 `-test.run '^$' -test.benchmem` 运行。VT 与视图初次固定复测用 350 次 Cat 和 250 次其余基准。优化后的 Cat 用 `-test.benchtime 400x` 复跑五组。日志在本工作树的忽略目录 `.superpowers/sdd/2026-11-30-terminal-m2`。

## 推迟项与实机交接

- 前台 macOS 测量由协调者安排。`go run ./examples/terminal -auto -quit-after 20s` 三轮各 100 键，验收 p95 ≤17 ms、p99 ≤18 ms。`-bench-cat` 输入 50 MB，和历史下限 89 MB/s、57 fps 比较。
- macOS 与 Linux 前台打开 Vim、htop、tmux、less、man、nano、top。检查真实键鼠、Shift 绕过、鼠标拖出控件、改窗口列数、IME 失焦复焦、OSC 8 链接及恢复主屏。在 Windows ConPTY 核对同等行为，并实测 Signal、尺寸零值、关闭及尾帧。在 iOS/Android 模拟器用回放连接验证渲染与软键盘。
- Claude Code 与 Codex CLI 在 Tango 终端示例里实跑。检查进入、滚动输出、审批提示和退出，交接给协调者。两种工具的输出均未录制。
- 模拟器常规基准以外的重排峰值、Windows 慢读尾帧、前台双高绘制观感和 M1 台账中推迟的事项保留待测。历史 DEC 硬件模式、附加字符集及 M3 协议以终端规格的后续工作为准。
- 终端状态编码与重放由独立任务处理。M2 将所需的屏幕和协议状态放在 VT。
