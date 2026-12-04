# Playback events

`Options.OnEvent` receives playback events on the application's main thread.
Use `Changed` for changes to playback state such as pause, duration, video
dimensions, or tracks. Use `Progress` for position, buffering state, and
buffer percentage. Both carry an `Event.State` snapshot.

Ordinary progress updates are coalesced at a 250 ms interval by default.
Set `Options.ProgressInterval` to a positive duration to set the interval
or to a negative duration to disable throttling. A progress snapshot
immediately precedes `Loaded` and `Finished`. A completed seek also
publishes progress immediately. `Player.State()` returns the latest
observed state even between progress events.

When upgrading a handler that updates time or buffering controls on
`Changed`, move those updates to the `Progress` case. `ui.Video` schedules
picture updates independently, so a page without progress controls can
skip `Progress` in its redraw handler.
