# tan macOS 辅助 App 实施计划

**目标**是让菜单栏 daemon 从 macOS 登记进程时起就以 agent 身份运行，并保留在四种进程状态下从通知打开目标会话与分屏的行为。

## 文件与公开接口

| 文件 | 职责 |
| --- | --- |
| `cmd/tan/config.go`、`config_test.go`、`tan.schema.json` | 定义并验证 `macos.helperApps`，更新生成的 schema |
| `cmd/tan/build_mac_helpers.go`、`build_mac_helpers_test.go` | 生成、测试和 ad-hoc 签署嵌套 App |
| `cmd/tan/build.go`、`dev_publish.go`、`dev_test.go` | 从构建和开发发布入口生成辅助 App，在外层签名前完成内部签名 |
| `cmd/tan/sign.go`、`sign_test.go` | 正式签名涵盖 `Contents/Helpers` 下的辅助 App 和既有 CLI 程序 |
| `sys/appctl/launch.go`、`launch_darwin.go`、`launch_other.go` 及对应测试 | 定位包并启动角色。macOS 平台文件使用 `darwin && !ios`，其他平台文件使用 `!darwin || ios` |
| `api/go/sys_appctl.txt` | 更新现有稳定包的 Go API 快照 |
| `examples/trayonly-demo/{tan.json,main.go,main_test.go,launch_darwin.go,launch_other.go,README.md}` | 以嵌套 App 运行 daemon，验证角色解析和通知链路 |
| `site/guide/{packaging,menu-tray}.md`、`site/reference/tan-json.md` | 说明配置、角色启动、签名和通知授权 |
| `docs/superpowers/plans/2026-11-30-tan-helper-bundle-verification.md` | 记录提交、改动范围、验证命令、观测、清理及推迟项 |

`tan.json` 增加 `macos.helperApps` 数组。每项的 `name` 是路径和可执行文件的名称，采用 `^[A-Za-z0-9][A-Za-z0-9-]*$`。可选 `id` 默认为主 ID 加点和小写 `name`。可选 `displayName` 默认为 `<主应用名> (<name>)`。

```json
{"macos":{"helperApps":[{"name":"daemon","displayName":"Tray Only Demo Daemon"}]}}
```

在 `sys/appctl` 增加以下函数，均可在 Tango 事件循环启动前使用。

```go
func MainBundlePath() (string, error)
func HelperBundlePath(name string) (string, error)
func LaunchHelper(name string, args ...string) error
func LaunchMain(args ...string) error
```

在 macOS，`MainBundlePath` 从当前可执行路径识别普通 App 或其 `Contents/Helpers/<name>.app`，返回主 App 的绝对路径。`HelperBundlePath` 从该路径定位指定的已安装辅助包，缺失时报错。`LaunchHelper` 通过 `/usr/bin/open -n -g` 启动辅助 App，`LaunchMain` 通过 `open -n` 启动主 App，应用可用 `sys/single` 接管重复启动及参数转发。两个入口原样转交参数。继承 `TANGO_LAUNCH_BACKGROUND=1` 时，显式透传该环境变量并采用 `-g`。启动返回 Launch Services 命令的结果。

在 Windows 和 Linux，定位函数返回 `ErrUnsupported`，启动函数以 `os.Executable()` 为目标并原样传递参数，启动后回收子进程句柄。其余平台返回 `ErrUnsupported`。未打包的 macOS 可执行文件调用定位及启动函数时返回含上下文的错误。

## 打包和通知设计

- 将辅助 App 放在 `Contents/Helpers/<name>.app`。Apple 将此目录列为辅助 App 和工具的嵌套代码位置。已有 `desktopHelpers` 在同一目录下生成普通可执行文件，可与同名的 `<name>.app` 并存。 [Apple TN2206，表 3](https://developer.apple.com/library/archive/technotes/tn2206/_index.html)
- 从已构建的主程序复制每个辅助 App 的可执行文件，给每份 Mach-O 各自的文件和签名。其中包括 universal 构建的两种架构。硬链接可节省初始磁盘空间，但不同 `Info.plist`、标识和资源封印要求独立签名，硬链接无法保证签名写入隔离。单独构建可缩小辅助程序的体积，也会引入另一套构建入口和平台参数，推迟到有独立构建需求时再考虑。
- 辅助 App 的 `Info.plist` 使用独立 ID、显示名和可执行文件名，继承主版本号、最低系统版本、已生成的 macOS 图标及相应图标键。写入布尔 `LSUIElement=true`，让 Launch Services 从登记进程时起按 agent 处理。主 App 的 URL、文档和输入法注册只属于主 App。 [Apple LSUIElement](https://developer.apple.com/documentation/bundleresources/information-property-list/lsuielement)
- 内层先签，外层最后签。正式签名使用同一 identity 签辅助 App，并沿用已有的 hardened runtime 和安全时间戳。主 App entitlements 应用于外层。对 App 执行 `codesign --verify --deep --strict`。公证继续用原有 `ditto` 打包整个已签名的主 App，向 notarytool 提交后 stapling，嵌套 App 随同一次送审。 [Apple TN2206](https://developer.apple.com/library/archive/technotes/tn2206/_index.html)
- 选择由 daemon 使用辅助 App 身份发送通知。macOS 按发送应用处理授权、已送达列表和交互回调。预期系统设置里有独立条目，系统标题取辅助 App 显示名，配置图标时用辅助 App 中复制的图标，未配置时用系统默认图标。点击交给发送者身份的通知 delegate，冷启动时由系统激活同一身份。应用在无参数启动时也必须自动识别 daemon。主 App 里的通知回调仍处理已有主 ID 通知并转发读状态。实际使用的名称、图标、授权条目和冷启动 PID 在安装测试中核对。 [请求授权](https://developer.apple.com/documentation/usernotifications/asking-permission-to-use-notifications) · [处理点击](https://developer.apple.com/documentation/usernotifications/handling-notifications-and-notification-related-actions)

## 1. 构建和签名

- [ ] 增加 `TestMacHelperAppsConfig`。覆盖缺省配置、两个有效 helper、大小写重复名称、目录穿越、无效 ID、显式 ID 与主 ID 冲突、显式 ID 与另一个 helper 的默认 ID 冲突、仅空白显示名。断言报错指向 `macos.helperApps`。
- [ ] 增加 `TestBuildMacHelperApps`。用临时主包和二进制构建两个 helper。断言布局、可执行位、内容一致而 inode 独立、最小版本、两个版本字段、默认及显式 ID、布尔 `LSUIElement`，以及图标存在和缺省两种输出。检查主包元数据和既有的 raw helper 文件，确认 URL、文档等注册仅出现在主包。
- [ ] 扩展 `TestRunSignMacHelpers`，并增加 ad-hoc 入口测试。通过假 codesign 断言每个内层先签，外层最后签，正式签名只给外层传主 entitlements，验证用 `--deep --strict`，内层签名失败则不进入外层签名及公证。加入真实 macOS 签名测试，用最小原生 fixture 验证整个嵌套包并检查两个签名 identifier。
- [ ] 先运行 `go test ./cmd/tan -run 'Test(MacHelperAppsConfig|BuildMacHelperApps|.*Sign.*Helpers|.*Adhoc.*Helper|ConfigSchema)$'` 捕捉缺失行为。配置在 `MacOS` 内追加 `HelperApps []MacHelperApp`。使用现有 plist 编码器和复制函数，生成 helper 后签名，再调用现有外层签名。开发发布复用同一生成函数，使用已暂存的可执行文件路径。自动构建报错沿用各入口现有的输出清理。
- [ ] 用 `go test ./cmd/tan -run '^TestConfigSchema$' -update` 更新 schema。用 `go test ./cmd/tan/...` 验证 CLI、开发发布和打包，再提交构建与签名改动。

## 2. 运行时定位与启动

- [ ] 增加 `TestMainBundleFromExecutable`，断言含空格、移动后的主包路径、嵌套辅助包路径、非辅助目录内的独立 .app 和裸二进制各自的行为。用 `TestHelperBundleFromExecutable` 覆盖现有、缺失及非法 helper 名、从主 App 和辅助 App 进程指向同一包。用 `TestOpenBundleArguments` 断言两种角色的前后台、环境和包含空格／非 ASCII 字符的参数。用 `TestLaunchExecutableArguments` 检查直接启动保留参数顺序和边界，并处理启动失败。
- [ ] 用 `go test ./sys/appctl/... -run 'Test(MainBundleFromExecutable|HelperBundleFromExecutable|OpenBundleArguments|LaunchExecutableArguments)$'` 取得红灯，随后实现四个接口。定位使用当前可执行路径解析已知包布局。只有直接位于主包 `Contents/Helpers` 内的 `.app` 才回溯为该主包。
- [ ] 运行 `go test ./sys/appctl/...`。用 `go run ./internal/cmd/apitxt -w` 更新快照后以 `go run ./internal/cmd/apitxt -check` 核对。提交运行时改动。

## 3. 样例与指南

- [ ] 扩展 `TestParseLaunchRole`，覆盖主程序无参默认 `window`、helper 可执行文件无参默认 `daemon`、helper 只有操作参数时保留参数、Linux/Windows 显式 `daemon`。保留通知数据往返测试，替换样例旧的 macOS 参数构造测试。
- [ ] 先运行 `go test ./examples/trayonly-demo/... -run TestParseLaunchRole` 捕捉角色缺失。为样例声明 `daemon` 辅助 App，macOS 上通过辅助包的固定可执行文件名识别无参 daemon。现有 `single.Claim` 键继续区分进程角色。daemon 点击后撤回并通过 `LaunchMain` 发送原始目标，菜单打开窗口也走同一入口。主 App 需要 daemon 时调用 `LaunchHelper`。对原主 bundle 发送的旧通知，主 App 接收点击及撤回，再转发读状态。
- [ ] 更新样例 README、打包指南、菜单栏指南及配置参考，说明角色默认值、显式参数、子包标识、图标、合适的签名方式、独立授权和两个启动方向。运行 `go test ./examples/trayonly-demo/... ./sys/{appctl,notify,single,tray}/...` 后提交。

## 4. 安装验收

- [ ] 运行 `go run ./cmd/tan build -C examples/trayonly-demo -o <临时输出>`，用 `plutil -lint`、`codesign -d --verbose=4` 和 `codesign --verify --deep --strict` 检查 plist、双 ID 和签名。用 `ditto` 复制样例到 `~/Applications/Tray Only Demo.app`，对复制品再验签。
- [ ] 使用 T2 的 `observe-role.swift` 和 `observe-dock.swift` 方法，在启动前让 `NSRunningApplication` 和 Dock AX 探针发出 READY。分别采样 helper ID、显示名及窗口 App 名。用后台 Launch Services 启动辅助包，并通过主 App 命令路径再次启动，确认观察到 helper PID、没有 regular 策略及 Dock 条目。对照以原 T2 的测量为基线。探针日志记载采样间隔、时段、PID 和条目状态。 [T2 验收](2026-11-30-notify-data-trayonly-verification.md)
- [ ] 所有命令行样例启动传 `TANGO_LAUNCH_BACKGROUND=1`。用原生通知中心的后台 AX 通道授权和点击，对以下四种状态各发送两个通知、点第二个，保留同一 id 和 `session-2/pane-2` 从发送到点击、撤回、窗口 TARGET 的证据。
  - 仅 daemon 运行，现有 daemon 接收，主窗口打开。
  - 两个角色都运行，现有 daemon 接收，主窗口经 `sys/single` 收到目标。
  - 两个角色都退出，macOS 无参重启 helper，helper 收到旧通知数据并打开主窗口。
  - 发送后重启 daemon，新的 helper PID 读取原 id 和数据、撤回并打开主窗口。
- [ ] 核对系统设置中的辅助应用通知条目、显示名、图标和授权状态。用 `--remove`、`--clear` 及 `usernoted` 日志观察撤回。记录菜单打开窗口、daemon 启动时零窗口及关闭窗口后的进程行为。本轮沿用 T2 的 30 分钟空闲采样。
- [ ] 清理本轮通知，退出窗口和 daemon，核对 PID 均已退出，移除本轮安装及临时探针 App。将日志移至任务专用临时目录。报告如实写明需要用户批准的系统权限或机器签名凭据限制。本机发现一个 Apple Development identity，可尝试真实正式签名路径，Developer ID 与公证资格以本机实际可用凭据为准。

## 5. 整体验证与交付

- [ ] 运行 `TANGO_LAUNCH_BACKGROUND=1 go test ./...`、`go test ./cmd/tan/...`、`GOOS=linux go vet ./...`、`GOOS=windows go vet ./...`，并对 `./cmd/tan/...` 单独跨平台 vet。运行 `GOWORK=off CGO_ENABLED=0 go -C cmd/tan build -mod=readonly -o <临时文件> .`。
- [ ] 运行 `go run ./internal/cmd/apitxt -check`、`git diff --name-only --diff-filter=ACMR -z 6770a5ad HEAD -- '*.go' | xargs -0 gofmt -l` 和 `git diff --check 6770a5ad HEAD`。
- [ ] 对照工作树、分支和全部提交，核验提交的作者与提交者均为 `tango <903300326@qq.com>`、无署名尾注。提交验收报告，附分支和功能提交、文件范围、全部验证结果和推迟项。使用 Orca `worker_done` 交付分支和报告。
