# Tray Only Demo

The same macOS app bundle starts as an accessory process with the `daemon`
argument or as a regular window process with `window`. Launching the app
without arguments also opens the window. Each role claims its own
`sys/single` key. The tray menu can open the window, send or clear the
demo notifications, and quit the daemon.

Build from the repository root and install the signed app to
`~/Applications` for local notification testing.

```sh
go run ./cmd/tan build -C examples/trayonly-demo -o /tmp/tango-tray-demo
open -g -n --env TANGO_LAUNCH_BACKGROUND=1 "$HOME/Applications/Tray Only Demo.app" --args daemon
```

Use **Send Test Notification** and click a notification to open its
session and pane. When macOS delivers the click to the window process,
the window launches the daemon role with the notification id and data.
If the daemon is already running, `sys/single` forwards those arguments
to it. Either path lets the daemon record the notification as read and
remove it. The demo logs process IDs, notification IDs and targets to
`~/Library/Caches/dev.tango.trayonly-demo/demo.log`.

During background testing, pass these arguments after `--args` with the
same `open` options to exercise the roles through their single-instance
channels. `daemon --probe-last-window` briefly creates a hidden surface,
closes it and records the remaining surface count.

| Arguments | Action |
| --- | --- |
| `daemon --open` | Open the window role |
| `daemon --send` | Send two notifications with different targets |
| `daemon --remove <id>` | Remove the notification with that id |
| `daemon --clear` | Remove the demo bundle's notifications |
| `window --close` | Close the window and exit its process |
| `daemon --quit` | Quit the daemon |

Clear the demo notifications while the daemon is running, close both
roles, then remove the copy installed to `~/Applications`.
