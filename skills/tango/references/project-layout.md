# GUI project layout

A small app or demo can stay in one `main.go`, which is what `tan init` generates. Split the app when you add the first file, network, database or other non-UI logic, or once `main.go` passes a few hundred lines. Keep the split even if the app is still small at that point. Moving code after several branches depend on it causes merge conflicts.

```
main.go            tango.New, uihost.Open, wiring only
internal/ui/       everything that draws or reacts to input
internal/core/     everything that would still make sense without a window
```

`internal/ui/` holds:
- Draw functions, layouts and app-specific widgets.
- Event handlers, menus, shortcuts, dialogs and tray code (`sys/*`).
- UI state such as selection, cursor, undo history, open tabs and zoom.
- Calls into `internal/core` and use of `runner.Post` to bring results back to the UI thread.

`internal/core/` holds:
- File formats, parsing and saving.
- Network clients, protocols, sync, databases and settings storage.
- Domain models, algorithms, conversion and media processing.

Group related code under subpackages of either directory, for example `internal/ui/editor`, `internal/ui/widget`, `internal/core/store` or `internal/core/codec`. Choose names by responsibility, not by screen. Put code only in subpackages and leave `.go` files out of `internal/ui` itself. A package named `ui` there would clash with `github.com/tangoui/tango/ui` in every file that needs both.

## Dependency rule

`main.go` may import both directories. `internal/ui` may import `internal/core`. `internal/core` must not import `internal/ui`, the root `tango` package, `uihost`, `ui` or `sys/*`. It may import plain data packages such as `ui/geom`, and it may import `service/*` packages, such as `service/paths` and `service/kv`, because they do not need a window. Pass the data core needs as parameters or simple interfaces instead of handing it a `*ui.Context` or a `*tango.Surface`.

Core code then runs in plain `go test` without a display, and a command-line tool or server can reuse it.

Run this from the app directory to find violations. Empty output means the rule holds:

```sh
go list -f '{{.ImportPath}}: {{join .Imports " "}}' ./internal/core/... | grep -E 'tangoui/tango( |$)|tangoui/tango/(uihost|ui|sys/[a-z]+)( |$)|/internal/ui(/| |$)'
```

## Hot reload

`tan dev` watches every `.go` file under the app directory and rebuilds the whole binary, so code in `internal/ui` and `internal/core` reloads like code in `main.go`. Put the state registered with `uihost.Persist` in `internal/ui`. The state still must be exported and gob-encodable.
