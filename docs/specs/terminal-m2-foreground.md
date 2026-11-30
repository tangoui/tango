# Tango 终端 M2 macOS 实机验收

2026-11-30，Apple M4（Mac16,10，10 核，16 GiB），macOS 26.6（25G72），Go 1.27.2 darwin/arm64。工作树为 `/Users/admin/min/tango-m2-handoff`，分支为 `chore/m2-handoff`，基线为 `6770a5add40bda6901c1001a576707023e60d0e2`。

| 分支提交 | 文件范围 |
| --- | --- |
| `docs: record Tango terminal M2 macOS foreground acceptance` | `docs/specs/terminal-m2-foreground.md` |

分支只含报告提交。报告和仓库外截图归档交接后可直接删除验收分支。截图目录为 `/Users/admin/min/outputs/agent-terminal-design/archive/m2-foreground/`。

## 性能

测试使用原生渲染器、默认字号、一轮一个新进程。先按一分钟 load average 判断时机。等候期间负载曾短暂回落至 12.05 至 14.79，又升至 20 以上。等待达到任务给出的 20 分钟上限后继续，逐轮保存首尾负载。50 MB 文件有 500,000 个 100 字节的 ASCII 行，每行包含 LF。终端将 LF 展开成 CRLF，示例实际计数为 50.5 MB。

运行命令为 `TANGO_LAUNCH_BACKGROUND=0 go run -p 4 ./examples/terminal -auto -quit-after 20s` 及 `TANGO_LAUNCH_BACKGROUND=0 go run -p 4 ./examples/terminal -bench-cat "$scratch/50MB.txt" -quit-after 20s`。环境中的临时 `SHELL` 等待窗口就绪标记后 `exec /bin/zsh`，保留真实 PTY 和用户默认 zsh 的行编辑。用 `NSWorkspace.frontmostApplication` 和 `CGWindowListCopyWindowInfo` 记录约 100 ms 间隔的前台 PID、各窗口叠放顺序、相交和尺寸。普通窗口尺寸为 900×632 点。全屏复测为 2304×1296 点。

按键门槛为每轮 100 键，p95 ≤17 ms 且 p99 ≤18 ms。Cat 对照历史下限 89 MB/s、57 fps。

### 跑法与结果

普通窗口尝试在测量区间被其他普通窗口遮挡，或与 Dock 层窗口相交。切换至原生全屏后，部分轮次离开全屏 Space，其他轮次与输入法、窗口管理服务或自动化工具的窗口相交。最后一组先切换到 ABC 输入源，并检查自动化工具的窗口图层。Orca 单窗截图是 2304×1296 RGBA PNG，alpha 通道全部为 0，复验时用 Pillow 的 `getchannel("A").getbbox()` 得到 `None`。按键全屏复测 A 的采样区间只有这个透明层与终端相交，且 38 次样本均显示终端为前台。该轮 p95 和 p99 均超过门槛。余下轮次没有凑足连续无挡的三轮按键和三轮 Cat。

| 按键轮次 | 首尾负载 | n | p95 / p99（ms） | 窗口条件 |
| --- | --- | ---: | ---: | --- |
| 裸进程试跑 | 12.05 起 | 100 | 16.65 / 23.02 | 后台、有相交窗 |
| 临时 .app 试跑 | 11.24 起 | 100 | 17.07 / 24.39 | 后台、有相交窗 |
| 普通先行 | 23.62 → 25.88 | 100 | 26.67 / 44.52 | 焦点切走 |
| 普通 A | 20.55 → 19.34 | 100 | 18.76 / 24.48 | 前台，Dock 层相交 |
| 普通 B | 19.34 → 22.80 | 100 | 18.84 / 33.26 | 焦点切走 |
| 普通 C | 22.80 → 27.66 | — | — | 焦点切走，20 秒内无结果 |
| 全屏试跑 | 16.65 → 15.16 | 100 | 20.59 / 20.74 | 观察器主要命中 32 点标题条，内容窗覆盖情况未知 |
| 全屏第一轮 | 12.96 → 17.99 | — | — | 切出 Space，20 秒内无结果 |
| 全屏第二轮 | 17.99 → 18.99 | 100 | 21.03 / 22.54 | 前台，输入法和自动化层相交 |
| 全屏第三轮 | 17.63 → 16.83 | 100 | 18.73 / 21.30 | 前台，输入法和自动化层相交 |
| 全屏复测 A | 21.85 → 22.32 | 100 | **19.66 / 32.20** | 前台，唯一相交层经截图确认为透明 |
| 全屏复测 B | 13.16 → 11.41 | 100 | 23.59 / 34.20 | 采样中切出 Space |
| 全屏复测 C | 11.41 → 10.41 | — | — | 切出 Space，20 秒内无结果 |

| Cat 轮次 | 首尾负载 | 时间 | MB/s | fps | 窗口条件 |
| --- | --- | ---: | ---: | ---: | --- |
| 普通 A | 27.66 → 25.21 | 2.066 s | 24.4 | 58.1 | 焦点切走 |
| 普通 B | 25.21 → 21.72 | 2.820 s | 17.9 | 61.3 | 焦点切走 |
| 普通 C | 21.72 → 19.73 | 1.171 s | 43.1 | 56.3 | 焦点切走 |
| 全屏第一轮 | 16.83 → 21.86 | 6.409 s | 7.9 | 55.4 | 前台，输入法和自动化层相交 |
| 全屏第二轮 | 21.86 → 22.64 | 1.227 s | 41.1 | 54.6 | 前台，系统窗口、输入法和自动化层相交 |
| 全屏第三轮 | 22.64 → 24.89 | 2.050 s | 24.6 | 62.9 | 切出 Space |
| 全屏复测 A | 10.22 → 12.73 | 1.116 s | 45.2 | 64.5 | 切出 Space |
| 全屏复测 B | 12.73 → 23.27 | 1.309 s | 38.6 | 55.8 | 切出 Space |
| 全屏复测 C | 23.27 → 17.49 | 1.513 s | 33.4 | 11.2 | 切出 Space |

九次 Cat 日志的吞吐均低于 89 MB/s，帧率有四次达到 57 fps。每次都存在采样区间的遮挡或显示切换，无法对历史下限做同条件验收。默认窗口与全屏的网格面积不同，复测数值保留各自窗口尺寸。原始性能日志和窗口元数据在 `/tmp/tango-m2-foreground.eHIpF8/`，由 `python3 summarize.py` 核对时间戳和相交窗口。临时 .app 试跑通过 `go run -exec "$scratch/run-bundle.zsh" ./examples/terminal -auto -quit-after 20s` 启动。

## 应用、键鼠和主屏恢复

手动操作使用本基线编译的示例 `go build -o "$scratch/tango-terminal" ./examples/terminal`，临时打包成 `Tango M2 QA.app`，通过 Orca Computer Use 激活或由 Cua Driver 精确选窗。Shell 的提示符设为 `t6>`，用 `T6-MAIN` 标记主屏。Vim、less 和 nano 打开 200 行 ASCII 样例。htop、tmux、GNU nano 用 Homebrew bottle 解包到临时目录，对可执行文件执行 `install_name_tool -change` 和本地临时签名，使用系统及临时目录的动态库。鼠标动作通过 `orca computer click`、`scroll`、`drag` 的 `--restore-window` 和 Cua Driver 的 `delivery_mode: foreground` 发送。

| 程序与启动命令 | 实测结果 | 截图 |
| --- | --- | --- |
| `vim -Nu NONE -n -c 'set mouse=a' fixture.txt` | 点击使光标从第一行移到第四行，手动输入中文，`:q!` 后恢复主屏标记。首轮滚轮后画面留在原首行，同轮拖动遇到前台切换，应用内拖选未确认。 | `02-vim-start.png`、`03-vim-mouse-scroll.png`、`04-vim-ime.png` |
| htop 3.5.3，`htop -C` | 进程表、刷新和功能键条可见。点击 SortBy 时其他窗口遮住坐标，后续滚轮已送达，排序变化未确认。Escape、`q` 退出。 | `07-htop.png` |
| tmux 3.8，`tmux -L t6-m2 -f /dev/null new-session 'sleep 60' \; set-option -g mouse on \; split-window -h 'sleep 60'` | 鼠标点击切换到左分屏，分隔线从约 x=447 移到 x=522。Ctrl+B、D detach 后回到 shell。会话使用独立 socket。 | `08-tmux.png`、`09-tmux-mouse.png` |
| `less -M fixture.txt` | 前台滚轮展开下一屏行，行 001 的尾部变成第一可见行，底部前进到 19。按 `q` 恢复主屏标记。 | `10-less-start.png`、`11-less-scroll.png` |
| `env MANPAGER='/usr/bin/less -M' man 1 ls` | Space 从开头翻至第 37–72 行。按 `q` 恢复主屏标记。 | `12-man-start.png`、`13-man-page.png` |
| GNU nano 9.3，`nano -I -m fixture.txt` | 点击第五行后按 `x`，字符出现在点击位置。Ctrl+X 后选 `n` 放弃修改并恢复主屏标记。macOS 自带 `/usr/bin/nano -m` 实际为 Pico，另见 14、15 号截图。 | `26-gnu-nano.png` |
| `/usr/bin/top -pid $$ -stats pid,command,cpu,time -s 1` | 实时刷出专用 shell 行，`?` 打开帮助，退回刷新页后按 `q` 恢复主屏标记。 | `16-top.png`、`17-top-help.png` |

- 定向 PTY 探针以 `python3 "$scratch/focus-mouse.py"` 启用 `CSI ? 1004 h`、`CSI ? 1002 h` 和 `CSI ? 1006 h`。切换两个独立的 Tango 进程，终端收到 `FOCUS-OUT` 和 `FOCUS-IN`。鼠标从文本行拖到标题栏后，末行仍收到 SGR release，超出网格的 y 坐标夹在首行。Shift+拖动在视图出现本地选择高亮。证据见 `24-focus-and-pointer.png`、`25-shift-selection.png`。
- 从右侧原生边框将窗口拖到 633 点再拖回 900 点。主屏的 187 字符样例依次占 2、3、2 个屏幕行，文本顺序以及提示符保留。证据见 `18-link-wrap.png`、`19-narrow.png`、`20-wide.png`。
- 用 `printf '\e]8;;https://example.com\e\\link\e]8;;\e\\\n'` 输出 OSC 8，文本 `link` 出现。对目标行 Cmd+点击，浏览器未打开。示例 `page` 只创建 `terminal.View`，没有注册 `OnOpenLink`。需用接好回调的宿主验收打开 URL。

## 拼音输入

Vim 插入模式中用已启用的百度拼音，以真实键码输入 `nihao` 再按 Space，第四行出现“你好”。再输入未提交的 `ni`，切到另一 Tango 窗口再切回，正文仍只有已提交的“你好”。证据见 `04-vim-ime.png`、`05-vim-preedit.png`、`06-vim-refocus.png`。

Shell 的同类尝试先后用百度拼音和 Tango Pinyin 中文输入源，观察到 `nihao` 直接成为 ASCII 命令行文本。Shell 组字及复焦两项尚无通过证据。证据见 `22-shell-ime-refocus.png`、`23-shell-ime.png`。

## Claude Code 与 Codex CLI

各用 `cd "$(mktemp -d)"` 进入独立空目录，提示词只要求在该目录运行 `/bin/ls -A` 并说明结果。尝试用长答案观察滚动。以窗口界面观察结果，未录制 CLI 的 PTY 字节，归档截图不含 CLI 账号信息。

| 项目 | Claude Code 2.1.332 | Codex CLI 0.172.0 |
| --- | --- | --- |
| 启动与任务 | `claude --permission-mode default --tools Bash --strict-mcp-config` 启动界面可读，得到空目录结果。 | `codex -s read-only -a on-request` 启动界面可读，得到空目录结果。 |
| 流式与滚动 | 渲染出执行和结果界面。滚轮上滚后可以看到编号输出的开头，逐帧更新节奏未量化。 | 最终答案可见。滚轮已送达，编号长输出的视口位置变化未确认。 |
| 审批及确认 | 加 `--settings '{"permissions":{"ask":["Bash"]}}'` 后复测，只读命令出现 Bash 审批，选择一次执行，菜单收起并得到空目录结果。 | 此次只读命令完成时未出现命令审批。权限菜单和审批选择未取得独立证据。`codex -a untrusted --help` 返回 2，此版本仅接受 `on-request` 和 `never`。 |
| Shift+Enter | 未确认能产生独立的换行，普通 Return 可提交。 | 未确认能产生独立的换行，普通 Return 可提交。 |
| 退出 | 首次 `/exit` 后看到 shell 提示符。审批复测的窗口发生焦点抢占，最后用 SIGTERM 清理该临时测试进程。 | 首次 `/exit` 后恢复 shell 提示符。 |

## 仓库验证

| 命令 | 结果 |
| --- | --- |
| `go mod download` 和 `go build -o "$scratch/tango-terminal" ./examples/terminal` | 构建成功。Go 更新的 `go.work.sum` 只发生在验收工作树，验收后恢复基线内容。 |
| `go test -p 4 ./ui/terminal/... ./sys/pty/... ./examples/terminal ./examples/terminal-workspace` | 通过，含 VT、PTY、两个终端示例包。 |
| `GOOS=linux go vet -p 4 ./...` | 退出码 0。 |
| `GOOS=windows go vet -p 4 ./...` | 退出码 0。 |
| `GOFLAGS=-p=4 go run ./internal/cmd/apitxt -check` | 通过，84 个 golden。 |
| `cd cmd/tan && GOWORK=off CGO_ENABLED=0 go build -p 4 -mod=readonly -o "$scratch/tan" .` | 退出码 0。 |
| `rg --files ui/terminal sys/pty examples/terminal examples/terminal-workspace -g '*.go' -0 \| xargs -0 gofmt -l` | 包含构建标签文件，输出为空。 |
| `git diff --cached --check` 和提交后的 `git diff --check 6770a5ad..HEAD` | 报告文本差异通过。 |

## 推迟项

- 普通窗口下的完整无遮拦性能三轮，以及 Cat 历史下限的同条件比较，仍待空闲且独占的前台时段。
- Shell 拼音组字和复焦，示例打开 OSC 8，Vim 鼠标滚动和拖选，htop 鼠标排序，Codex 审批与滚动的完整交互，以及两类 CLI 的 Shift+Enter 语义，保留具体观察供 M3 接手。
- Linux 前台、Windows ConPTY、iOS 和 Android、终端状态编码与重放，沿用 M2 交接的范围和分工。
