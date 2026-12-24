# Self-drawn UI

`github.com/tangoui/tango/ui` provides an immediate-mode Go API with a retained scene, layout, and controls such as forms, tables and menus. `uihost` displays the scene in a native window or mobile page without requiring a WebView.

Apple Silicon macOS starts on native Core Animation layers. The default `ui.ContentGeneral` moves to Metal once on non-modifier key input, committed text, IME composition, or sustained high frame cost. `ui.RunnerOptions{Content: ui.ContentData}` keeps lists, tables and dashboards on native layers during keyboard navigation. Both modes can switch after six consecutive frames over 8 ms or six consecutive frames of full-window software fallback.

Intel Mac, Windows, Linux, iOS and Android default to GPU rendering for full windows or pages, with CPU fallback. macOS compiles only CoreText by default. Build with `-tags tango_gotext` to restore the go-text path. [Platform support](/en/guide/platforms)

## Open a self-drawn window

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
        ui.Title(c, "Hello, TanGo", 3)
        ui.Input(c, name)
        if ui.Button(c, "Click me").Clicked() {
            clicks.Update(func(n int) int { return n + 1 })
        }
        ui.Textf(c, "Clicked %d times", clicks)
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

The page function builds a reactive scope on the UI thread. After the first frame, signal changes rebuild the scopes that read them. Interactions are available through queries such as `Clicked()` and `Changed()`. No frame is needed while idle. For complete examples, see `examples/ui-window` and `examples/ui-gallery`.

## Bind and watch signals

Create shared state with `ui.NewSignal` and state local to a scope with `ui.UseSignal(c, initial)`. Call hooks in a stable, unconditional order in their scope. `Get(c)` reads the value for the current build and records its dependency. `Peek()` reads the latest value without recording a dependency. `Set`, `Update` and `Notify` publish changes and wake subscribing windows. Avoid unconditional writes inside a build.

### Bind an existing widget property

Use `ui.TextOf(c, fn)` for reactive text and `ui.Textf(c, format, args...)` for formatted text. Format arguments can be ordinary values, signals, computed values, or fields. Use `Label.ColorOf(fn)` for text color and `Box.BgOf(fn)` for the background. Keep binding callbacks read-only. Updates reach the existing widget, and text requests layout when its measured size changes. Use scopes to add or remove nodes and switch branches.

```go
import "github.com/tangoui/tango/ui"

var title = ui.NewSignal("Document")
var count = ui.NewSignal(0)

func titleBar(c *ui.Context, label *ui.Signal[string]) {
    ui.TextOf(c, func() string { return label.Get(c) })
}

func scopedPage(c *ui.Context) {
    ui.Comp(c, titleBar, title)
    ui.Scope(c, "counter", func() {
        if ui.Button(c, "Increment").Clicked() {
            count.Update(func(n int) int { return n + 1 })
        }
        ui.Progress(c, float64(count.Get(c)))
    })
}
```

`Scope` creates an independent reactive scope identified by its key. `Comp` also retains output across a parent build when its comparable props, dependencies and inherited environment are unchanged. Pass changing properties explicitly or read signals inside the scope. See the [v1.0 migration guide](/en/guide/migrate-v1).

### Bind a struct field with Field

<!-- go-imports: github.com/tangoui/tango/ui -->
```go
type profile struct {
    Name  string
    Email string
}

var form = ui.NewSignal(profile{Name: "Sam"})
var profileName = ui.Field(form, func(p *profile) *string { return &p.Name })

func profilePage(c *ui.Context) {
    ui.Input(c, profileName)
}
```

The parent signal should hold a struct value, and the selector must return the address of a fixed field within that struct. Repeated calls for the same parent and field return the same signal. Use `ui.Collection` or one signal per item for dynamic lists. The input writes edits back to the parent. Each field write copies the entire parent value, so keep large slices, maps, and document data in separate signals or collections.

Comparable fields notify readers when their values change. Pointer fields compare the pointer values. Readers of slices, maps, and other noncomparable fields are notified whenever the parent publishes a change. Slice and map copies share the underlying data. Synchronize in-place mutations and explicitly publish the change with `Set` of a new value or `Notify`.

Update several fields of the same parent in a single `Update` call.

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

Bind a zero-value form first and initialize it later when data is loaded or the dialog opens.

<!-- go-imports: github.com/tangoui/tango/ui -->
<!-- go-context: 3 -->
```go
var draft = ui.NewSignal(profile{})
var draftName = ui.Field(draft, func(p *profile) *string { return &p.Name })

func loadDraft(name, email string) {
    draft.Set(profile{Name: name, Email: email})
}
```

### Observe changes with Watch

<!-- go-imports: github.com/tangoui/tango/ui -->
<!-- go-context: 3 -->
```go
func watchProfile(c *ui.Context, onRename func(newName, oldName string)) {
    ui.Watch(c, profileName, onRename)
}
```

Call `Watch` in the same hook order on every build. It accepts signals and computed values, including signals returned by `Field`. The first build records the initial value. When the version changes, the callback runs after the frame commits. A frame coalesces multiple writes into one callback, whose previous value comes from the last callback or the initial read. To watch a collection, derive the value you need with `UseComputed`.

## Component library

Components use Ant Design 6.7 with Ant Design Pro v6, with variants based on Element Plus 2.14.8, shadcn/ui v4 and Arco Design React 2.66.20. [Design baseline](https://github.com/tangoui/tango/blob/main/docs/design-baseline.md) · [Component guide](/components/)

### Ending a builder chain

Components fall into three groups by how they finish:

| Group | How | Components |
| --- | --- | --- |
| Draw on call | Drawn when called; modifiers apply at the end of the frame. Queries such as `Clicked()` and `Changed()` go last | Most components: `Button`, `Input`, `Select`, `Switch`, `Text`, `Tag`, `Badge`, ... |
| With content | End with `.Body(func(){...})`; modifiers come before `Body` | `Card`, `Form`, `Modal`, `Drawer`, `Space`, `ConfigProvider`, ... |
| Configure, then draw | Must end with `.Show()`. **Without it nothing is drawn** | `Tabs`, `Table`, `Menu`, `Steps`, `Pagination`, `Breadcrumb`, `Tree`, `VirtualTree`, `Timeline`, `Collapse`, `Carousel`, `Alert`, `Result`, `Skeleton`, `Tour`, `Anchor`, `BackTop`, `PageHeader`, `Listy`, `Masonry`, `Dock`, the Pro components such as `ProTable`, `ProForm` and `ProList`, and the charts in `ui/chart` |

`Result`, `Skeleton` and `CheckCardGroup` accept either `Show()` or `Body(...)`.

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

Under `tan dev` (or `-tags tango_dev`), a component of the third group that is still not shown when the build pass ends is logged once with its type and call site, for example `tango/ui: TabsW created at main.go:42 is never shown; end the chain with .Show()`. Release builds skip the check. Charts in `ui/chart` are not checked yet.

Status colors take a string or a constant: `ui.StatusSuccess`, `ui.StatusInfo`, `ui.StatusWarning`, `ui.StatusError`, `ui.StatusProcessing`. The constants complete in editors and a typo fails to compile.

Retained component state is identified by creation order. When list rows can be inserted or removed, wrap each row in `ui.Key(c, stableRowID, func(){...})`; otherwise inputs and expanded state can move to a neighboring row.

### Chat components

The [BubbleList demo](/components/bubblelist) combines message bubbles and a composer with a simulated streaming reply. Find the other chat widgets under 「AI 对话」 in the component sidebar. The widgets do not connect to a model on their own.

### Large data sets

For large data sets use `ui.Collection[K, V]` with stable keys. Its `Insert`, `Update`, `Patch`, `Remove`, `Move`, `Reset` and `Batch` methods publish edits. Components such as `ListOf`, `TableOf`, `BubbleListOf`, `MasonryOf`, `TreeOf`, `TreeSelectOf`, `VirtualTreeOf`, `VirtualSelectOf` and `TransferOf` accept collections or their views. `AvatarGroup` accepts `ItemsOf`. For small option lists, a signal containing a slice works well. Publish after changing it.

```go
import "github.com/tangoui/tango/ui"

var messages = ui.NewCollection(ui.Entry[int, string]{Key: 1, Val: "Hello"})

func appendMessage(id int, message string) {
    messages.Insert(-1, id, message)
}

func messageList(c *ui.Context) {
    ui.ListOf(c, messages, func(key int, text string) {
        ui.Text(c, text)
    }).Height(240).Virtual().ItemHeight(32).Show()
}
```

- `AutoComplete`, `Mentions`, `Command`, `Cascader` and `CascaderPanel` accept `Virtual(bool)` to force virtualization on or off.
- `List`, `ProList` and `Conversations` accept `Height(float32)` and `Virtual()` to limit rendered items. `List` also accepts `ItemHeight` and `EstimatedItemHeight`.
- `ProTable`, `EditableProTable`, `CellEditorTable` and `RowEditorTable` accept `ScrollY(float32)` and `Virtual()` for body virtualization. `ProTable` also accepts `RowHeight(float32)`.

## Themes

`theme.AntDesign()` is the default. Select `theme.ElementPlus()`, `theme.Shadcn()` or `theme.Arco()` for another theme. Each supports `theme.Dark()`, `theme.WithPrimary(...)` and `theme.Compact()`. This window selects dark Arco with a custom primary color.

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

Arco uses control heights of 28, 32 and 36 px. With `theme.Compact()`, the same sizes are 24, 28 and 32 px. Choose Arco Design in the preview toolbar to try its light and dark modes. [Component screenshots](/components/screenshots)

`theme.ShadcnOptions` can change the base palette, radius, color theme or primary color. The default base is `neutral`, with a 10 px radius. `Primary` overrides the primary color from `Color` when both are set. `t.Shadcn` retains the original shadcn values, which `t.CSSVars()` exports.

### Follow system appearance and language

| Option | Effect |
|---|---|
| `ThemeSystem` (default) | Follow OS light/dark mode. Set `AccentFromSystem` to use the OS accent |
| `ThemeLight` / `ThemeDark` | Fix light or dark mode and still use `Flavor`, `Customize` and `AccentFromSystem` |
| `ThemeFixed` | Use `RunnerOptions.Theme`. An explicit runner theme also takes precedence with default host options |
| `LocaleSystem` (default) | Follow `i18n.Locale()`, with English fallback |
| `LocaleFixed` | Leave the default component locale to the application |

Set `Flavor` on `uihost.Options` to generate tokens from the current mode and accent, and `Customize` to adjust the resulting tokens. To change a window theme manually, call `uihost.FollowSystemTheme(r, false)` and `r.SetTheme(t)` outside a frame on the UI thread. Set following to `true` to reapply system appearance. `uihost.FollowingSystemTheme(r)` reports the window's setting. Apps that replace the theme or locale manually also stop following when the next system change detects the override. `uihost.AttachWith` accepts the same host options. [Internationalization](/en/guide/i18n)

### Share tokens with WebView pages

Call `uivars.SyncPage(app, opts.ThemeFor)` before creating surfaces to share the host theme with pages. It injects `--tango-…` variables in `<style id="tango-ui-vars">` and updates them on system appearance changes. Call `uivars.Refresh(app)` after changing app state used by the generator. Read the values through CSS or `Theme.vars()` and `Theme.onVarsChange(fn)` in JS. [System theme API](/guide/system/theme)

## Mix Go-drawn UI and WebView

Use `uihost.Attach` to place a Go-drawn layer above or below a WebView on desktop or mobile. A layer below the page needs a transparent WebView. Mobile overlays use the CPU.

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

Zero bounds fill the window. `PassThrough` lets pointer events at transparent pixels reach the WebView. Use `att.SetLayer(layer)` to change placement and `att.Detach()` to remove it. See `examples/webview-overlay`.

## Background data and threads

A Go-drawn UI runs in the same process as the backend: call Go functions and read Go structs directly. There is nothing to serialize and no IPC involved. The one thing to get right is threads.

**Thread rules**

- Read signals with `Get(c)` on the UI thread. `Set`, `Update`, `Notify` and `Peek` are safe from any goroutine. With `uihost.Open`, `uihost.Attach`, and `tan dev`, the UI thread is the app's main thread. Dedicated macOS UI threads are currently used only for internal testing.
- Slow or blocking work (files, network, child processes, `ipc` streams) goes on a goroutine, never into the page function, or the whole window freezes.
- Deliver background results with `runner.Post(func() { rows.Set(res) })`, where `rows` is a signal. `Post` is safe from any goroutine, runs tasks in order on the UI thread, and requests a frame. Signals update the scopes that read them. For host-level changes that require a tree rebuild, call `runner.Invalidate()` explicitly from the callback. Development builds log once per call site when a callback finishes without publishing a signal, executing a frame, or leaving pending UI work. `App.Post` schedules work on the main thread for calls such as `uihost.Open` and `uihost.FollowSystemTheme`. `Invalidate` is safe from any goroutine.
- Main-thread callbacks such as `uihost.Shortcut`, menus, tray, `App.OnMessage`, and `Surface.OnClose` can also update page state through `Runner.Post`. Development builds (`-tags tango_dev`) check thread affinity only for runners bound to a dedicated UI thread during internal testing.

**Streaming data** uses plain Go channels, `io.Reader`/`io.Writer` and callbacks. Blocking reads and writes provide back-pressure. Keep blocking work on a goroutine. For example, a terminal reader can publish chunks to a buffer signal or collection, and the view reads the published data.

**Coalesce high-rate data.** Posting every chunk can fill the UI thread's queue. Append to a synchronized buffer and schedule one callback when no callback is pending. The callback takes all pending chunks and updates a signal. The next push can schedule another callback.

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

**Reuse the WebView's services.** Services already registered for pages with `Handle`, `HandleStream` or `HandleDuplex` are reachable in process with `r.Call(ctx, method, args...)` and `r.Open(ctx, method, args...)`, with exactly the page's semantics but without JSON messages or base64 (see [Core concepts](/en/guide/concepts#ipc-calls-events-streams)). In a hybrid window the page and a Go panel thus share one service instance. These calls block, so follow the thread rules above. The Go panel of `examples/duplex -panel` uses the page's `Echo` service this way:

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

A stream from `r.Open` belongs to no page, so `Drop` does not end it when a page closes: `Close` it when done (the `defer s.Close()` above) or cancel `ctx` (the example cancels when the window closes), or the service handler's goroutine never exits. To connect a byte stream such as a shell on the service side, use `s.ReadWriter()` with `io.Copy`, as `examples/duplex/term.go` does. See `examples/duplex` for the complete streaming application.

## Test with Driver

`ui.NewDriver(page, ui.DriverOptions{})` runs a page without a window using simulated time. It can click by label, find text, drag, type, compose text, press keys, scroll, and advance time.

<!-- go-imports: github.com/tangoui/tango/ui testing -->
<!-- go-context: 1 -->
```go
func TestCounter(t *testing.T) {
    d := ui.NewDriver(page, ui.DriverOptions{})
    d.Frame()
    if err := d.ClickLabel("Click me"); err != nil {
        t.Fatal(err)
    }
    d.Frame()
    if _, ok := d.FindText("Clicked 1 times"); !ok {
        t.Fatal("counter did not update")
    }
}
```

## Hot reload and automation

`tan dev` keeps supported `uihost` windows in a host process and replaces the Go worker after a successful rebuild. A compile failure leaves the old worker running and shows the error. Use `uihost.Persist(&state)` to retain gob-encodable state across rebuilds. WebView windows still restart on Go changes. Disable hot reload with `tan dev -hot=false` or `TANGO_HOTRELOAD=0`. See `examples/ui-hotreload`.

Use `automation.Launch` or `tan mcp` to drive a separate `tango_dev` build via its semantic tree, actions or screenshots. The hot-reload host draws the UI in another process, so the app's control channel cannot read that window's semantic tree. [Automation](https://github.com/tangoui/tango/blob/main/docs/automation.md)

[ui](/reference/api/ui) · [uihost](/reference/api/uihost) · [ui/theme](/reference/api/ui-theme)
