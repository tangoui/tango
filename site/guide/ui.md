# 自绘 UI（实验性）

除了 WebView，TanGo 还可以用纯 Go 画界面：`github.com/tangoui/tango/ui` 是一个即时模式 API + 保留式场景的 UI 库，自带一套组件（按钮、表单、表格、日期选择、树、弹层……），`uihost` 把它放进原生窗口。不需要 HTML、JS，也不需要 WebView 进程。

::: warning 实验性
- 桌面自绘窗口已在 macOS 实机验证。Windows 和 Linux 有 CI 冒烟覆盖。iOS 在模拟器和一台 iPhone 12 Pro 上测过，Android 在模拟器上测过。 [平台支持](/guide/platforms)
- Apple Silicon macOS 默认用原生 Core Animation 图层。在默认的 `ui.ContentGeneral` 窗口里，非修饰键按下、文字提交或输入法组合会触发单向切换到 Metal。`ui.RunnerOptions{Content: ui.ContentData}` 适合列表、表格和仪表盘，用键盘浏览时保留原生图层。两种窗口在连续六帧绘制耗时超过 8 ms 或连续六帧全窗口软件回退时也会切换到 Metal。
- Intel Mac、Windows、Linux、iOS 和 Android 的完整自绘窗口或页面默认走 GPU（Metal、Direct3D 11、OpenGL 或 OpenGL ES），设备不可用时回退到 CPU。macOS 文字引擎默认只编译 CoreText，添加 `-tags tango_gotext` 可恢复 go-text 路径。
:::

## 打开一个自绘窗口

```go
package main

import (
    "github.com/tangoui/tango"
    "github.com/tangoui/tango/ui"
    "github.com/tangoui/tango/ui/layout"
    "github.com/tangoui/tango/uihost"
)

var name = ui.NewSignal("")
var clicks = ui.NewSignal(0)

func page(c *ui.Context) {
    ui.Column(c, func() {
        ui.Title(c, "你好，TanGo", 3)
        ui.Input(c, name)
        if ui.Button(c, "点我").Clicked() {
            clicks.Update(func(n int) int { return n + 1 })
        }
        ui.Textf(c, "点了 %d 次", clicks)
    }, layout.Gap(12))
}

func main() {
    app := tango.New(tango.Options{Name: "UI Demo", ID: "com.example.uidemo"})
    app.OnReady(func() {
        uihost.Open(app, uihost.Options{Surface: tango.SurfaceOptions{
            Title: "UI Demo", Width: 800, Height: 600, Resizable: true,
        }}, page, ui.RunnerOptions{})
    })
    app.Run()
}
```

页面函数在 UI 线程上构建响应式作用域。首次构建后，信号变化时重新构建读取该信号的作用域。通过 `Clicked()`、`Changed()` 等方法处理交互。没有事件、动画或输入时不出帧。页面函数和 `Runner` 回调默认在应用主线程上运行。见下文[后台数据与线程](#后台数据与线程)。

更完整的例子：`examples/ui-window`（表单、表格、对话框、主题切换、中文输入法）、`examples/ui-gallery`（全部组件）。

## 绑定与监听信号

共享状态用 `ui.NewSignal` 创建，当前作用域的局部状态用 `ui.UseSignal(c, initial)` 创建。钩子在作用域内保持固定调用顺序，无条件调用。`Get(c)` 读取当前构建的值并记录依赖，`Peek()` 读取最新值而不记录依赖。`Set`、`Update` 和 `Notify` 发布变化并唤醒订阅窗口。避免在构建中无条件写信号。

### 绑定已有控件的属性

现有标签的内容变化可以用 `ui.TextOf(c, fn)`，格式化文字可以用 `ui.Textf(c, format, args...)`。格式化参数可传普通值、`Signal`、`Computed` 或 `Field`。用 `Label.ColorOf(fn)` 和 `Box.BgOf(fn)` 绑定前景色和背景色。绑定回调只读数据。信号变化会更新对应属性，文字尺寸改变时会申请布局。节点的增删和分支切换由作用域处理。

```go
import "github.com/tangoui/tango/ui"

var title = ui.NewSignal("文档")
var count = ui.NewSignal(0)

func titleBar(c *ui.Context, label *ui.Signal[string]) {
    ui.TextOf(c, func() string { return label.Get(c) })
}

func scopedPage(c *ui.Context) {
    ui.Comp(c, titleBar, title)
    ui.Scope(c, "counter", func() {
        if ui.Button(c, "增加").Clicked() {
            count.Update(func(n int) int { return n + 1 })
        }
        ui.Progress(c, float64(count.Get(c)))
    })
}
```

`Scope` 用稳定键建立独立的响应式作用域。`Comp` 在可比较属性、依赖和继承环境均未变化时，还能跨父作用域的构建保留输出。显式传入会变化的属性，或在子作用域内读取信号。参见 [v1.0 迁移指南](/guide/migrate-v1)。

### 用 Field 绑定结构体字段

<!-- go-imports: github.com/tangoui/tango/ui -->
```go
type profile struct {
    Name  string
    Email string
}

var form = ui.NewSignal(profile{Name: "小林"})
var profileName = ui.Field(form, func(p *profile) *string { return &p.Name })

func profilePage(c *ui.Context) {
    ui.Input(c, profileName)
}
```

父信号应持有值类型结构体，选择器须返回传入结构体内部的固定字段地址。同一父信号的同一字段复用同一个信号。动态列表元素用 `ui.Collection` 或每项一个信号。输入控件把编辑写回父信号，每次写入都会复制整个父值，因此大型切片、map 和文档数据应由独立信号或集合持有。

对于可比较的字段，值变化时才通知订阅者，指针字段比较的是指针值。切片和 map 等不可比较字段随父值的每次发布通知，它们只复制描述符，底层数据仍共享。原地修改后需要同步访问并显式发布（`Set` 新值或 `Notify`）。

同一父信号的多个字段可以在一次 `Update` 中提交。

<!-- go-context: 3 -->
```go
func clearProfile() {
    form.Update(func(p profile) profile {
        p.Name = ""
        p.Email = ""
        return p
    })
}
```

表单也可以先绑定零值，等数据加载完成或打开对话框时再初始化。

<!-- go-imports: github.com/tangoui/tango/ui -->
<!-- go-context: 3 -->
```go
var draft = ui.NewSignal(profile{})
var draftName = ui.Field(draft, func(p *profile) *string { return &p.Name })

func loadDraft(name, email string) {
    draft.Set(profile{Name: name, Email: email})
}
```

### 用 Watch 监听变化

<!-- go-imports: github.com/tangoui/tango/ui -->
<!-- go-context: 3 -->
```go
func watchProfile(c *ui.Context, onRename func(newName, oldName string)) {
    ui.Watch(c, profileName, onRename)
}
```

按固定顺序调用 `Watch`，使其在每次构建时都处在相同的位置。它接受信号和计算值，包括 `Field` 返回的信号。首次构建只记录初值，之后在帧提交后按版本变化调用回调。同帧多次写入只调用一次，旧值为上次回调的值或首次记录的值。监听集合时先用 `UseComputed` 派生需要的值。

## 组件库

组件以 Ant Design 6.7 和 Ant Design Pro v6 为设计基线实现，Element Plus 主题对照 Element Plus 2.14.8，shadcn 主题对照 shadcn/ui v4，Arco 主题对照 Arco Design React 2.66.20（见 [设计基线](https://github.com/tangoui/tango/blob/main/docs/design-baseline.md)）。每个组件只有一个公开入口，按通用、布局、导航、数据录入、数据展示、反馈、AI 对话、图表和移动端分组。每个组件的文档和在线示例见 [组件](/components/)，静态截图见 [组件截图目录](/components/screenshots)。

编写新组件的约定（文件命名、节点与保留状态、布局、主题令牌、绘制、焦点与输入法、浮层、测试）在仓库的 [ui/AUTHORING.md](https://github.com/tangoui/tango/blob/main/ui/AUTHORING.md)。

### 链式调用怎么收尾

组件按画法分三类，收尾方式不同：

| 类型 | 写法 | 组件 |
| --- | --- | --- |
| 直接画 | 调用即画，修饰器链在帧末生效；`Clicked()`、`Changed()` 等查询放在链尾 | `Button`、`Input`、`Select`、`Switch`、`Text`、`Tag`、`Badge` 等大多数组件 |
| 带内容 | 以 `.Body(func(){...})` 结尾，修饰器写在 `Body` 之前 | `Card`、`Form`、`Modal`、`Drawer`、`Space`、`ConfigProvider` 等 |
| 配置后画 | 必须以 `.Show()` 结尾，**漏写不会画出任何东西** | `Tabs`、`Table`、`Menu`、`Steps`、`Pagination`、`Breadcrumb`、`Tree`、`VirtualTree`、`Timeline`、`Collapse`、`Carousel`、`Alert`、`Result`、`Skeleton`、`Tour`、`Anchor`、`BackTop`、`PageHeader`、`Listy`、`Masonry`、`Dock`，以及 `ProTable`、`ProForm`、`ProList` 等 Pro 组件和 `ui/chart` 的图表 |

`Result`、`Skeleton`、`CheckCardGroup` 既可用 `Show()` 也可用 `Body(...)` 收尾。

```go
import "github.com/tangoui/tango/ui"

var tab = ui.NewSignal("home")
func builders(c *ui.Context) {
    items := []ui.TabItem{{Key: "home", Label: "Home"}}
    ui.Tabs(c, tab, items).Show()
    ui.Card(c, "Stats").Body(func() { ui.Text(c, "42") })
    if ui.Button(c, "Save").Primary().Clicked() {
        // Handle the click.
    }
}
```

用 `tan dev`（或 `-tags tango_dev`）运行时，第三类组件创建后到这一轮构建结束都没调用 `Show()`，会在日志里打印一次组件类型和调用位置，例如 `tango/ui: TabsW created at main.go:42 is never shown; end the chain with .Show()`。发布构建不做这项检查。`ui/chart` 的图表暂不在检查范围内。

状态色可以写字符串，也可以用常量：`ui.StatusSuccess`、`ui.StatusInfo`、`ui.StatusWarning`、`ui.StatusError`、`ui.StatusProcessing`。常量能补全，拼错会在编译时报错。

组件的保留状态按创建顺序认身份。列表行会增删时，把每一行包在 `ui.Key(c, 行的稳定 ID, func(){...})` 里，否则输入框、展开状态等可能跑到相邻行上。

### AI 对话组件

从 [BubbleList 消息流演示](/components/bubblelist) 可以试玩消息气泡、输入框和模拟流式回复。其余组件见侧栏「AI 对话」，包括会话列表、工具调用和权限确认。这些组件只负责界面；应用自行接入模型或后端。

### 大数据量组件

大量数据用带稳定键的 `ui.Collection[K, V]`。它的 `Insert`、`Update`、`Patch`、`Remove`、`Move`、`Reset` 和 `Batch` 方法发布对应的编辑。`ListOf`、`TableOf`、`BubbleListOf`、`MasonryOf`、`TreeOf`、`TreeSelectOf`、`VirtualTreeOf`、`VirtualSelectOf` 与 `TransferOf` 等组件入口接收集合或视图，头像组使用 `ItemsOf`。少量选项可以用切片信号，修改后发布变化。

```go
import "github.com/tangoui/tango/ui"

var messages = ui.NewCollection(ui.Entry[int, string]{Key: 1, Val: "你好"})

func appendMessage(id int, message string) {
    messages.Insert(-1, id, message)
}

func messageList(c *ui.Context) {
    ui.ListOf(c, messages, func(key int, text string) {
        ui.Text(c, text)
    }).Height(240).Virtual().ItemHeight(32).Show()
}
```

- `AutoComplete`、`Mentions`、`Command`、`Cascader`、`CascaderPanel` 用 `Virtual(bool)` 显式开关虚拟化。
- `List`、`ProList`、`Conversations` 用 `Height(float32)` 加 `Virtual()` 限制渲染范围。`List` 还可设 `ItemHeight` 或 `EstimatedItemHeight`。
- `ProTable`、`EditableProTable`、`CellEditorTable`、`RowEditorTable` 用 `ScrollY(float32)` 加 `Virtual()` 虚拟化表体，`ProTable` 可设 `RowHeight(float32)`。

## 主题

`ui/theme` 提供 `theme.AntDesign()`（默认）、`theme.ElementPlus()`、`theme.Shadcn()` 和 `theme.Arco()`。四套主题都支持深色、主色和紧凑尺寸。下面的窗口使用深色 Arco 主题和自定义主色。

```go
import (
    "github.com/tangoui/tango"
    "github.com/tangoui/tango/ui"
    "github.com/tangoui/tango/ui/theme"
    "github.com/tangoui/tango/uihost"
)

func themedWindow(app *tango.App, opts uihost.Options, page func(*ui.Context)) (*ui.Runner, *tango.Surface, error) {
    t := theme.Arco(theme.Dark(), theme.WithPrimary(theme.Hex("#13c2c2")))
    return uihost.Open(app, opts, page, ui.RunnerOptions{Theme: t})
}
```

语义色由一个主色按各自设计系统的算法派生。Arco 的小、中、大控件高度为 28、32、36 px，使用 `theme.Compact()` 时为 24、28、32 px。组件页的在线示例可切换到 Arco Design 并勾选深色。 [组件截图目录](/components/screenshots)

`theme.Shadcn()` 另外接受 `theme.ShadcnOptions`，可以和通用选项混用：

<!-- go-imports: github.com/tangoui/tango/ui/theme -->
<!-- snippet -->
```go
theme.Shadcn()                                                  // 浅色 neutral 灰阶，圆角 10 px
theme.Shadcn(theme.Dark())                                      // 深色
theme.Shadcn(theme.ShadcnOptions{Base: "zinc", Radius: 8})      // 换基础灰阶和圆角
theme.Shadcn(theme.ShadcnOptions{Color: "blue"}, theme.Dark())  // 叠加 shadcn/ui 的颜色主题
```

| 字段 | 含义 |
|---|---|
| `Base` | 基础灰阶：`neutral`（默认）、`stone`、`zinc`、`mauve`、`olive`、`mist`、`taupe`；v4 已移除的 `slate`、`gray` 保留 v3 的颜色 |
| `Radius` | 对应 shadcn 的 `--radius`，单位 px，默认 10；卡片用 Radius+4，对话框用 Radius，按钮和输入框用 Radius−2 |
| `Color` | 叠加 shadcn/ui v4 的颜色主题（`blue`、`amber` 等，见 `theme.ShadcnColors`），影响主色、次要色、图表色和侧边栏主色 |
| `Primary` | 用品牌色替换默认的近黑（深色模式下近白）主色，焦点环随之变化；同时设置时优先于 `Color` |
| `Dark` / `Compact` | 与 `theme.Dark()` / `theme.Compact()` 相同 |

shadcn 主题的颜色与 shadcn/ui 公布的 CSS 变量一致，`t.Shadcn` 保留这些原始值，`t.CSSVars()` 按同名变量导出。

### 跟随系统深浅色与语言

`uihost.Open` 默认（`Options` 零值、不传 `RunnerOptions.Theme`）让窗口跟随系统：按系统深浅色生成主题，用户切换外观时自动换成对应主题；组件内置文案（确定、取消、分页……）跟随 `i18n.Locale()`，语言变化时重绘。

```go
import (
    "github.com/tangoui/tango"
    "github.com/tangoui/tango/ui"
    "github.com/tangoui/tango/ui/theme"
    "github.com/tangoui/tango/uihost"
)

func systemWindow(app *tango.App, page func(*ui.Context)) (*ui.Runner, *tango.Surface, error) {
    return uihost.Open(app, uihost.Options{
	Surface:          tango.SurfaceOptions{Title: "Demo", Width: 960, Height: 640},
	Theme:            uihost.ThemeSystem, // 默认；ThemeLight / ThemeDark 固定深浅；ThemeFixed 用 RunnerOptions.Theme
	AccentFromSystem: true,               // 系统强调色作为主色
	Flavor: func(dark bool, accent *theme.Color) *theme.Theme { // 可选，默认 Ant Design
		opts := []theme.Option{}
		if dark {
			opts = append(opts, theme.Dark())
		}
		if accent != nil {
			opts = append(opts, theme.WithPrimary(*accent))
		}
		return theme.ElementPlus(opts...)
	},
	Customize: func(t *theme.Theme) { t.Radius = 8 }, // 可选，每次生成后改令牌
	Locale:    uihost.LocaleSystem,                    // 默认；LocaleFixed 不改 ui 的默认语言
}, page, ui.RunnerOptions{})
}
```

| 模式 | 行为 |
|---|---|
| `ThemeSystem`（默认） | 跟随系统深浅色（开了 `AccentFromSystem` 也跟随强调色） |
| `ThemeLight` / `ThemeDark` | 固定浅色 / 深色，仍使用 `Flavor`、`Customize`、`AccentFromSystem` |
| `ThemeFixed` | 完全使用 `RunnerOptions.Theme`，不跟随；`Theme` 为零值但传了 `RunnerOptions.Theme` 时也按此处理 |
| `LocaleSystem`（默认） | 打开窗口和 `i18n.Locale()` 变化时调用 `ui.SetDefaultLocale`，没有对应语言包时用英文 |
| `LocaleFixed` | 不改 ui 的默认语言 |

运行中手动换主题时，先关掉跟随，否则下一次系统切换会被视为冲突：

```go
import (
    "github.com/tangoui/tango"
    "github.com/tangoui/tango/ui"
    "github.com/tangoui/tango/ui/theme"
    "github.com/tangoui/tango/uihost"
)

func setTheme(app *tango.App, r *ui.Runner) {
app.Post(func() { // FollowSystemTheme 在主线程调用
	uihost.FollowSystemTheme(r, false)
	r.Post(func() { r.SetTheme(theme.ElementPlus()) }) // SetTheme 在窗口的 UI 线程调用
})
// 回到跟随系统（立即应用当前外观）
app.Post(func() { uihost.FollowSystemTheme(r, true) })
}
```

忘了关也不会被覆盖：系统切换时 uihost 发现窗口的主题已不是自己上次设置的（应用调用了 `SetTheme`，或带主题设置的 `ConfigProvider` 替换了主题），就停止跟随该窗口。同理，应用自己调用了 `ui.SetDefaultLocale` 后不再跟随语言。`uihost.FollowingSystemTheme(r)` 查询当前状态。同一应用的所有窗口共享一份系统订阅，窗口全部关闭后取消。`uihost.Attach` 的叠层同样默认跟随，需要定制时用 `uihost.AttachWith(s, layer, opts, page, ropts)`。`tan dev` 热加载下行为一致。

### 与 WebView 页面共享令牌

`sys/theme/uivars` 把自绘 UI 的设计令牌（`(*theme.Theme).CSSVars()` 的全部输出）以 `:root { --tango-…: …; }` 注入每个 WebView 页面，并随系统深浅色更新。传入窗口的 `ThemeFor`，页面和自绘窗口就用同一套令牌：

```go
import (
    "github.com/tangoui/tango"
    "github.com/tangoui/tango/sys/theme/uivars"
    "github.com/tangoui/tango/ui"
    "github.com/tangoui/tango/uihost"
)

func syncTheme(app *tango.App, page func(*ui.Context)) {
opts := uihost.Options{AccentFromSystem: true}
_ = uivars.SyncPage(app, opts.ThemeFor) // 在创建 Surface 之前调用；nil 用默认 Ant Design
app.OnReady(func() { uihost.Open(app, opts, page, ui.RunnerOptions{}) })
}
```

```css
.card {
  background: var(--tango-color-bg-container);
  color: var(--tango-color-text);
  border-radius: var(--tango-radius);
}
```

变量写在 `<style id="tango-ui-vars">` 里并放在文档最前，页面自己的样式可以覆盖。生成函数依赖应用自身状态（例如手动换了主题）时，状态变化后调用 `uivars.Refresh(app)`。页面脚本可用 `@tangoui/runtime` 的 `Theme.vars()` / `Theme.onVarsChange(fn)` 读取，详见 [theme](/guide/system/theme#与自绘-ui-共享令牌)。

## 与 WebView 同窗

桌面和移动端都可用 `uihost.Attach` 把自绘层放在 WebView 上方或下方。移动端叠放层由 CPU 渲染。

```go
import (
    "github.com/tangoui/tango"
    "github.com/tangoui/tango/ui"
    "github.com/tangoui/tango/uihost"
)

func overlay(webSurface *tango.Surface, overlayPage func(*ui.Context)) (*ui.Runner, *uihost.Attached, error) {
    return uihost.Attach(webSurface, uihost.Layer{
        Above: true, PassThrough: true,
    }, overlayPage, ui.RunnerOptions{})
}
```

适合在 Web 界面上叠一个高频刷新的自绘部件（图表、编辑器、画布），或反过来在自绘界面里嵌一块 Web 内容。示例：`examples/webview-overlay`。

## 后台数据与线程

自绘界面和后端在同一个进程里：直接调用 Go 函数、读 Go 结构体就行，不需要序列化，也不需要 IPC。要注意的只有线程。

**线程规则**

- 构建中通过 `Get(c)` 读取信号只能在 UI 线程进行，`Set`、`Update`、`Notify`、`Peek` 可从任意 goroutine 调用。`uihost.Open`、`uihost.Attach` 和 `tan dev` 的 UI 线程是应用主线程。macOS 的独立 UI 线程目前只用于内部验证。
- 耗时或会阻塞的操作（文件、网络、子进程、`ipc` 的流）放到 goroutine 里做，不要在页面函数里做，否则整个窗口卡住。
- 在后台取得结果后，用 `runner.Post(func() { rows.Set(res) })` 交回 UI 线程并更新 `rows` 信号。`Post` 可以从任意 goroutine 调用，在 UI 线程按顺序执行任务，之后请求一帧。信号会更新读取它们的作用域。宿主层变化需要整树重建时，在回调内显式调用 `runner.Invalidate()`。开发构建中，回调未发布信号、未执行帧且没有待处理更新时，会按调用点提示一次。`App.Post` 将任务投递到主线程，适用于 `uihost.Open`、`uihost.FollowSystemTheme` 等需要主线程的调用。`Invalidate` 可以从任意 goroutine 调用。
- 快捷键、菜单、托盘、`App.OnMessage` 和 `Surface.OnClose` 等主线程回调也可以用 `Runner.Post` 更新页面状态。开发构建（`-tags tango_dev`）的线程检查只作用于实际绑定了独立 UI 线程的 `Runner`。分阶段安排见 [迁移说明](https://github.com/tangoui/tango/blob/main/docs/release.md#迁移说明)。

**流式数据**用 Go 原生的 channel、`io.Reader`/`io.Writer` 和回调。阻塞读写本身提供背压，把阻塞工作放在 goroutine。比如终端的读取线程可以把数据发布到缓冲区信号或集合，视图读取已发布的数据。

**高频数据要合并。**每块数据都投递任务可能使 UI 线程队列堆积。把数据追加到同步缓冲区，只在没有待处理回调时投递任务。回调取出全部待处理数据并更新信号，下一次追加可以再次投递。

```go
import (
    "sync"
    "github.com/tangoui/tango/ui"
)

type coalescer struct {
    mu sync.Mutex
    pending []string
    scheduled bool
    runner *ui.Runner
    recent *ui.Signal[[]string]
}

func (c *coalescer) push(item string) {
    c.mu.Lock()
    c.pending = append(c.pending, item)
    first := !c.scheduled
    c.scheduled = true
    c.mu.Unlock()
    if first {
        c.runner.Post(c.publish)
    }
}

func (c *coalescer) publish() {
    c.mu.Lock()
    items := c.pending
    c.pending, c.scheduled = nil, false
    c.mu.Unlock()
    c.recent.Update(func(old []string) []string {
        next := append(append([]string(nil), old...), items...)
        return next[max(0, len(next)-100):]
    })
}
```

**复用 WebView 的服务。**已经用 `Handle`、`HandleStream`、`HandleDuplex` 注册给页面的服务，Go 界面用 `r.Call(ctx, method, args...)` 和 `r.Open(ctx, method, args...)` 在进程内直接调用，语义与页面完全一样，但不经过 JSON 消息和 base64（见 [IPC：进程内调用](/guide/concepts/ipc#进程内调用)）。混合界面里页面和 Go 面板因此共用同一个服务实例。这些调用都会阻塞，按上面的线程规则放进 goroutine。`examples/duplex -panel` 的 Go 面板就这样接页面也在用的 `Echo` 服务：

```go
import (
    "context"
    "time"
    "github.com/tangoui/tango/ipc"
)

// run sends {"t": time} on an Echo stream every second and pushes each
// echo to the panel. Open, Write and Receive block, so this runs on its
// own goroutine, never on the UI thread.
func run(ctx context.Context, r *ipc.Router, push func(string)) {
	s, err := r.Open(ctx, "Echo")
	if err != nil {
		push("Open: " + err.Error())
		return
	}
	defer s.Close()

	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-tick.C:
				if s.Write(map[string]string{"t": now.Format("15:04:05")}) != nil {
					return
				}
			}
		}
	}()

	for {
		var m struct {
			T string `json:"t"`
		}
		if err := s.ReceiveJSON(&m); err != nil {
			push("closed: " + err.Error())
			return
		}
		push("← " + m.T)
	}
}
```

`r.Open` 打开的流不属于任何页面，页面关闭时 `Drop` 不会结束它：用完要 `Close`（上面的 `defer s.Close()`）或取消 `ctx`（示例在窗口关闭时取消），否则服务端处理函数的 goroutine 不会退出。服务端想把 shell 这类字节流接到流上，用 `s.ReadWriter()` 配合 `io.Copy`，见 `examples/duplex/term.go`。完整流式调用见 `examples/duplex`。

## 用 Driver 测试

`ui.NewDriver` 无窗口地运行页面，时间是模拟的、默认关闭动画，结果确定：

<!-- go-imports: github.com/tangoui/tango/ui testing -->
<!-- go-context: 1 -->
```go
func TestCounter(t *testing.T) {
    d := ui.NewDriver(page, ui.DriverOptions{})
    d.Frame()
    if err := d.ClickLabel("点我"); err != nil {
        t.Fatal(err)
    }
    d.Frame()
    if _, ok := d.FindText("点了 1 次"); !ok {
        t.Fatal("计数没有更新")
    }
}
```

还有 `Click`、`Drag`、`Move`、`Type`、`Compose`（输入法组合）、`Key`、`Scroll`、`Advance` + `Settle`（推进模拟时间）。组件库自己的黄金图测试在 `ui/golden_test.go`（`go test ./ui -run Golden -update` 生成，与字体列表绑定，字体不同的机器自动跳过）。

## 热加载

`tan dev` 检测到应用使用 `uihost` 时，默认对自绘窗口做热加载：

```
tan dev
 ├─ 宿主进程（开发期间常驻）：窗口、输入、光标、输入法、剪贴板
 └─ 工作进程（你的应用，每次编译后替换）：ui.Runner + 页面代码，渲染帧
```

改完 Go 代码保存，窗口不关闭，新进程首帧就绪后直接替换画面；编译失败时保留旧进程，并在窗口角落提示错误。需要跨重载保留的状态用：

```go
import "github.com/tangoui/tango/uihost"

var state struct{ Name string }

func persistState() {
    uihost.Persist(&state) // 可 gob 编码的值
}
```

WebView 窗口仍按重启处理（前端用 Vite HMR）。`tan dev -hot=false` 或 `TANGO_HOTRELOAD=0` 关闭热加载。宿主代码只在 `-tags tango_dev` 构建里（`tan dev` 自动加），默认构建与 `tan build` 不包含。示例：`examples/ui-hotreload`。

自动化测试可通过 `automation.Launch` 或 `tan mcp` 启动独立的开发构建，用语义树查找节点、执行动作或截图。自绘热加载窗口由宿主进程绘制，控制通道无法读取它的语义树。 [整机自动化](https://github.com/tangoui/tango/blob/main/docs/automation.md)

## 相关

- [组件文档](/components/)
- [多语言](/guide/i18n)：组件内置文案（日期选择、分页等）的语言
- API：[ui](/reference/api/ui)、[uihost](/reference/api/uihost)、[ui/theme](/reference/api/ui-theme)
