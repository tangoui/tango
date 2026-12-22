# 菜单与托盘

菜单用 Go 描述（`sys/menu`），同一个 `*menu.Menu` 可以放到应用菜单栏、窗口菜单、托盘图标和右键菜单里。点击回调在主线程上运行，可以用 `Runner.Post` 更新自绘窗口的页面状态。托盘图标由 `sys/tray` 提供。见 [线程模型](/guide/concepts/threading#自绘窗口的-ui-线程)。

::: tip 平台状态
macOS 已实机验证；Windows、Linux 的菜单与托盘已实现但尚未实机验证。移动端没有菜单和托盘（返回 `ErrUnsupported`）。
:::

## 应用菜单

<!-- go-imports: github.com/tangoui/tango github.com/tangoui/tango/sys/menu log -->
<!-- go-params: app *tango.App, newDoc func(), openDoc func(), setWrap func(bool), setSize func(int) -->
<!-- snippet -->
```go
m := menu.New()
m.Role(menu.AppMenu)                 // macOS 应用菜单（关于、隐藏、退出……）

file := m.Submenu("文件")
file.Add("新建", newDoc).Accelerator = "CmdOrCtrl+N"
file.Add("打开…", openDoc).Accelerator = "CmdOrCtrl+O"
file.Separator()
var wrap *menu.Item
wrap = file.Check("自动换行", true, func() { setWrap(wrap.IsChecked()) })

view := m.Submenu("视图")
view.Radio("size", "小", false, func() { setSize(12) })
view.Radio("size", "大", true, func() { setSize(16) })

m.Role(menu.EditMenu)                // 撤销、重做、剪切、复制、粘贴、全选
m.Role(menu.WindowMenu)

if err := menu.SetAppMenu(app, m); err != nil { log.Print(err) }
```

- **标准项（Role）**：`Quit`、`About`、`Hide`、`Copy`、`Paste`、`Cut`、`SelectAll`、`Undo`、`Redo`、`Minimize`、`Close`，以及整组的 `AppMenu`、`EditMenu`、`WindowMenu`。标签和动作由平台提供，会跟随系统语言（见 [多语言](/guide/i18n)）。 把 `AppMenu`、`EditMenu` 和 `WindowMenu` 直接加到菜单栏顶层。每个角色都生成完整子菜单。macOS 上 `Quit` 默认绑定 Command-Q。
- **加速键写法**：`CmdOrCtrl+Shift+N`，`CmdOrCtrl` 在 macOS 是 Command、其他平台是 Ctrl。
- `menu.SetSurfaceMenu(app, s, m)` 设置某个窗口的菜单栏（Windows / Linux；macOS 通常是共享菜单栏）。

### 修改菜单

`Menu` 是一份描述。设置之后用 setter 修改（任意 goroutine），再对菜单或任一子菜单调用 `Update()` 推送到所有显示它的地方：

<!-- go-imports: github.com/tangoui/tango/sys/menu -->
<!-- go-params: file *menu.Menu, syncNow func() -->
<!-- snippet -->
```go
item := file.Add("同步", syncNow)
// ……之后
item.SetLabel("同步中…")
item.SetDisabled(true)
file.Update()
```

可勾选项和单选项例外：点击时自动切换 `Checked` 并刷新，然后才调用 `OnClick`。

## 右键菜单

**Go 描述、页面声明位置**：

<!-- go-imports: github.com/tangoui/tango/sys/menu github.com/tangoui/tango -->
<!-- go-params: app *tango.App, rowMenu *menu.Menu -->
<!-- go-params: buildFileMenu func(string) *menu.Menu -->
<!-- snippet -->
```go
menu.RegisterContext(app, "row", rowMenu)          // 在创建窗口前注册
menu.RegisterContextFunc(app, "file", func(c menu.Context) *menu.Menu {
    return buildFileMenu(c.Data)                    // c.Data 来自 data-tango-menu-data
})
```

```html
<tr data-tango-menu="file" data-tango-menu-data="42">…</tr>
```

**直接弹出**：`menu.Popup(s, x, y, m)`。

**页面描述、原生弹出**（jsapi 的 `Menu`，默认开启，只允许编辑类 role）：

```js
import { Menu, Window } from "@tangoui/runtime";
Menu.bindContextMenu(document.body, () => [
  { label: "复制", role: "copy" },
  { type: "separator" },
  { label: "置顶", type: "checkbox", onClick: (on) => Window.setAlwaysOnTop(on) },
]);
```

## 托盘图标

<!-- go-imports: github.com/tangoui/tango/sys/menu github.com/tangoui/tango/sys/tray github.com/tangoui/tango -->
<!-- go-params: app *tango.App, iconPNG []byte -->
<!-- go-use: err -->
<!-- go-params: showMain func() -->
<!-- snippet -->
```go
t, err := tray.New(app, tray.Options{
    Icon:     iconPNG,      // 32×32 或 44×44（2x）PNG
    Template: true,         // macOS：单色模板图，自动适配菜单栏深浅色
    Tooltip:  "Notes",
    MenuOn:   tray.MenuOnSecondary, // 右键开菜单、左键触发 OnClick（macOS、Windows）
})

m := menu.New()
m.Add("显示窗口", showMain)
m.Separator()
m.Role(menu.Quit)
t.SetMenu(m)
t.OnClick(showMain)
```

点击行为：

| 设置 | macOS | Windows | Linux（AppIndicator） |
|---|---|---|---|
| 有菜单、默认 | 左键开菜单 | 右键开菜单，左键 `OnClick` | 任意点击开菜单 |
| `MenuOnSecondary` | 右键开菜单，左键 `OnClick` | 同左 | 不区分左右键 |
| `MenuOnPrimary` | 左键开菜单 | 左键开菜单 | 任意点击开菜单 |
| 无菜单 | 所有点击进 `OnClick` / `OnRightClick` / `OnDoubleClick` | 同左 | 收不到点击，请设置菜单 |

`SetIcon`、`SetTitle`（macOS 图标旁的文字）、`SetTooltip`、`Bounds`（图标位置，用于在旁边弹窗口；Linux 拿不到）、`Remove`。

### 后台常驻／菜单栏应用

<!-- go-imports: github.com/tangoui/tango -->
<!-- go-use: app -->
<!-- snippet -->
```go
keep := false
app := tango.New(tango.Options{
    Name: "Notes", QuitOnLastClose: &keep, StartAccessory: true,
})
```

在 `OnReady` 中使用 `tray.New` 创建图标和菜单。应用可以从零窗口启动，事件循环持续运行到调用 `App.Quit`。`StartAccessory` 设置 AppKit 的策略，`appctl.SetDockVisible` 可在运行中切换。独立的后台角色可使用 `macos.helperApps` 打包，系统从进程启动时就读取辅助包的 `LSUIElement`。 [macOS 辅助 App](/guide/packaging#macos-辅助-app)

用 `appctl.LaunchHelper("daemon", "daemon")` 从主 App 启动后台角色，从后台菜单调用 `appctl.LaunchMain("window")` 打开主窗口。Linux 和 Windows 用相同入口启动当前可执行文件，应用通过传入的参数区分角色。给两个角色不同的 `single.Claim` 键，重复启动时由各自的主实例接收参数。

macOS 给发通知的辅助 App 单独授权，按其显示名和图标展示通知。点击送回辅助 App，系统可为此冷启动它。辅助进程应能识别无参数启动，并注册 `notify.OnClickWithData` 来接收 ID 和目标数据，再按需启动主窗口。两个包都发送通知时，给辅助 App 使用可区分的显示名，便于用户在系统设置里管理各自的权限。完整示例见 `examples/trayonly-demo`。 [通知](/guide/system/notify)

## 相关

- [menu](/guide/system/menu)、[tray](/guide/system/tray) 包页面
- [hotkey](/guide/system/hotkey)：全局快捷键与窗口内快捷键
