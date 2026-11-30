# T4 macOS 辅助 App 验收

工作树为 `/Users/admin/min/tango-helper-bundle`，分支为 `feat/tan-helper-bundle`，基线为 `6770a5ad`。所有提交的作者和提交者均为 `tango <903300326@qq.com>`，提交无署名尾注。分支在本地交付。

## 提交与文件范围

| 提交 | 内容 |
| --- | --- |
| `ab922eba` | 实施计划 |
| `7d93daae` | `tan` 辅助包配置、构建、签名和测试 |
| `ca7c3ba3` | `appctl` 定位与启动 API、测试和快照 |
| `1f280c38` | 菜单栏样例、图标、测试和站点指南 |

- `cmd/tan/{config.go,tan.schema.json,build.go,build_mac_helpers.go,build_mac_helpers_test.go,dev_publish.go,sign.go,sign_test.go}`
- `sys/appctl/launch*.go`、`api/go/sys_appctl.txt`
- `examples/trayonly-demo/{main.go,main_test.go,tan.json,README.md,icon.png}`，移除样例原有的两个平台启动文件
- `site/guide/{packaging,menu-tray}.md`、`site/reference/tan-json.md`
- `docs/superpowers/plans/` 下的 T4 实施计划与本报告

## 包体积与签名

在 macOS 26.6（25G72，arm64）构建并安装试验。以下体积为 `du -sk` 读数（KiB），主包独占空间为整包减辅助包。每种构建的主可执行文件和辅助可执行文件字节数相同，inode 独立。

| 构建 | 主包独占 | 辅助包 | 整个主 .app | 每份 Mach-O |
| --- | ---: | ---: | ---: | ---: |
| arm64 | 6,700 KiB | 6,696 KiB | 13,396 KiB | 6,639,968 B |
| universal | 13,708 KiB | 13,704 KiB | 27,412 KiB | 13,816,160 B |

两种架构的包内外 `plutil -lint` 和 `codesign --verify --deep --strict` 均通过。`lipo -archs` 确认通用产物的两份可执行文件都有 x86_64 和 arm64。主包签名 ID 为 `dev.tango.trayonly-demo`，辅助包为 `dev.tango.trayonly-demo.daemon`。两者图标文件经 `cmp` 确认为相同。复制品用本机 Apple Development identity 运行 `tan sign`，两个签名都有安全时间戳，深度验签通过。公证沿用原有签名后压缩主 App、提交和 stapling 的流程，嵌套包随主 App 送审。 [包元数据](/tmp/tango-t4.AtqPJNpA/package-metadata.log) · [身份签名日志](/tmp/tango-t4.AtqPJNpA/formal-signing.log)

## Dock 与角色启动

- 将 arm64 产物安装到 `~/Applications/Tray Only Demo.app` 并重新深度验签。从探针 READY 后运行 `open -g -n --env TANGO_LAUNCH_BACKGROUND=1 <辅助 App>`。T2 的探针分别以约 15 ms 和 12 ms 的间隔持续采样进程策略 4 秒和 Dock 树 5 秒。辅助进程 PID 56295 首次被读到时即为 accessory（策略 1），Dock 树在整个窗口内没有匹配项，样例日志记录 READY 时有零个 surface。 [进程采样](/tmp/tango-t4.AtqPJNpA/helper-policy.log) · [Dock 采样](/tmp/tango-t4.AtqPJNpA/helper-dock.log)
- 从运行中的主 App 经 `--start-daemon --probe-last-window` 调用 `appctl.LaunchHelper`。第二轮同时记录 Dock AXURL 和两个 ID。辅助进程 PID 81181 始终只被采到策略 1。短暂重叠的两个 Dock 条目均指向外层主包，第二个条目出现在以 `open -n` 启动主包来转发命令时，早于辅助进程注册。辅助进程关闭隐藏测试 surface 后回到零窗口。 [双向启动探针](/tmp/tango-t4.AtqPJNpA/main-to-helper-identity.log)
- 通过辅助 App 的 `--open` 驱动和菜单项 Open Window 共用的回调，主窗口 PID 82548 成功打开并在关闭后退出。T4 用命令驱动该回调，原生菜单项点击已有 T2 记录。 [样例日志](/tmp/tango-t4.AtqPJNpA/demo.log) · [T2 验收](2026-11-30-notify-data-trayonly-verification.md)

## 通知授权、名称和点击

主包和辅助包都显示 **Tray Only Demo**，系统设置的两个条目也都使用蓝底、绿色圆点的同一图标。主包条目来自 T2 的授权记录。两条同名条目通过分别切换开关并复查辅助 App 授权状态来区分。指南建议两个身份都发通知时给辅助 App 使用可区分的显示名。 [两条记录的 AX 树](/tmp/tango-t4.AtqPJNpA/settings-list-after-helper.json) · [辅助 App 图标](/tmp/tango-t4.AtqPJNpA/settings-row2-icon.png) · [主 App 图标](/tmp/tango-t4.AtqPJNpA/settings-main-on-icon.png)

辅助 App 首次启动常驻时没有授权提示。17:08:34，收到 `--send` 后，常驻 daemon PID 56295 首次调用 `RequestPermission`，`usernoted` 为辅助包 ID 请求授权。这条系统提醒由通知中心呈现，显示名为 **Tray Only Demo**。后台选择「允许」后，原进程拿到 `granted=true` 并发出两条通知。 [首次授权截图](/tmp/tango-t4.AtqPJNpA/first-permission.png) · [系统通知日志](/tmp/tango-t4.AtqPJNpA/usernoted.log)

17:16:27 关闭主 App 的通知开关期间，辅助 App PID 65147 仍返回 `granted=true` 并发送通知 `tango-18ecc7aa20ca9f58-2`。点击后由辅助进程撤回，同时主窗口 PID 65223 收到 `session-2/pane-2`。反向关闭辅助 App 开关时，请求返回 `granted=false`，样例停止发送。两次开关测试结束后均恢复测试前的开关值。 [主 App 开关关闭截图](/tmp/tango-t4.AtqPJNpA/settings-main-off-icon.png) · [样例日志](/tmp/tango-t4.AtqPJNpA/demo.log)

以下各轮都发送两条通知并实际点击第二条。四轮都在辅助包中收到原始 ID 和数据、撤回该通知，并在主窗口日志中匹配 `TARGET`。

| 点击前状态 | 通知 ID | 接收及路由 |
| --- | --- | --- |
| 只有 daemon | `tango-18ecc778a0bc82a8-2` | 已运行的 daemon 56295 → 新窗口 60166 |
| daemon 与窗口都运行 | `tango-18ecc778a0bc82a8-4` | daemon 56295 → 第二窗口实例 60841 → `sys/single` 转给窗口 60166 |
| 两者都退出 | `tango-18ecc79d9e3a1db8-2` | macOS 无参冷启动 daemon 64180 接收旧通知 → 新窗口 64183 |
| 发送后先重启 daemon | `tango-18ecc7a38a2c6820-2` | daemon 64180 发出 → 重启后的 65147 接收 → 新窗口 65223 |

第三、四轮用安装副本的辅助 App `LSEnvironment` 传递 `TANGO_LAUNCH_BACKGROUND=1`，使 macOS 自行冷启动后打开的主窗口也保持后台。添加该测试设置后重新逐层 ad-hoc 签名并深度验签。生产构建使用生成的原始 plist。点击通过 Orca 的后台通知中心辅助功能通道执行。

## 验证命令与结果

本机并行有其他测试，下列 Go 命令按需以 `GOMAXPROCS=2`、`-p 2` 或 `GOFLAGS=-p=2` 限制并发。

| 命令 | 结果 |
| --- | --- |
| `go mod download`，`TANGO_LAUNCH_BACKGROUND=1 go test ./sys/appctl/... ./examples/trayonly-demo/...` | 基线通过 |
| `go test ./cmd/tan -run 'Test(MacHelperAppsConfig\|BuildMacHelperApps\|RunSignMacHelpers)$' -count=1` | TDD 红灯。未识别 `helperApps`，旧签名流程缺少内层 App 和深度验签 |
| `go test ./cmd/tan -run '^TestConfigSchema$' -update`，`go test ./cmd/tan -run 'Test(MacHelperAppsConfig\|BuildMacHelperApps\|MacHelperAppIcon\|AdhocSignMacAppWithHelpers\|RunSignMacHelpers\|ConfigSchema)$' -count=1` | 更新 schema，打包、图标、真实 ad-hoc 签名和正式签名参数测试通过 |
| `go test ./cmd/tan/...` | 通过 |
| `go test ./sys/appctl/... -run 'Test(MainBundleFromExecutable\|HelperBundleFromExecutable\|OpenBundleArguments\|LaunchExecutableArguments)$'` | TDD 红灯，定位和启动函数尚未定义 |
| `go test ./sys/appctl/...` | 通过 |
| `go test ./examples/trayonly-demo/... -run TestParseLaunchRole` | TDD 红灯，原角色解析缺少可执行路径参数 |
| `TANGO_LAUNCH_BACKGROUND=1 go test ./examples/trayonly-demo/... ./sys/{appctl,notify,single,tray}/...` | 通过 |
| `TANGO_LAUNCH_BACKGROUND=1 go test ./...` | 全树通过 |
| `GOOS=linux go vet ./...`、`GOOS=windows go vet ./...`、`GOOS=linux go vet ./cmd/tan/...`、`GOOS=windows go vet ./cmd/tan/...` | 均通过 |
| `GOOS=linux go test -c -o <Linux 测试二进制> ./sys/appctl`、`GOOS=windows go test -c -o <Windows 测试二进制> ./sys/appctl` | 均编译通过 |
| `go run ./internal/cmd/apitxt -w`、`go run ./internal/cmd/apitxt -check` | 首次更新遇到样例文件同时移除，稳定文件集后重跑，84 份快照均通过 |
| `GOWORK=off CGO_ENABLED=0 go -C cmd/tan build -mod=readonly -o /tmp/tango-t4.AtqPJNpA/tan .` | 通过 |
| `go run ./cmd/tan build -C examples/trayonly-demo -o /tmp/tango-t4.AtqPJNpA -platform darwin/arm64,darwin/universal` | 两种产物均构建成功 |
| `ditto <产物> <安装路径>`、`plutil -lint <双 plist>`、`codesign -d --verbose=4 <主包或辅助包>`、`codesign --verify --deep --strict <主包>`、`cmp <双图标>`、`du -sk <双包>`、`stat -f '%z %i %N' <双 Mach-O>`、`lipo -archs <双 Mach-O>` | 均通过，结果见包体积与签名 |
| `tan sign -identity <Apple Development identity> <临时 App>`、`codesign --verify --deep --strict <临时 App>` | 签名与验签通过 |
| `observe-role dev.tango.trayonly-demo.daemon`、`observe-dock 'Tray Only Demo'`、`swiftc observe-dock-identity.swift -o observe-dock-identity`、`observe-dock-identity 'Tray Only Demo'` | 探针正常，直接启动和主 App 拉起均未观测到辅助 App 的 Dock 条目 |
| `orca computer get-app-state`、`wait`、`click` 与 `perform-secondary-action` | 后台采集两个系统设置条目、切换样例授权并验证通知中心点击。最初从多工作区共有目录读取遇到选择器冲突，改在 `/tmp` 运行。去掉 `wait` 不支持的截图参数，随后用有效的可访问元素重试 |
| `git diff --name-only --diff-filter=ACMR -z 6770a5ad HEAD -- '*.go' \| xargs -0 gofmt -l`、`git diff --check 6770a5ad HEAD` | 格式检查无输出，diff 检查通过 |

## 清理与推迟项

17:19:22（UTC+8）清理完成。`--remove` 删除本轮指定通知，`--clear` 清除该辅助包其余测试通知，`log show --last 25m --style compact --predicate 'process == "usernoted" AND eventMessage CONTAINS[c] "dev.tango.trayonly-demo"'` 确认系统删除。用 `--close` 和 `--quit` 正常退出两个角色，经 `pgrep` 核对无样例进程后移除 `~/Applications` 安装副本、样例 cache 和 WebKit 测试数据。证据保存在 `/tmp/tango-t4.AtqPJNpA`。

- 本机有 Apple Development identity，缺少 Developer ID Application identity。Developer ID 分发验签、真实提交公证与 stapling 留给有相应凭据的环境。
- Linux 和 Windows 完成静态验证以及无 bundle 启动参数测试的编译检查，真实桌面验收在 T5 范围。
- 本轮沿用 T2 的 30 分钟空闲 CPU 数据。需要单独构建的、更小的辅助可执行文件留待实际需求。
