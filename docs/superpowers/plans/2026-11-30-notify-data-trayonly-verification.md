# T2 通知与后台菜单栏验收

分支为 `feat/notify-data-trayonly`，本地基线为 `166d18ac`。工作树位于 `/Users/admin/min/tango-agent-sys`。

## 提交与范围

| 提交 | 内容 |
| --- | --- |
| `6f3d74ad` | 实施计划 |
| `28e0d431` | 最小菜单栏与窗口双进程样例 |
| `d8a65665` | 通知数据、点击和撤回 API |
| `3c902907` | macOS 通知持久化和撤回 |
| `e7636c1c` | Linux D-Bus 撤回 |
| `c50e78a9` | Windows toast 历史和气泡撤回 |
| `55137ff2` | macOS accessory 启动、样例转发、指南和 API 快照 |

改动涉及 `sys/notify`、`internal/platform/{darwin,linux,windows,fake}`、根包应用配置与事件、`examples/trayonly-demo`、API 快照、站点指南及变更日志。作者和提交者均为 `tango <903300326@qq.com>`。

## macOS 26.6 arm64 实测

在 `~/Applications` 运行 ad-hoc 签名样例 `dev.tango.trayonly-demo`。Orca 后台访问通知中心的原生提醒。每一轮都用 daemon 发送含两个不同会话和分屏的通知，点击的是 `session-2/pane-2`。

| 点击前 | 首个收到 `OnClickWithData` 的进程 | daemon 收到 id 和数据的方式 |
| --- | --- | --- |
| 只有 daemon | daemon PID 24042，通知 `tango-18ecc375cfe36af8-4` | 同进程直接标为已读并撤回，打开窗口 PID 25532 |
| daemon 和窗口都运行 | 窗口 PID 25532，通知 `tango-18ecc375cfe36af8-6` | 窗口定位后启动转发进程 PID 26057，经 `sys/single` 把原始值交给 daemon PID 24042 |
| 两个角色都退出 | 窗口 PID 26807 冷启动，通知 `tango-18ecc375cfe36af8-8` | 窗口定位并启动 daemon PID 26822，新 daemon 读取相同 id 和数据并撤回 |
| 先正常重启 daemon，再点击旧通知 | 新 daemon PID 5304，通知 `tango-18ecc4aedd42bf70-2`，由旧 daemon PID 59451 发出 | 新 daemon 读取相同 id 和数据并打开窗口 PID 5374 |

- `daemon --remove` 删除来自旧 daemon 的单条通知（尾号 `-7`）。随后 `daemon --clear` 删除同 bundle 的五条剩余测试通知。两次操作各自对应 `usernoted` 的实际删除记录。
- daemon 在 `READY` 时有零个 surface。隐藏的验证 surface 关闭后回到零个 surface，进程仍可接收第二实例命令。窗口关闭后它自己的进程退出。两个角色分别用独立的 `sys/single` 键，重复启动会转发并退出。
- 用临时测试构建调用已有 Darwin `SmokeTrayMenu` 和 `SmokeTrayChoose(0)`。原生菜单返回四个已启用的项，实际执行首项 **Open Window** 后，同一个测试 bundle 启动了独立窗口进程。
- `StartAccessory` 在 AppKit 初始化时设定 accessory 策略。约 15 ms 一次的 `NSRunningApplication.activationPolicy` 采样观察到 `open -g -n` 启动仍可能先被 macOS 登记为普通进程。本轮在采样时间 0.110 s 读到 regular、1.893 s 读到 accessory。同一签名 bundle 直接执行时，在 0.113 s 读到 regular、0.134 s 读到 accessory。
- 用独立探针 bundle 读取 macOS Dock 的 AX 树。经 `open -g -n` 后，测试项进入树约 1.04 秒。加 `-j` 仍出现约 0.61 秒。直接执行包内二进制时仍观察到短暂加入 Dock。daemon 进入常驻状态后，其条目从 Dock 消失。框架的启动选项控制 AppKit 接管后的策略，系统在接管前仍会短暂展示普通进程。

通知点击用 `orca computer wait --app com.apple.notificationcenterui --text 'session-2/pane-2' --timeout 4500 --json` 读取窗口 id 和通知元素，再调用 `orca computer click --app com.apple.notificationcenterui --window-id <窗口> --element-index <通知> --no-screenshot --json`。临时提醒过期时，重新发送并在同一命令里连续执行等待及点击。撤回用样例的 `daemon --remove <id>` 和 `daemon --clear`，用 `log show --last 10m --style compact --predicate 'process == "usernoted" AND eventMessage CONTAINS[c] "dev.tango.trayonly-demo"'` 查系统删除记录。

### 空闲采样与清理

2026-11-30 16:16:47 至 16:46:48（UTC+8），daemon PID 59451 始终在后台保持零窗口。每 60 秒运行 `ps -p 59451 -o etime=,%cpu=,time=`，共 31 次采样。连续观测 30 分 01 秒，累计 CPU 时间从 0.26 秒升至 0.92 秒，平均约为单个逻辑核的 0.037%。首个瞬时样本为 39.7%，包含刚结束的启动活动，随后样本的峰值为 0.7%。采样结束后，同一 PID 接收第二实例的 `--probe-last-window` 指令并再次回到零窗口。此前的 18 分钟采样因 Orca 重启中断，上述数值来自独立的一轮连续采样。

16:47:55 清理完成。用 `daemon --clear` 撤回样例 bundle 的剩余测试通知，`usernoted` 确认最后一条也已删除。通过 `window --close` 和 `daemon --quit` 退出两种进程，核对进程列表后移除了 `~/Applications/Tray Only Demo.app`、临时测试 bundle 及样例缓存。采样和日志副本保存在 `/tmp/tango-trayonly.1qE9rZyu`，其中 `idle-final.log` 记录 31 次采样，`demo.log` 记录路由和生命周期，`cleanup-usernoted.log` 记录系统最终撤回。

## 验证命令

| 命令 | 结果 |
| --- | --- |
| `go mod download` | 通过 |
| `go test . ./sys/notify ./sys/tray ./sys/single ./sys/appctl ./internal/platform/fake ./internal/platform/darwin` | 基线通过 |
| `go test ./examples/trayonly-demo ./sys/{appctl,tray,single}` | 通过 |
| `go test ./sys/notify ./internal/platform/fake .` | 通过 |
| `go test ./internal/platform/darwin ./sys/notify` | 通过 |
| `go test ./internal/platform/darwin ./examples/trayonly-demo .` | 通过 |
| `TANGO_LAUNCH_BACKGROUND=1 go test ./...` | 全树通过 |
| `TANGO_LAUNCH_BACKGROUND=1 go test . ./sys/notify/... ./sys/appctl/... ./sys/tray/... ./sys/single/... ./internal/platform/darwin/... ./internal/platform/fake/... ./examples/trayonly-demo/...` | 通过 |
| `go test -race ./sys/notify` | 通过 |
| `GOOS=linux GOARCH=amd64 go vet ./internal/platform/linux ./sys/notify` | 通过 |
| `GOOS=windows GOARCH=amd64 go vet ./internal/platform/windows ./sys/notify` | 通过 |
| `GOOS=linux GOARCH=amd64 go test -c -o <临时文件> ./internal/platform/linux` | 测试编译通过 |
| `GOOS=windows GOARCH=amd64 go test -c -o <临时文件> ./internal/platform/windows` | 测试编译通过 |
| `GOOS=linux go vet ./...` 与 `GOOS=windows go vet ./...` | 均通过 |
| `GOOS=linux CGO_ENABLED=0 go build ./...` 与 `GOOS=windows CGO_ENABLED=0 go build ./...` | 均通过 |
| `go run ./internal/cmd/apitxt -w` 与 `go run ./internal/cmd/apitxt -check` | 更新后 84 份快照核对通过 |
| `GOWORK=off CGO_ENABLED=0 go -C cmd/tan build -mod=readonly -o <临时文件> .` | 通过 |
| `go run ./cmd/tan build -C examples/trayonly-demo -o <临时目录>` 与 `codesign --verify --strict <样例.app>` | 均通过 |
| `git diff --name-only --diff-filter=ACMR -z 166d18ac HEAD -- '*.go' \| xargs -0 gofmt -l` | 无输出 |
| `git diff --check 166d18ac HEAD` | 通过 |

TDD 红灯确认了样例启动参数、公开通知 API、macOS 元数据和待授权队列、Linux 撤回、Windows tag 和启动策略的缺失。各自实现后对应测试通过。首轮未带参数调用 `apitxt` 返回 usage，随后按 `-w` 和 `-check` 完成。macOS 第一次请求授权返回拒绝，随后系统设置显示样例已允许通知，重试发送成功。

## 平台差异和推迟项

- Linux 和 Windows 完成构建、vet 与目标测试编译，真实桌面通知服务验证待做。Linux 撤回范围是本进程追踪的 D-Bus 通知，Windows 使用当前 AUMID 的 toast 历史及当前气泡，两者的自定义点击数据仅由发送进程交付。
- 双角色通用 bundle 的 Dock 启动闪现仍存在。验证覆盖了普通后台启动、Launch Services 隐藏启动和直接执行，均观察到系统先登记进程。
- iOS 与 Android 保留此前的点击 id 行为，同一发送进程可取自定义数据。重启数据恢复及撤回等待各自平台实现。
- 公开函数签名保留。增加字段后，包外无键结构体字面量须补齐字段或改用带字段名的形式。
- 分支以实施者自审验收，依据 Orca 任务要求由单一执行者完成。
