# Runtime pitfalls

- After `Item.SetLabel` or `Item.SetChecked`, call `Menu.Update()` on the installed root menu. This applies to the tray menu too.
- Wrap dynamic native UI rows in `ui.Key` with a stable record ID. Deleting or moving rows can otherwise move focus and local component state to another record.
- Publish worker results through signals and use `Runner.Post` when the work must execute on the UI thread. Use `Context.WakeAt` to request a future frame. `App.Post` schedules work on the platform thread without requesting a Go-drawn UI frame.
- Capture `uihost.Open` as `runner, surface, err`. Call `ui.Checkbox(c, label, selected)` with the label before its `*ui.Signal[bool]`.
- Keep `@tangoui/runtime` and the Go module on the same Tango release. With `tan init -local`, the Vite templates use the checkout's `runtime-js` package. The CLI builds missing exports during init. If it reports a build warning, run `npm ci` and `npm run build` under that checkout's `runtime-js/` directory. Run `tan generate bindings` after Go API changes if using generated clients. Build frontend assets before running a direct `go build` of a project that embeds `frontend/dist`.
- Give macOS a first submenu for the application and an Edit submenu with `menu.EditMenu` registered directly on the menu bar for standard WebView clipboard shortcuts. The system Quit role already uses Command-Q on macOS. Use monochrome transparent PNG tray artwork with `tray.Options.Template` enabled on macOS.
- Verify macOS notifications in a bundle with a `CFBundleIdentifier`. On macOS 26.6, a temporary `/tmp` bundle can fail with `Notifications are not allowed for this application` even with valid ad-hoc signing. Quit that copy, move the entire `.app` to `~/Applications` or `/Applications`, launch it, and request permission again. If prompted previously, check System Settings → Notifications. [Tango notification guide](https://tangoui.github.io/tango/guide/system/notify)
- The tango module's `AGENTS.md` applies to framework contributors. For app work, use this skill, your project's own instructions, the generated project, and the documentation for the installed module.
- For thousands of items, use a keyed `ui.Collection` and a collection-based component. Insert, patch and remove by stable key. Create collection views outside construction.

## Signals and scopes

- Unconditional writes while building can cause repeated builds. Write from events, worker results or effects instead.

<!-- go-imports: github.com/tangoui/tango/ui -->
```go
func clickCounter(c *ui.Context) {
    count := ui.UseSignal(c, 0)
    if ui.Button(c, "Increment").Clicked() {
        count.Update(func(n int) int { return n + 1 })
    }
    ui.Progress(c, float64(count.Get(c)))
}
```

- Capturing an ordinary value in a `Comp` closure can keep old output when its props stay equal. Pass comparable props explicitly and keep each dependency in the smallest scope that uses it. Keep high-frequency viewport, zoom and selection state independent of ribbon/menu state.

<!-- go-imports: github.com/tangoui/tango/ui -->
```go
func showTitle(c *ui.Context, title *ui.Signal[string]) { ui.Text(c, title.Get(c)) }
func titleScope(c *ui.Context, title *ui.Signal[string]) { ui.Comp(c, showTitle, title) }
```

- Bind `Field` to a signal containing a struct value. An address outside the supplied struct is invalid, and mutating a shared pointer's contents does not publish a new value.

<!-- go-imports: github.com/tangoui/tango/ui -->
```go
type preferences struct{ Name string }
var prefs = ui.NewSignal(preferences{})
var prefsName = ui.Field(prefs, func(p *preferences) *string { return &p.Name })
func preferenceInput(c *ui.Context) { ui.Input(c, prefsName) }
```

- A slice or map's backing storage may be shared with readers. Copy before editing and publish the result, or synchronize in-place edits and explicitly call `Notify`.

<!-- go-imports: github.com/tangoui/tango/ui -->
```go
var selections = ui.NewSignal[[]string](nil)
func addSelection(key string) {
    selections.Update(func(old []string) []string {
        return append(append([]string(nil), old...), key)
    })
}
```

- A whole-window refresh for a single business field increases rebuild scope. Publish the affected signal in the UI-thread callback. If a callback changes the host itself, call `Runner.Invalidate` and explain the host change.

<!-- go-imports: github.com/tangoui/tango/ui -->
```go
var response = ui.NewSignal("")
func fetched(r *ui.Runner, text string) { r.Post(func() { response.Set(text) }) }
```

- Replacing a large slice forces index and layout work across many items. Use a keyed collection and publish precise edits.

<!-- go-imports: github.com/tangoui/tango/ui -->
```go
var auditEntries = ui.NewCollection[int, string]()
func appendAudit(id int, text string) { auditEntries.Insert(-1, id, text) }
func audits(c *ui.Context) {
    ui.ListOf(c, auditEntries, func(_ int, text string) { ui.Text(c, text) }).Height(240).Virtual().Show()
}
```
