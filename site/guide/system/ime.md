# ime：系统输入法

`ime` 让 Tango 应用作为系统输入法运行：系统把用户在任意应用里的按键交给你的 Go 代码，你决定显示什么组字、提交什么文字。拼音引擎、候选窗样式、设置界面由应用自己实现，`ime` 负责对接各平台的输入法框架。

<!-- go-use: ime.Serve -->
```go
import "github.com/tangoui/tango/sys/ime"
```

::: warning 实验性
`sys/ime` 处于实验层，后续版本可能有不兼容的改动。macOS（InputMethodKit）和 Windows（TSF）在真机上验证过；Linux 的 IBus 和 Fcitx5 只在 CI 的无界面会话里测过，GNOME、KDE 真实桌面尚未验证。
:::

## 用法

在 `OnReady` 里调用一次 `Serve`。所有回调都在主线程执行。

<!-- go-imports: github.com/tangoui/tango/sys/ime log github.com/tangoui/tango -->
<!-- go-params: app *tango.App -->
<!-- snippet -->
```go
app.OnReady(func() {
	err := ime.Serve(app, ime.Handler{
		Key: func(s *ime.Session, k ime.Key) bool {
			if k.Text == "" || k.Ctrl || k.Alt || k.Meta {
				return false // 交还给客户端应用
			}
			s.SetComposition(k.Text, 1) // 组字（未上屏文字）
			return true
		},
		Deactivate: func(s *ime.Session) { s.SetComposition("", 0) }, // 失焦时丢弃组字
	})
	if err != nil {
		log.Fatal(err)
	}
})
```

完整示例见 [examples/inputmethod](https://github.com/tangoui/tango/tree/main/examples/inputmethod)：一个玩具拼音输入法，同一份代码在三个平台运行，演示单击 Shift 切换中英文、模式与菜单、候选窗与鼠标点选。

## API 摘要

| 名字 | 说明 |
|---|---|
| `Serve(a, Handler) error` | 启动输入法宿主。同一进程只能调用一次（再次调用返回 `ErrServing`），平台不支持时返回 `ErrUnsupported` |
| `Handler.Key` | 必填。按键到达时调用，返回 true 表示吞掉该键 |
| `Handler.Activate` / `Deactivate` | 会话获得、失去输入焦点 |
| `Handler.CommitComposition` | 系统要求立即结束组字 |
| `Handler.End` | 会话结束时调用一次，用于释放候选窗等每会话状态；可能不经过 `Deactivate` 直接到达 |
| `Handler.Modifier` | 修饰键按下、松开（`ModifierKey.Code` 区分左右，如 `ShiftLeft`），可据此实现单击 Shift 切换中英文 |
| `Handler.ModeChanged` / `Menu` / `MenuClicked` | 用户在系统菜单里切换模式；输入法菜单的内容与点击 |
| `Handler.CandidateSelected` | 用户在候选面板里点选了第几个候选 |
| `SetMode(a, id)` / `CurrentMode(a)` | 切换、读取全局输入模式（模式在 `tan.json` 声明） |
| `SystemDrawsCandidates()` | 候选窗是否由系统面板绘制（Linux 为 true） |
| `Session.SetComposition(text, cursor)` | 设置组字，`cursor` 按字符计；空串清除 |
| `Session.Commit(text)` | 上屏文字并清除组字 |
| `Session.SetCandidates(list, selected)` / `SelectCandidate(i)` | 设置候选列表；自绘候选窗被点选时转交给 `CandidateSelected` |
| `Session.Caret()` | 光标所在矩形，用于摆放自绘候选窗 |
| `Session.ClientApp()` | 客户端应用标识 |

回调里的 panic 交给 `tango.Options.OnPanic`，进程不会因此退出；`Key` 或 `Modifier` panic 时按键交还客户端应用。

## 平台

| 平台 | 承载方式 | 候选窗 |
|---|---|---|
| macOS | InputMethodKit，应用打包成输入法包 | 应用自绘，通常用 [`KindOverlay`](/guide/window) 浮层 |
| Windows | 通用 TSF 桥接 DLL 加载进各客户端进程，经命名管道与 Go 宿主通信 | 应用自绘，`KindOverlay` 浮层 |
| Linux | IBus 引擎和 Fcitx5 插件 | IBus/Fcitx5 系统面板，用 `SetCandidates` 提交候选 |

打包与安装（`tan.json` 的 `inputMethod`、macOS 需注销重登、Windows 机器级安装、Linux deb/rpm）见 [打包：系统输入法](/guide/packaging#系统输入法)。
