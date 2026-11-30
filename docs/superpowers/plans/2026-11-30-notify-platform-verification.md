# T5 Linux 与 Windows 通知验收

分支为 `feat/notify-platform-verify`，基线为 `6770a5ad`。测试日期为 2026-11-30。

| 提交 | 范围 |
| --- | --- |
| `7f60b951` Fix Windows notification balloon delivery | `internal/platform/windows/notifyhotkey_windows.go`、`internal/platform/windows/sysplan.go` |
| `818d8ed2` Record Linux and Windows notification verification | `docs/superpowers/plans/2026-11-30-notify-platform-verification.md` |

提交使用 `tango <903300326@qq.com>`。修复涉及 Windows 内部实现，公开 API 快照核对通过。原始日志、截图、临时构建 overlay 和运行脚本位于 [t5-evidence](/Users/admin/min/outputs/agent-terminal-design/t5-evidence)。overlay 仅为验收加入 `OnClick` 日志、Windows Shell 诊断和气泡显示事件日志。

## Linux

使用已运行的 Podman VM、Debian bookworm arm64 容器（3 核）、Xvfb、会话 D-Bus 和 dunst 1.9.0。样例以非 root 用户运行。

| 验收项 | 结果 |
| --- | --- |
| `Send` 与两个点击回调 | 两条通知在 dunst 中显示。运行 `dunstctl action 0` 后，dunst 发出 `ActionInvoked`，样例的 `OnClick` 和 `OnClickWithData` 收到相同 Tango ID，后者同时收到 `session-1/pane-1`。 |
| 单条撤回 | 样例点击回调撤回第一条后，显式传入另一条 Tango ID 撤回第二条。D-Bus 记录 `CloseNotification` 与 reason 3 的 `NotificationClosed`，dunst 显示数归零。 |
| 全部撤回和手动关闭 | 两条显示中的样例通知被 `RemoveAllDelivered` 全部关闭。重启 dunst 后也验证了 `dunstctl close` 发出 reason 2，再用 Tango 撤回剩余一条。 |
| 服务重启和旧 ID | dunst 的唯一总线名从 `:1.3` 更换为 `:1.20`。独立发送方取得与旧 Tango 通知相同的原生 ID 7。撤回旧 Tango ID 时，`CloseNotification(7)` 仍寻址旧服务，新服务的 6 条通知都保留。 |
| 托盘、窗口与 `single` | 临时 SNI watcher 收到真实注册。通过 `com.canonical.dbusmenu.GetLayout` 读出四个菜单项，再调用 `Event` 的 `clicked` 打开窗口、发送通知并退出 daemon。daemon 的 `READY` 为零 surface，独立窗口的 `READY` 为一。点击通知后，新进程把同一个 ID 和 Data 转交给已有窗口进程。X11 的 `_NET_WM_NAME` 变为 `Tray Only Demo — session-1/pane-1`。 |

证据见 [集成脚本输出](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/linux-integration-verified.log)、[D-Bus 消息](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/linux-dbus.log)、[样例日志](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/linux-demo.log) 和 [X11 窗口属性](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/linux-xprop-watch.log)。容器已删除。测试沿用已有镜像和 VM，未创建专用镜像。

## Windows 11 26H2

在 win-209（构建 26300.9974，x64）的交互会话 1 中运行交叉编译样例。临时计划任务使用当前用户的交互令牌并隐藏启动样例。前台补测的样例从 `324c32ba` 的干净归档构建，两个角色各加一个临时 `OnClick` 日志回调，用于核对 `OnClickWithData`。经授权用 Win32 键鼠操作 Action Center 和托盘菜单。 [前台补测记录](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-foreground.md)

| 验收项 | 结果 |
| --- | --- |
| WinRT toast 送达 | Windows Push Notification Platform 记录 event 3153，将两条 toast 送达会话 1。原生 WinRT 历史返回两个正确 tag 和通知正文。 |
| 单条及全部撤回 | 使用 `daemon --remove <id>` 后只剩另一条 toast。使用 `daemon --clear` 后历史为空。重启 daemon 后还能清空上一进程的历史通知。 |
| 发送进程运行时点击 toast | 在 Action Center 点击 `session-2/pane-2`。原 daemon（PID 20176）的 `OnClick` 和 `OnClickWithData` 均收到 `tango-18ecc8d5d16dfd88-2`，后者同时收到原始 Data `session-2/pane-2`。现有窗口（PID 18156）经 `sys/single` 收到同一个 ID 和 Data。 [截图](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win2-current-toast.png) · [回调日志](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win2-current.log) |
| 重启后点击旧 toast | 两个角色退出后，启动新 daemon（PID 19664）。点击原进程发送的通知（ID 尾号 `-4`）后，Action Center 收起，该条从 WinRT 历史移除。新 daemon 未收到点击回调，窗口角色未启动。 [截图](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win2-restart-toast.png) · [进程和回调日志](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win2-restart-after.log) · [剩余历史](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win2-restart-history.log) |
| 完全退出后点击旧 toast | 点击前后样例进程数均为零。点击旧通知（ID 尾号 `-3`）后，Action Center 收起，该条从 WinRT 历史移除。没有样例窗口或新的启动记录，符合当前样例无 COM 激活器的行为。 [截图](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win2-cold-toast.png) · [点击前进程检查](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win2-cold-before.log) · [点击后进程检查](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win2-cold-after.log) · [剩余历史](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win2-cold-history.log) |
| 窗口和 `single` | 零 surface 的 daemon 收到 `--open` 后启动独立窗口。第二个窗口实例转交 `--target t5-ipc dDUtd2luL3BhbmU` 并退出，原窗口保留同一进程和窗口 ID，标题变为 `Tray Only Demo — t5-win/pane`。两种角色均正常退出。 |
| 原生托盘菜单 | 日志探针确认 Explorer 接受了 `Tray Only Demo` 的 `NIM_ADD`。在隐藏图标区右击样例图标，菜单显示 **Open Window**、**Send Test Notification**、**Clear Test Notifications** 和 **Quit Daemon**。选中 **Send Test Notification** 后，原 daemon 发出两条不同 ID 的通知。 [菜单截图](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win2-native-menu.png) · [发送日志](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win2-tray-selected.log) |
| 气泡回退 | 修复前 `TANGO_WINDOWS_TOAST=0` 时两次发送均在 `NIM_MODIFY` 失败。修复构建中两次发送均返回 ID，Explorer 对两次发送都发出 `NIN_BALLOONSHOW`（`0x402`）。 |

首轮 WinRT 历史和 ETW 记录可核对系统送达、撤回及跨进程保留。Orca Computer Use 读到了样例窗口，Windows 通知和隐藏图标按钮均不提供 UI Automation `Invoke`。 [系统投递事件](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-push-events.log) · [撤回前](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-history-before.log) · [单条撤回后](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-history-remove.log) · [全部撤回后](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-history-clear.log) · [退出后历史](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-history-sender-exited.log) · [重启后历史](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-history-sender-restarted.log) · [窗口截图](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-window.png) · [操作中心 Invoke](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-action-center-semantic.json) · [托盘 Invoke](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-hidden-tray-semantic.json)

### Windows 气泡修复

`NIM_ADD` 和 `NIM_SETVERSION` 成功，使用 `NIIF_USER` 的 `NIM_MODIFY` 在 win-209 返回 `Incorrect size argument`。对照构建在同一机器切换为 `NIIF_INFO` 后，Explorer 成功显示两条气泡。提交 `7f60b951` 让气泡采用系统信息图标，保留原托盘图标与静音选项。去除对照构建的临时开关之后，修复构建同样收到两次系统显示事件。见 [对照日志](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-balloon-debug-system.log) 和 [样例完整日志](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-demo-complete.log)。

各轮结束均通过样例撤回通知并退出，读取 WinRT 历史确认数量为零。清理后样例进程数为零，该样例的 AUMID 登记、缓存、临时目录和计划任务均已删除。前台补测结束后已释放 win-209。 [首轮清理](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-cleanup.log) · [后台补测清理](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-cleanup-recheck.log) · [前台补测历史检查](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win2-cleanup-history.log) · [前台补测清理](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win2-cleanup.log)

## 验证命令与结果

| 命令 | 结果 |
| --- | --- |
| `TANGO_LAUNCH_BACKGROUND=1 go test ./sys/notify/... ./sys/tray/... ./sys/single/... ./examples/trayonly-demo/...` | 通过 |
| `go test ./internal/platform/windows/... ./sys/notify/... ./sys/tray/... ./sys/single/... ./examples/trayonly-demo/...` | 修复后通过 |
| `TANGO_LAUNCH_BACKGROUND=1 go test ./...` | 退出码 1。`examples/ui-gallery` 在 `TestGalleryTextContrast` 执行期间达到 10 分钟包测试超时。`ui/editor` 的 `TestManyCursorsTyping` 超过 50 ms 阈值，其余包通过。见 [全仓测试日志](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/mac-full-test.log)。 |
| `TANGO_LAUNCH_BACKGROUND=1 go test -count=1 -run '^TestManyCursorsTyping$' ./ui/editor` | 单独重跑通过。见 [重跑日志](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/mac-editor-retry.log)。 |
| `GOOS=linux go vet ./...` 与 `GOOS=windows go vet ./...` | 修复后均通过 |
| `go run ./internal/cmd/apitxt -check` | 84 份 API 快照通过 |
| `GOWORK=off CGO_ENABLED=0 go -C cmd/tan build -mod=readonly -o /tmp/tango-t5-tan .` | 修复后通过 |
| `GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o /tmp/tango-t5-linux ./examples/trayonly-demo`，以及用 `-overlay=<overlay>` 构建 Linux 探针 | 均通过 |
| `GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc go build -o /tmp/tango-t5-tray.exe ./examples/trayonly-demo` | 基线通过 |
| `go build -overlay=<overlay> -ldflags=-H=windowsgui -o <探针.exe> ./examples/trayonly-demo`，环境同上 | 点击日志、气泡对照及修复探针均构建通过 |
| `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -o /tmp/tango-t5-win-platform.test.exe ./internal/platform/windows` | 通过 |
| Windows 测试机运行 `tango-t5-c0821490-platform.test.exe -test.v -test.run='^(TestToastTag\|TestSxToastXML\|TestNotifyIconData)$'` | 三项通过，已删除临时测试程序。见 [Windows 原生测试日志](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win-native-tests.log)。 |
| `podman run -d --pull=never --cpus=3 --name tango-t5-notify docker.io/library/golang:1.27.2-bookworm sleep infinity` | 启动成功 |
| 容器内 `apt-get update`、`apt-get install` | 初次仓库找不到 `xfce4-statusnotifier-plugin`。改为会话 D-Bus 的 SNI watcher，安装 dunst、GTK/WebKitGTK、Xvfb 和 `libglib2.0-bin` 成功。 |
| `podman exec tango-t5-notify runuser -u nobody -- dbus-run-session -- bash -x /tmp/t5-run/linux-harness.sh` | 首次因缺少 `gdbus` 和 Xvfb 启动时序中断。修正后发现标题断言误选 GTK 辅助窗口。固定选择可见窗口后，全链路通过。 |
| Linux 脚本内 `dbus-monitor`、`dbus-send`、`gdbus call`、`dunstctl`、`xdotool`、`xprop` | 以 [脚本](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/linux-harness.sh) 的参数验证回调、通知显示与计数、撤回、服务重启、SNI 菜单和窗口标题。 |
| Windows `ssh`、`scp`、`Start-ScheduledTask`、`ToastNotificationManager.History.GetHistory`、`Get-WinEvent` | 交互会话运行、WinRT 历史和系统送达检查通过。 |
| `orca computer capabilities`、`list-apps`、`list-windows`、`get-app-state`、`click`、`perform-secondary-action --action Invoke`，使用 `--environment win-209` | 能读到样例窗口和任务栏。通知和隐藏图标按钮均无可用的 Invoke 模式。 |
| `git archive 324c32ba`，再以 `GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc go build -ldflags=-H=windowsgui -o /tmp/tango-t5-win2.exe ./examples/trayonly-demo` 构建 | 前台补测样例构建通过。 |
| 前台交互会话中的 Win32 键鼠调用、`ToastNotificationManager.History.GetHistory` 和 `Get-Process` | 通过实际点击、WinRT 历史和样例进程核对两种回调、旧 toast 的处理及菜单项动作。 [完整样例日志](/Users/admin/min/outputs/agent-terminal-design/t5-evidence/win2-demo.log) |
| `git diff --name-only -z 6770a5ad -- '*.go' \| xargs -0 gofmt -l` | 无输出 |
| `git diff --check 6770a5ad HEAD` | 通过 |
