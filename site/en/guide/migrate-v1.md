# Migrate from v0.8 to v1.0

Native UI in v1.0 tracks dependencies through signals. When the application publishes state changes, the scopes that read that state build again. Layout and painting update incrementally according to the changes.

## API comparison

| v0.8 | v1.0 |
| --- | --- |
| Ordinary page fields or local state hooks | `ui.NewSignal` or `ui.UseSignal` |
| Pass a variable's address to an input | Pass a `*ui.Signal[T]` to the input |
| Bind a struct field | `ui.Field` |
| Check for state changes on every build | `ui.Watch`, or `ui.UseEffect` for an initial call |
| Manual data versions and tail append hints | `ui.Collection` edits and collection-based components |
| Request a whole-window rebuild after mutating business fields | `Set`, `Update`, or collection edits |

A typical old binding looked like this.

<!-- legacy -->
```go
var name string
func page(c *ui.Context) {
    ui.Input(c, &name)
}
```

The new API binds a signal directly.

```go
import "github.com/tangoui/tango/ui"

var name = ui.NewSignal("")

func page(c *ui.Context) {
    ui.Input(c, name)
    ui.Text(c, name.Get(c))
}
```

## Scopes, fields and watching

Read build dependencies with `Get(c)`. Event handlers or background work that need the latest value can use `Peek()`. `Set`, `Update`, and `Notify` are safe from any goroutine. Avoid unconditional signal writes during building because they trigger another build and may form a loop.

```go
import "github.com/tangoui/tango/ui"

func counter(c *ui.Context) {
    n := ui.UseSignal(c, 0)
    if ui.Button(c, "Increment").Clicked() {
        n.Update(func(v int) int { return v + 1 })
    }
    ui.Progress(c, float64(n.Get(c)))
}
```

Store a struct value in the parent signal. Its field selector must return the address of a fixed field inside the supplied value. Each parent and field pair reuses the same field signal. Comparable fields notify dependencies only when their field value changes. Non-comparable fields notify when the parent publishes.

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

`Watch` establishes the initial value on the first build. It calls back after a frame commits a changed source version. Use `UseEffect` for an initial side effect. Call both hooks in a consistent order. Avoid reading signals using an old build context in the callback.

`Comp` can retain a subtree whose dependencies and comparable props are unchanged. Pass ordinary props or signals explicitly instead of capturing ordinary local values in the component closure. `Scope` creates an independent scope with a stable key, suitable for dynamic content.

```go
import "github.com/tangoui/tango/ui"

var title = ui.NewSignal("Document")
var zoom = ui.NewSignal(100)

func document(c *ui.Context, label *ui.Signal[string]) {
    ui.Text(c, label.Get(c))
}

func window(c *ui.Context) {
    ui.Comp(c, document, title)
    ui.Scope(c, "zoom", func() {
        ui.Text(c, "Zoom")
        ui.Progress(c, float64(zoom.Get(c)))
    })
}
```

## Publishing data and collections

Readers may share the backing storage of slices and maps. Prefer publishing a copy. When the application synchronizes access, explicitly `Notify` after in-place changes. Publish business state through signals.

```go
import "github.com/tangoui/tango/ui"

var names = ui.NewSignal([]string{"Lin"})
func add(name string) {
    names.Update(func(old []string) []string {
        next := append([]string(nil), old...)
        return append(next, name)
    })
}
```

For large sets of rows or messages, use a collection with stable keys. `Insert`, `Update`, `Patch`, `Remove`, and `Move` publish precise edits. Use `Batch` to commit multiple edits together. Collection-based components can process the visible range without rereading all entries on every change.

```go
import "github.com/tangoui/tango/ui"

type Order struct { Title string }
var orders = ui.NewCollection(ui.Entry[string, Order]{Key: "1", Val: Order{Title: "First order"}})

func list(c *ui.Context) {
    ui.ListOf(c, orders, func(key string, row Order) {
        ui.Text(c, row.Title)
    }).Height(240).Virtual().ItemHeight(32).Show()
}

func appendOrder(id, title string) {
    orders.Insert(-1, id, Order{Title: title})
}
```

To watch a collection, derive the value you need with `UseComputed`, then observe it with `Watch`. This example observes the collection's length. Collection reads themselves take a key or an index.

```go
import "github.com/tangoui/tango/ui"

var rows = ui.NewCollection[int, string]()
func watchRows(c *ui.Context, report func(int)) {
    size := ui.UseComputed(c, func(c *ui.Context) int { return rows.Len(c) })
    ui.Watch(c, size, func(next, previous int) { report(next) })
}
```

## Background work and the host

`Runner.Post` runs callbacks on the UI thread and requests a frame. Publish application state through signals inside a callback. Actual host-level changes can explicitly request a whole-window rebuild.

```go
import "github.com/tangoui/tango/ui"

var result = ui.NewSignal("")
func completed(runner *ui.Runner, text string) {
    runner.Post(func() { result.Set(text) })
}
func hostChanged(runner *ui.Runner, applyHostChange func()) {
    runner.Post(func() {
        applyHostChange()
        runner.Invalidate() // a host change requires rebuilding the window
    })
}
```

## Editors and large applications

The One-page Office migration pilot found that frequent scroll, viewport and zoom updates propagated through a whole-window revision signal and rebuilt unrelated parts of the menu, ribbon and status bar. Publish viewport, zoom, contents, selection and command availability separately. Give the ribbon and editing area their own scopes. The status bar subscribes to scroll position and zoom percentage as needed.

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
    ui.Button(c, "Save").Disabled(!canSave.Get(c))
}
func editor(c *ui.Context) {
    v := viewport.Get(c)
    z := zoom.Get(c)
    ui.Text(c, fmt.Sprintf("Editor %.0f, %.0f · %.0f%%", v.X, v.Y, z))
}
func page(c *ui.Context) {
    ui.Scope(c, "ribbon", func() { ribbon(c) })
    ui.Scope(c, "editor", func() { editor(c) })
}
```

## Migration sequence

1. Migrate page business state to signals, with value-typed parent signals and field bindings. Test input, focus and overlays on each page.
2. Publish signals from events and background results. Read dependencies in the scopes that use them.
3. Migrate large data sources to collections. Verify stable keys during insertion, update, removal and reordering.
4. Split frequent viewport, zoom, selection and ribbon dependencies. Remove whole-window revision broadcasts from these paths.
5. Run release and `tango_dev` tests. Check purity and layout and paint shadows. Use `ui.Driver` to verify interactions and scope rebuilds.

See [Native UI](/en/guide/ui) for more APIs and a complete window example.
