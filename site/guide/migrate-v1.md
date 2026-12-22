# 从 v0.8 迁移到 v1.0

v1.0 的自绘 UI 依靠信号记录依赖。应用发布业务状态变化后，读取该状态的作用域重新构建。布局和绘制随实际变化增量更新。

## 写法对照

| v0.8 | v1.0 |
| --- | --- |
| 页面字段或局部状态钩子 | `ui.NewSignal` 或 `ui.UseSignal` |
| 输入控件接收变量地址 | 输入控件接收 `*ui.Signal[T]` |
| 绑定结构体字段 | `ui.Field` |
| 每次构建检查状态变化 | `ui.Watch`，首次执行用 `ui.UseEffect` |
| 手动数据版本和尾部追加提示 | `ui.Collection` 的编辑方法和组件的集合入口 |
| 修改普通业务字段后请求整窗重建 | `Set`、`Update` 或集合编辑 |

旧版常见写法如下。

<!-- legacy -->
```go
var name string
func page(c *ui.Context) {
    ui.Input(c, &name)
}
```

新版让控件直接绑定信号。

```go
import "github.com/tangoui/tango/ui"

var name = ui.NewSignal("")

func page(c *ui.Context) {
    ui.Input(c, name)
    ui.Text(c, name.Get(c))
}
```

## 作用域、字段和监听

用 `Get(c)` 读取构建依赖。事件分支或后台工作需要读取最新值时用 `Peek()`。从任意 goroutine 都可以调用 `Set`、`Update` 和 `Notify`。避免在构建过程中无条件写信号，因为这会再次触发构建，可能形成循环。

```go
import "github.com/tangoui/tango/ui"

func counter(c *ui.Context) {
    n := ui.UseSignal(c, 0)
    if ui.Button(c, "增加").Clicked() {
        n.Update(func(v int) int { return v + 1 })
    }
    ui.Progress(c, float64(n.Get(c)))
}
```

把结构体作为值放进父信号。字段选择器返回传入值内部固定字段的地址，避免返回指针指向的外部对象。同一父信号和字段复用同一个字段信号。可比较字段仅在字段值变化时通知，不可比较字段随父信号发布而通知。

```go
import "github.com/tangoui/tango/ui"

type Profile struct { Name, Email string }
var profile = ui.NewSignal(Profile{})
var email = ui.Field(profile, func(p *Profile) *string { return &p.Email })

func form(c *ui.Context, save func(string)) {
    ui.Input(c, email)
    ui.Watch(c, email, func(newValue, oldValue string) { save(newValue) })
}
```

`Watch` 在首次构建仅记录初值，后续按源版本变化在帧提交后回调。需要首次执行的副作用用 `UseEffect`。两者都是钩子，保持调用顺序一致。不要在回调里用上次构建的上下文读取信号。

`Comp` 可以跳过依赖和可比较属性均未变化的子树。避免把普通局部变量捕获在 `Comp` 的闭包里，属性或信号应明确传入。`Scope` 用稳定的键建立独立作用域，适合动态内容。

```go
import "github.com/tangoui/tango/ui"

var title = ui.NewSignal("文档")
var zoom = ui.NewSignal(100)

func document(c *ui.Context, label *ui.Signal[string]) {
    ui.Text(c, label.Get(c))
}

func window(c *ui.Context) {
    ui.Comp(c, document, title)
    ui.Scope(c, "zoom", func() {
        ui.Text(c, "缩放")
        ui.Progress(c, float64(zoom.Get(c)))
    })
}
```

## 数据发布与集合

切片和 map 的底层数据可能被读取方共享。推荐复制后发布新值。如果应用能保证访问同步，原地修改后必须显式 `Notify`。不要把普通字段修改当作信号发布。

```go
import "github.com/tangoui/tango/ui"

var names = ui.NewSignal([]string{"小林"})
func add(name string) {
    names.Update(func(old []string) []string {
        next := append([]string(nil), old...)
        return append(next, name)
    })
}
```

大量行或消息用有稳定键的集合。`Insert`、`Update`、`Patch`、`Remove`、`Move` 发布精确编辑。用 `Batch` 一次提交多个编辑。组件的集合入口可以按可见范围处理数据，避免每次变化重读全部条目。

```go
import "github.com/tangoui/tango/ui"

type Order struct { Title string }
var orders = ui.NewCollection(ui.Entry[string, Order]{Key: "1", Val: Order{Title: "第一笔订单"}})

func list(c *ui.Context) {
    ui.ListOf(c, orders, func(key string, row Order) {
        ui.Text(c, row.Title)
    }).Height(240).Virtual().ItemHeight(32).Show()
}

func appendOrder(id, title string) {
    orders.Insert(-1, id, Order{Title: title})
}
```

监听集合时，用 `UseComputed` 派生所关心的值，再调用 `Watch`，例如集合中的条目数。集合本身的读取接口带键或索引。

```go
import "github.com/tangoui/tango/ui"

var rows = ui.NewCollection[int, string]()
func watchRows(c *ui.Context, report func(int)) {
    size := ui.UseComputed(c, func(c *ui.Context) int { return rows.Len(c) })
    ui.Watch(c, size, func(next, previous int) { report(next) })
}
```

## 后台工作与宿主

`Runner.Post` 在 UI 线程执行回调并请求一帧。回调通过信号发布应用状态，在确实发生宿主层变化时显式整窗重建。

```go
import "github.com/tangoui/tango/ui"

var result = ui.NewSignal("")
func completed(runner *ui.Runner, text string) {
    runner.Post(func() { result.Set(text) })
}
func hostChanged(runner *ui.Runner, applyHostChange func()) {
    runner.Post(func() {
        applyHostChange()
        runner.Invalidate() // 宿主变化，需要重新构建窗口
    })
}
```

## 编辑器和大型应用

一页办公迁移试点发现，高频滚动、视口和缩放容易通过整窗版本信号带动菜单、功能区和状态栏无关内容重新构建。把视口、缩放、内容、选区、命令可用性分别发布，功能区和编辑区域各自使用作用域。让状态栏按需订阅滚动位置和缩放百分比。

```go
import (
    "fmt"
    "github.com/tangoui/tango/ui"
)

type Viewport struct { X, Y float32 }
var viewport = ui.NewSignal(Viewport{})
var zoom = ui.NewSignal(100.0)
var canSave = ui.NewSignal(false)

func ribbon(c *ui.Context) {
    ui.Button(c, "保存").Disabled(!canSave.Get(c))
}
func editor(c *ui.Context) {
    v := viewport.Get(c)
    z := zoom.Get(c)
    ui.Text(c, fmt.Sprintf("编辑区 %.0f, %.0f · %.0f%%", v.X, v.Y, z))
}
func page(c *ui.Context) {
    ui.Scope(c, "ribbon", func() { ribbon(c) })
    ui.Scope(c, "editor", func() { editor(c) })
}
```

## 迁移顺序

1. 把页面业务状态改为信号，采用值类型父信号和字段绑定。逐页测试输入、焦点与弹窗。
2. 把事件和后台返回的数据改为发布信号。将读取依赖限定在实际使用状态的作用域。
3. 把大量数据换成集合，确认插入、更新、删除和重新排序时稳定键保持正确。
4. 拆分高频的视口、缩放、选择和功能区依赖，删除依赖整窗版本广播的路径。
5. 运行发布版和 `tango_dev` 下的测试，检查纯度、布局和绘制影子结果。用 `ui.Driver` 验证交互及作用域重建范围。

更多 API 及完整窗口示例见[自绘 UI](/guide/ui)。
