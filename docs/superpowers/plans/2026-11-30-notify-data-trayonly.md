# 通知数据、撤回与后台菜单栏应用实施计划

> 计划提交后通过 Orca 请求审查。收到「计划通过」后，由原执行者用 `superpowers:executing-plans` 和 TDD 逐项实施。

后台服务用通知标识会话和分屏，窗口进程查看后可撤回通知。带签名的同一个 macOS `.app` 根据启动参数运行菜单栏进程或窗口进程。通知继续使用平台通知中心，示例通过独立的 `sys/single` 键保留两种进程角色。

依据 [T2 任务](../../../../outputs/agent-terminal-design/tasks/t2-notify-trayonly.md)、[通用规则](../../../../outputs/agent-terminal-design/tasks/common-rules.md) 和 [Agent 终端设计 §10](../../../../outputs/agent-terminal-design/2026-11-30-agent-terminal-design.md#10-第-0-期先补-tango-能力用户要求先做)。工作树为 `/Users/admin/min/tango-agent-sys`，分支 `feat/notify-data-trayonly`，基线为本地 `main` 的 `166d18ac`。作者与提交者均使用 `tango <903300326@qq.com>`，提交不附加联名尾注。交付留在本地分支。

## 文件结构

| 文件 | 工作 |
| --- | --- |
| `examples/trayonly-demo/{main.go,main_test.go,tan.json,README.md}` | 同一应用的菜单栏与窗口角色、启动参数、打包入口及实测步骤 |
| `examples/trayonly-demo/{launch_darwin.go,launch_other.go}` | macOS 通过 Launch Services 启动窗口进程，其他桌面直接执行同一可执行文件 |
| `sys/notify/{notify.go,notify_test.go,panic_test.go}` | 数据约定、点击回调、撤回入口及公开行为测试 |
| `internal/platform/ext.go`、`events.go`、`internal/platform/fake/notifyhotkey.go` | 可选撤回能力、旧通知的事件数据与 fake 后端 |
| `internal/platform/darwin/notifyhotkey.go`、`internal/platform/darwin/notify_darwin_test.go` | UNNotification 数据、授权期间的撤回、启动点击与原生对象测试 |
| `internal/platform/linux/notifyhotkey_linux.go`、`internal/platform/linux/notify_linux_test.go` | 会话 D-Bus 通知 ID 的追踪和撤回 |
| `internal/platform/windows/{notifyhotkey_windows.go,sysx_toast_windows.go,sysx_toast_windows_test.go}` | 通知历史中的 toast 及当前气泡撤回 |
| `tango.go`、`internal/platform/types.go`、`internal/platform/darwin/{backend.go,devrole.go,devrole_policy_test.go}` | 样例若证实需要启动选项，负责在 AppKit 启动前选择 accessory 策略 |
| `site/guide/system/notify.md`、`site/{,en/}guide/menu-tray.md`、`api/go/{sys_notify,tango}.txt`、`CHANGELOG.md` | 包和站点指南、API 快照、用户可见变更 |

## 公开 API

```go
// package notify
// 新增到现有 Message 的字段
Data string

const MaxDataBytes = 1024
func OnClickWithData(a *tango.App, fn func(id, data string))
func RemoveDelivered(a *tango.App, id string) error
func RemoveAllDelivered(a *tango.App) error

// package tango
// 新增到 AppEvent 的字段，与 EventNotificationOpened 的 Notification 一同设置
NotificationData string

// 仅在样例验证需要时新增到 Options
StartAccessory bool
```

- `Message.Data` 是最多 1024 字节的应用自定义数据，可为空。超限时 `Send` 返回错误和空 id。字节原样往返，macOS 用 `NSData` 写入 `userInfo`，避免对 Go 字符串做编码转换。旧通知没有数据时传空字符串。
- `OnClickWithData` 与 `OnClick` 可同时注册，沿用主线程、从 `Run` 前或 `OnReady` 注册接收启动点击、逐个隔离回调 panic 的约定。新旧回调各收到一次。macOS 通过系统保存的数据支持重启后的点击和冷启动点击。Linux、Windows 及移动端通过本次运行的 `Send` 回调传数据，移动端原有的冷启动 id 继续由旧事件路径交付。
- 撤回接受 `Send` 返回的 id，重复撤回或撤回已消失的 id 可以成功。空 id 报错。后端缺少能力时返回 `notify.ErrUnsupported`，已退出应用返回 `tango.ErrNotRunning`。macOS 撤回本 bundle 的已送达通知，也会取消同进程内尚待授权或原生提交的对应即时通知。Linux 的全部撤回覆盖本进程追踪的通知。Windows toast 使用当前 AUMID 的历史，气泡仅支持本进程当前一条。
- `StartAccessory` 的零值保留原启动策略。需要它时，在 macOS 的 `NSApplication` 初始化阶段选 accessory，沿用 `LSBackgroundOnly` 优先级。Windows、Linux 用现有托盘和末窗选项。已有函数签名保留。新增字段保留零值行为，使用无键结构体字面量的调用者须补字段，仓库调用点检查后在变更日志写明影响。

### Task 1: 建立最小验证样例

- [ ] 编写 `TestParseLaunchRole` 和 `TestWindowLaunchArguments`。显式 `daemon` 进入菜单栏角色，默认启动和 `window` 进入窗口角色。启动目标来自当前可执行文件的 `.app`，带空格的路径完整保留，数据随窗口角色参数传入。后台测试命令含 `-g` 与 `--env TANGO_LAUNCH_BACKGROUND=1`。
- [ ] 运行 `go test ./examples/trayonly-demo -run 'TestParseLaunchRole|TestWindowLaunchArguments'`，确认缺失入口导致失败。实现最小样例后重跑。
- [ ] 菜单栏进程以 `<bundleID>.daemon` 调用 `single.Claim`，不创建 surface。`OnReady` 调用 `appctl.SetDockVisible(false)`，再创建 `sys/tray`，菜单提供打开窗口、发测试通知、撤回通知及退出。窗口进程用 `<bundleID>.window` 键调用 `single.Claim`，主窗口关闭即退出，第二次打开转交启动参数。样例先使用现有通知 API，任务 4 接上数据和撤回。
- [ ] macOS 执行 `/usr/bin/open -n <当前 .app> --args window`，后台测试继承 `TANGO_LAUNCH_BACKGROUND=1` 并用 `-g`。Windows、Linux 子进程直接执行 `os.Executable()`。菜单栏进程保持运行并记录启动失败，第二个同角色进程转发后退出。窗口可见性用 Tango 自动化或后台 GUI 检查。
- [ ] 运行 `go run ./cmd/tan build -C examples/trayonly-demo -o "$TRAYONLY_BUILD_DIR"` 并用 `codesign --verify --strict` 校验样例 `.app`。安装测试 bundle 到 `~/Applications`。用 `open -g -n --env TANGO_LAUNCH_BACKGROUND=1 <样例 .app> --args daemon` 启动。记录菜单栏 PID、零窗口、托盘菜单响应、窗口角色 PID、各自第二次启动走 IPC、关闭窗口后的进程状态。用后台可访问性或按 bundle 标识采样 `NSRunningApplication.activationPolicy` 检查启动首段是否为 regular，并记录采样间隔与局限。
- [ ] `go test ./examples/trayonly-demo ./sys/{appctl,tray,single}` 通过后提交 `examples: demonstrate a windowless tray app`。

### Task 2: 通知数据与撤回公共入口

- [ ] 编写 fake 测试。`TestClickWithData` 断言两种回调在主线程各收到一次且 `Data` 字节一致。`TestClickWithDataLaunch` 覆盖 `Run` 前注册、`OnReady` 注册以及旧通知没有数据的三种情况。`TestClickWithDataAfterHandlerPanic` 确认一个回调 panic 后后续仍运行。`TestNotificationDataLimit` 覆盖空值、恰好 1024 字节、超过上限及多字节文本。`TestRemoveDelivered` 覆盖单条、整批、无关 id、重复撤回、空 id、后端错误、缺少可选能力与退出后调用。
- [ ] 运行 `go test ./sys/notify -run 'TestClickWithData|TestNotificationDataLimit|TestRemoveDelivered'`，确认新 API 尚不存在。保留 `platform.Notifier` 签名，将 `Data` 传入 `platform.Notification`，添加可选 `platform.NotificationRemover`，方法为 `RemoveDeliveredNotification(id string) error` 和 `RemoveAllDeliveredNotifications() error`。
- [ ] 复用 `AppNotificationOpened` 和现有启动重放。共享一个 `OnEventKind` 监听器，两种注册进入同一有序回调列表。保留当前通知的直接回调，由 `Send` 捕获数据。fake 用现有 `AppEvent` 模拟旧通知点击，并移除被撤回记录的点击闭包。
- [ ] 同步公开 API 快照及 `CHANGELOG.md`。运行 `go test ./sys/notify ./internal/platform/fake .`、`go test -race ./sys/notify`、`go run ./internal/cmd/apitxt -check`，通过后提交 `notify: expose notification data and retraction`。

### Task 3: 平台能力

- [ ] **macOS**。`TestNotificationUserInfoData` 直接检查 Foundation 对象上的空值、旧键缺失及非 ASCII、含 NUL 的数据往返。`TestNotificationRemoveWhileAuthorizing` 检查单条撤回与全部撤回后首次授权回调不会重新发出已撤回的消息。将数据写入 `UNMutableNotificationContent.userInfo` 的 Tango 命名键。委托在原生回调有效期内拷贝 request id 和数据后通过 `mainHop` 转交。当前运行使用已有闭包路径，旧通知走 `AppNotificationOpened` 并带 `NotificationData`。用 UNUserNotificationCenter 的按 id 与全部 delivered 撤回 API，同时清理本进程对应的点击、待授权任务及提交竞态。执行 `go test ./internal/platform/darwin ./sys/notify`，先确认测试失败再实现并重跑。
- [ ] **Linux**。`TestNotifyCloseArgs` 验证 `CloseNotification` 参数为 `(uint32,)`。`TestNotificationCleanup` 验证收到 `NotificationClosed` 后不再追踪该 ID，调用撤回失败可重试，服务所有者变化后旧 ID 不会用于新服务。复用 D-Bus 连接和 `Notify` 返回的服务端 ID，按 Tango ID 映射拥有者及其服务端 ID。`ActionInvoked` 消费回调，`NotificationClosed` 清除记录。`RemoveAllDelivered` 遍历已追踪的 ID 并保留失败项。
- [ ] **Windows**。`TestToastTag` 验证 tag 对同一 ID 稳定、不同输入有区分且长度不超过 16。沿用 WinRT COM 封装，给 toast 设置 tag，以 AUMID 调 `ToastNotificationHistory` 的按 tag 删除和 `Clear`。toast 已从 Go 的活跃列表中淘汰仍可按 tag 撤回。`TestBalloonRetraction` 验证撤回只涉及通知气泡，撤回的 id 与当前气泡对应才清理回调。旧系统或 toast 不可用时使用气泡路径，注明系统启动应用及传回上次运行数据的限制。对应 Linux、Windows 测试沿用源码构建约束。
- [ ] 运行 `GOOS=linux GOARCH=amd64 go vet ./internal/platform/linux ./sys/notify`、`GOOS=windows GOARCH=amd64 go vet ./internal/platform/windows ./sys/notify`，并分别用 `go test -c -o` 输出到外部临时目录验证原生测试文件编译。按平台拆分小提交。macOS 用真实系统通知验收，Linux、Windows 写明编译与实机验证的差别。

### Task 4: 样例集成、macOS 实测及指南

- [ ] 分别在只有 daemon、两个角色都运行、两个角色都退出时点击 daemon 发出的通知。记录 OS 首先把 `OnClickWithData` 交给哪个 PID，以及 daemon 最终收到的 id 和数据。窗口收到点击时通过同一 bundle 的 `daemon` 参数和 `sys/single` 转交，daemon 已退出时由该启动承接同一组参数。
- [ ] 验收结束时只撤回样例 bundle 的测试通知，退出两个角色，移除本次安装的样例 bundle，核对进程和安装路径已清理。

- [ ] 若任务 1 的常规策略在 `OnReady` 前已生效，扩充 `TestPolicyFor` 验证显式 accessory 优先于普通启动，`LSBackgroundOnly` 保留最高优先级，默认值及热重载行为保持原语义。验证用例先失败，再将 `Options.StartAccessory` 通过 `platform.AppOptions` 接到 AppKit 设定初始策略。显式 accessory 也跳过启动中的主动激活。重新打包，用任务 1 的相同方法核验。更新 `api/go/tango.txt` 及变更日志。
- [ ] 样例发出两条可区分通知，使用测试数据标识不同会话与分屏。`OnClickWithData` 在 `Run` 前注册，菜单栏收到点击会携带数据启动或通知已有窗口，窗口记录目标并展示。覆盖进程已运行时的点击、完全退出后正常打开再点击旧通知、完全退出后由通知点击冷启动、两条通知的单条撤回和全部撤回。记录 PID、通知 id、数据与后台 GUI 操作证据。测试过程中只撤回样例 bundle 的通知。
- [ ] 核验 daemon 在零窗口下可收菜单或单例事件。用验证入口临时创建并关掉 daemon 的最后一个 surface，显式设 `QuitOnLastClose` 为 `false`，核验 daemon 仍能处理事件。窗口角色用 `true`，核验它关闭后 daemon 继续运行。背景空闲测量从最后一次交互后开始，持续至少 30 分钟，每 60 秒用 `ps -p "$TRAYONLY_PID" -o etime=,%cpu=,time=` 采样。记录累计 CPU 时间差、平均与峰值，测量后再执行菜单操作验证循环响应。
- [ ] 常规 E2E 走 Tango 自动化，菜单栏与系统通知中心的原生 UI 使用 cua-driver 后台操作。命令行启动应用设置 `TANGO_LAUNCH_BACKGROUND=1`。需要前台操作才可验证时，按通用规则先向协调者说明并等待允许。系统授权、同 bundle 双进程通知路由、启动策略和通知中心实际移除结果均记录在样例 README 或最终验证报告。
- [ ] 更新包注释、notify 指南和菜单栏指南的「后台常驻／菜单栏应用」。写明应用角色的启动参数与单例键、末窗退出选项、数据上限、点击和撤回的平台行为。通过以下整体验证后提交 `examples: verify tray notifications and document background apps`。

## 整体验证

```sh
go test . ./sys/notify/... ./sys/appctl/... ./sys/tray/... ./sys/single/... ./internal/platform/darwin/... ./internal/platform/fake/... ./examples/trayonly-demo/...
go test -race ./sys/notify
GOOS=linux go vet ./...
GOOS=windows go vet ./...
GOOS=linux CGO_ENABLED=0 go build ./...
GOOS=windows CGO_ENABLED=0 go build ./...
go run ./internal/cmd/apitxt -check
env GOWORK=off CGO_ENABLED=0 go -C cmd/tan build -mod=readonly -o "$TRAYONLY_BUILD_DIR/tan" .
git diff --check 166d18ac HEAD
git status --short
```

对从基线到当前分支新增及修改的全部 `.go` 文件运行 `gofmt -l`，覆盖带平台构建标签的文件，预期无输出。样例位于 `api/tiers.txt` 现有 `examples/... exclude` 范围内。交付时报告分支、基线以来的提交、文件范围、逐条验证结果与推迟项，并附上 macOS 30 分钟样本和通知中心实测记录的位置。
