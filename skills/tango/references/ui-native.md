# Go-drawn UI

Create the app with `tango.New`. Call `uihost.Open` from `app.OnReady`, using a draw function `func(*ui.Context)`. Save `runner, surface, err`. Use the surface for window operations and the runner for host work and UI-thread callbacks. The generated `ui` template shows a complete component tree with layout.

Build with signals. Create shared state with `ui.NewSignal` and scope-local state with `ui.UseSignal`. Use `Get(c)` in a build to track a dependency, and `Peek()` in events and background code when a dependency is unnecessary. Publish changes with `Set`, `Update`, or `Notify`. A signal change wakes the scopes that read it. Keep hooks unconditional and in consistent order. Use `Scope` with stable keys and `Comp` with comparable props to give independently changing parts their own reactive scopes.

Give dynamic list rows stable keys based on their identity. Pass the checkbox label before its signal.

<!-- go-imports: github.com/tangoui/tango/ui -->
```go
type task struct {
    id   int
    text string
    done *ui.Signal[bool]
}

func newTask(id int, text string) task {
    return task{id: id, text: text, done: ui.NewSignal(false)}
}

func drawTasks(c *ui.Context, tasks []task) {
    for _, item := range tasks {
        ui.Key(c, item.id, func() {
            ui.Checkbox(c, item.text, item.done)
        })
    }
}
```

Bind a value-typed struct's fields with `Field`. The selector returns the address of the supplied struct's fixed field. A comparable field only notifies readers when its value changes. Collections and large slices/maps belong in separate sources. `Watch` observes a signal or computed value after a committed frame. It records the initial value without invoking its callback. Use `UseEffect` for an immediate effect.

<!-- go-imports: github.com/tangoui/tango/ui -->
```go
type nativeProfile struct { Name, Email string }
var profile = ui.NewSignal(nativeProfile{})
var profileName = ui.Field(profile, func(p *nativeProfile) *string { return &p.Name })

func profileForm(c *ui.Context, save func(string)) {
    ui.Input(c, profileName)
    ui.Watch(c, profileName, func(next, old string) { save(next) })
}
```

Use `ui.Collection` for large ordered data with stable keys. Create it outside construction, then publish precise edits (`Insert`, `Update`, `Patch`, `Remove`, `Move`, `Reset`, `Batch`). Use collection-based components such as `ListOf`, `TableOf`, `BubbleListOf`, `MasonryOf`, `TreeOf`, `TreeSelectOf`, `TransferOf`, and `VirtualSelectOf`, and `ItemsOf` on AvatarGroup. Create derived views outside construction. To watch a collection, use `UseComputed` to derive the value you need and watch that value.

<!-- go-imports: github.com/tangoui/tango/ui -->
```go
var messages = ui.NewCollection[int, string]()

func drawMessages(c *ui.Context) {
    ui.ListOf(c, messages, func(key int, message string) {
        ui.Text(c, message)
    }).Height(240).Virtual().ItemHeight(32).Show()
}

func appendMessage(id int, text string) { messages.Insert(-1, id, text) }
func appendChunk(id int, chunk string) {
    messages.Patch(id, func(text string) string { return text + chunk })
}
```

Keep disk and network work on a goroutine. `Set`, `Update`, `Notify`, and `Peek` are safe from any goroutine. `runner.Post` runs a callback on the UI thread and requests a frame. A callback that changes application state must publish signals. A host-level change that requires rebuilding the window may explicitly call `Runner.Invalidate`; document the reason at the call. `app.Post` schedules work that requires the platform main thread. Use `c.WakeAt(nextUpdate)` to schedule a future frame, such as the next second of a countdown. Compute remaining time from a deadline so delayed frames do not slow the countdown. [Verification](verify.md)

From your app directory, run `go run -mod=mod ./.agents/skills/tango/examples/native-tray-timer`. Go may add dependencies for the example to your `go.mod` and `go.sum`. Use `-data-dir` to choose where it saves its checklist. Copy the complete example folder, including `timer.png`, to adapt it in your app. [Native tray timer source](../examples/native-tray-timer/main.go)
