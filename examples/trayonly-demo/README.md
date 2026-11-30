# Tray Only Demo

On macOS, `Tray Only Demo.app` opens the window and its nested
`Contents/Helpers/daemon.app` runs the menu-bar role. The helper uses
`LSUIElement`, a separate bundle ID and the same display name and icon.
The two processes claim separate `sys/single` keys. On Linux and Windows,
the same executable takes a `daemon` or `window` argument.

Build from the repository root and copy the signed app to
`~/Applications` for local notification testing.

```sh
go run ./cmd/tan build -C examples/trayonly-demo -o /tmp/tango-tray-demo
ditto "/tmp/tango-tray-demo/darwin-$(go env GOARCH)/Tray Only Demo.app" \
  "$HOME/Applications/Tray Only Demo.app"
open -g -n --env TANGO_LAUNCH_BACKGROUND=1 \
  "$HOME/Applications/Tray Only Demo.app/Contents/Helpers/daemon.app"
```

Use **Send Test Notification** from the menu-bar icon. The helper asks
for permission the first time it sends. Click a notification to let the
helper mark it read, remove it, and open the main app to the selected
session and pane. When the helper has quit, macOS launches it to handle
the click. The demo logs process IDs, notification IDs and targets to
`~/Library/Caches/dev.tango.trayonly-demo/demo.log`.

You can pass these arguments after `--args` using the same `open`
options. On Linux and Windows put the role before the listed arguments.

| Bundle | Arguments | Action |
| --- | --- | --- |
| Helper | `--open` | Open the main app |
| Helper | `--send` | Send two notifications with different targets |
| Helper | `--remove <id>` | Remove one notification |
| Helper | `--clear` | Remove the helper's notifications |
| Helper | `--probe-last-window` | Close a hidden surface and report the remaining count |
| Helper | `--quit` | Quit the daemon |
| Main | `--start-daemon` | Launch the helper from the main app |
| Main | `--close` | Close the window and exit |

Clear the demo notifications while the helper is running, exit both
roles, then remove the copy from `~/Applications`.
