# T7 macOS 终端 Shell 拼音输入复查

2026-11-30，使用 Tango `examples/terminal`、本机原生渲染器和 `/bin/zsh` 的交互式行编辑。基线为 `d24178bd`，M3 对照为 `feat/terminal-m3` 的 `3bed9c93`。两个诊断二进制的 `go version -m` 均确认了相应提交。

## 结论

两个版本在 `t6>` 提示符下均能用百度拼音和 Tango Pinyin 中文模式输入 `nihao`，按空格提交一次“你好”。AppKit 回调上交了组字与提交事件，写端记录到一次 UTF-8 提交，zsh 在命令行回显“你好”。本次定位到一种能产生相似 ASCII 现象的测试操作差异。以指定窗口为目标的逐键注入有时让 AppKit 直接提交 ASCII，同一窗口持续在前台时，向桌面发原生键码可以正常组字。M2 归档缺少发生旧现象时的投递模式、前台 PID 和 AppKit 回调记录，无法追溯那一轮的确切触发条件。

交付分支为 `fix/terminal-shell-ime`。本报告所在提交是该分支的交付提交，变更范围为 `docs/specs/terminal-shell-ime.md`。前台诊断的日志观测和输入测试使用 Go overlay，相关脚本与证据归档在 `/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/`。

## 前台实测

通过 `TISCopyCurrentKeyboardInputSource` 核对输入源，用 Orca Cua Driver 的原生 `press_key` 和 `scope: desktop` 向前台诊断窗口发送 `n i h a o Space`。zsh 使用隔离的 `ZDOTDIR`、UTF-8 locale 和 `t6>` 提示符。用 Go overlay 在 AppKit 按键入口、组字及文本回调、PTY 写端记录日志。提交前后截图仅抓取诊断窗口。

| 版本 | 输入源 | 原生回调及 PTY 记录 | 窗口证据 |
| --- | --- | --- | --- |
| `d24178bd` | `com.baidu.inputmethod.BaiduIM.pinyin` | `ni'hao` → 提交 `你好` → 写入 `你好` 一次 | 提交截图（`/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/baseline-baidu-commit.png`） · 日志第 29 行起（`/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/baseline-native.log`） |
| `d24178bd` | `com.tangoui.inputmethod.example.zh` | `nihao` → 提交 `你好` → 写入 `你好` 一次 | 组字截图（`/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/baseline-tango-preedit.png`） · 提交截图（`/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/baseline-tango-commit.png`） · 日志第 14 行起（`/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/baseline-native.log`） |
| `3bed9c93` | `com.baidu.inputmethod.BaiduIM.pinyin` | `ni'hao` → 提交 `你好` → 写入 `你好` 一次 | 提交截图（`/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/m3-baidu-commit.png`） · 日志（`/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/m3-native.log`） |
| `3bed9c93` | `com.tangoui.inputmethod.example.zh` | `nihao` → 提交 `你好` → 写入 `你好` 一次 | 提交截图（`/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/m3-tango-confirmed.png`） · 日志（`/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/m3-tango-native.log`） |

基线上的投递对照使用相同的 zsh 窗口。`delivery_mode: foreground` 逐键指定窗口时，输入源查询仍显示百度拼音，Tango 收到了五个原生键码，三个键生成了 ASCII 提交 `n`、`i`、`a` 并写入 PTY。这次没有组字回调。切换到持续前台的桌面键码路径后，同一窗口和百度拼音成功组字。该试验复现了原现象的 ASCII 直入路径，具体字符为 `nia`。对照截图（`/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/baseline-shell-preedit.png`） · 日志第 1 行起（`/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/baseline-native.log`）

测量结束后确认诊断窗口、应用和对应 zsh 子进程均退出，输入源恢复到百度拼音，前台恢复到原 Orca 进程。`agent-progress` 已发布前台解除通知。

## 输入路径与无头对照

- macOS 画布在焦点处启用文本输入后，会先将未被快捷键拦截的原生按键交给 `interpretKeyEvents:`。IME 的 `setMarkedText:` 生成 `Composition`，`insertText:` 生成 `TextInput`。`Runner.HandleEvent` 此后才选择终端输入快路径。 [画布按键](../../internal/platform/darwin/canvas_view.go#L260) · [IME 回调](../../internal/platform/darwin/canvas_view.go#L438) · [Runner](../../ui/runner.go#L208)
- 终端在主屏与备用屏都根据组件焦点请求文本输入和报告光标坐标。`ViewW.fastEvent` 将组字及其提交交给帧处理，`ViewW.collect` 消费 `EventsFor` 并用 `CompositionFor` 获取预编辑字符串。`TextFor` 是读取提交文本的通用接口，这里用有序事件保留组字、按键和提交的顺序。应用光标、键盘及焦点上报模式会改变对应协议字节。括号粘贴标记仅由粘贴路径生成，IME 提交直接编码为 UTF-8。 [终端输入](../../ui/terminal/view.go#L250) · [光标](../../ui/terminal/paint.go#L482) · [VT 编码](../../ui/terminal/vt/keys.go#L225)
- `TestT7CompositionAcrossTerminalModes` 通过 `ui.Driver` 给两个版本注入同一序列，对照 zsh 主屏加括号粘贴和 Vim 备用屏加应用光标、应用键盘、括号粘贴及焦点上报。两者都启用文本输入，绘制 `nihao` 预编辑，吸收组字期间的 Space，按顺序发送 `你好\r`，随后继续在下一帧前发送普通字符 `x`。Vim 配置在字节流开头另有预期的 `ESC  I` 聚焦上报。 [测试源码（`/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/mode_test.go`） · 基线输出（`/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/baseline-targeted.log`） · M3 输出（`/Users/admin/min/outputs/agent-terminal-design/archive/t7-shell-ime/m3-targeted.log`）

## 验证结果

| 命令 | 结果 |
| --- | --- |
| `go test ./ui/terminal/... -count=1` | 基线 terminal、VT 通过 |
| `go test ./ui/terminal/... -count=1`（加入常规回归测试后） | 在 `d24178bd` 的产品代码上通过，直接运行 [TestCompositionAcrossTerminalModes](../../ui/terminal/input_fastpath_test.go) |
| `go test -overlay <版本>-test.json ./ui/terminal -run 'TestT7CompositionAcrossTerminalModes\|TestTerminalEvents\|TestProtocolInputRouting' -count=1 -v` | 基线与 M3 通过，协议测试仅存在于 M3 |
| `go build -overlay <版本>-build.json -o <版本> ./examples/terminal` | 两个诊断二进制均构建成功并完成前台测试 |
| `git ls-files -z '*.go' \| xargs -0 gofmt -l` | 无输出 |
| `GOOS=linux go vet ./...` | 通过 |
| `GOOS=windows go vet ./...` | 通过 |
| `go run ./internal/cmd/apitxt -check` | 84 个 golden 文件均匹配 |
| `cd cmd/tan && GOWORK=off CGO_ENABLED=0 go build -mod=readonly -o /tmp/tango-shell-ime.5CsyYP/tan .` | 通过 |

复跑 overlay 测试时，从证据目录运行 `python3 prepare.py /Users/admin/min/tango-shell-ime baseline`，或传入 `/Users/admin/min/tango-term-m3 m3`，然后从对应工作树用该目录生成的 JSON 路径运行表中的命令。首次诊断测试的 Vim 断言漏计焦点上报，加入该协议字节后两版均通过。

## 推迟项

- 复焦测试期间前台切到了其他应用，缺少一次受控的 shell 未提交组字失焦再复焦结果。真实 Vim 对照沿用 M2 报告的正例，本轮 Vim 对照使用无头事件注入。 [M2 Vim 记录](terminal-m2-foreground.md#拼音输入)
- 原按键快路径的帧前交付断言通过。本次交付仅含报告，未重测墙钟按键延迟，计时留给独占前台的性能会话。
