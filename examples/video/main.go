package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/uihost"
	"github.com/tangoui/tango/video"
)

func main() {
	library := flag.String("libmpv", "", "path to libmpv")
	software := flag.Bool("software", false, "use the Windows software video path")
	bullets := flag.Bool("danmaku", false, "show the danmaku overlay")
	diagnostic := flag.Bool("diagnostics", false, "log video counters once per second")
	duration := flag.Duration("duration", 0, "quit after this duration (0 waits for the window)")
	width := flag.Int("width", 960, "window width in logical pixels")
	height := flag.Int("height", 600, "window height in logical pixels")
	flag.Parse()

	app := tango.New(tango.Options{Name: "Tango Video", ID: "dev.tango.video"})
	app.OnReady(func() {
		var surface *tango.Surface
		status := ui.NewSignal("")
		position := ui.NewSignal(time.Duration(0))
		playback := ui.NewSignal(video.State{})
		player, err := video.New(app, video.Options{
			LibraryPath: *library, Video: true, SoftwareVideo: *software, Diagnostics: *diagnostic,
			OnEvent: func(e video.Event) {
				switch e.Kind {
				case video.Progress:
					next := e.State.Position.Round(time.Second)
					if next == position.Peek() {
						return // the displayed time has not changed
					}
					position.Set(next)
				case video.Error:
					status.Set(e.Err.Error())
					log.Print(status.Peek())
				}
				playback.Set(e.State)
			},
		})
		if err != nil {
			log.Fatal(err)
		}

		source := ui.NewSignal[string](flag.Arg(0))
		open := func(path string) {
			if path == "" {
				return
			}
			status.Set("")
			if err := player.Open(path, video.OpenOptions{}); err != nil {
				status.Set(err.Error())
			} else {
				position.Set(0)
			}
		}
		danmaku := ui.NewSignal[bool](*bullets)
		var comments overlay
		page := func(c *ui.Context) {
			state := playback.Get(c)
			ui.Column(c, func() {
				ui.Row(c, func() {
					ui.Column(c, func() {
						ui.Input(c, source).Placeholder("Local path or URL")
					}, layout.Grow(1))
					if ui.Button(c, "Open").Primary().Clicked() {
						open(source.Peek())
					}
					if ui.Button(c, "Browse…").Clicked() {
						files, err := dialog.Open(app, dialog.FileOptions{Parent: surface, Title: "Open video"})
						if err != nil {
							status.Set(err.Error())
						} else if len(files) != 0 {
							source.Set(files[0])
							open(source.Peek())
						}
					}
				}, layout.Gap(c.Theme.PaddingSM))
				ui.Video(c, player, layout.Grow(1)).Radius(c.Theme.RadiusLG).Body(func() {
					if state.Phase == video.Idle || state.Phase == video.Failed {
						message := "Open a file or URL to play"
						if text := status.Get(c); text != "" {
							message = text
						}
						ui.StackBox(c, func() {
							ui.Text(c, message).Color(c.Theme.TextOnSolid)
						}, layout.Center())
					}
					if danmaku.Get(c) && state.Phase == video.Ready {
						comments.body(c, state.Paused)
					}
				})
				ui.Row(c, func() {
					label := "Pause"
					if state.Paused {
						label = "Play"
					}
					if ui.Button(c, label).Disabled(state.Phase != video.Ready).Clicked() {
						if state.Paused {
							_ = player.Play()
						} else {
							_ = player.Pause()
						}
					}
					ui.Text(c, fmt.Sprintf("%s / %s", position.Get(c), state.Duration.Round(time.Second)))
					ui.Spacer(c)
					ui.Checkbox(c, "Danmaku", danmaku)
				}, layout.Gap(c.Theme.PaddingSM), layout.Middle())
			}, layout.Grow(1), layout.Pad(c.Theme.Padding), layout.Gap(c.Theme.PaddingSM))
		}
		_, surface, err = uihost.Open(app, uihost.Options{Surface: tango.SurfaceOptions{
			Title: "Tango Video", Width: *width, Height: *height, Resizable: true,
		}}, page, ui.RunnerOptions{})
		if err != nil {
			_ = player.Close()
			log.Fatal(err)
		}
		done := make(chan struct{})
		surface.OnClosed(func() {
			close(done)
			_ = player.Close()
			app.Quit()
		})
		if source.Peek() != "" {
			open(source.Peek())
		}
		if *duration > 0 {
			timer := time.AfterFunc(*duration, func() { app.Post(surface.Close) })
			go func() { <-done; timer.Stop() }()
		}
		if *diagnostic {
			go watch(player, done)
		}
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func watch(p *video.Player, done <-chan struct{}) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			d := p.Diagnostics()
			log.Printf("path=%s submitted=%d evicted=%d skipped=%d mpv-dropped=%d mpv-delayed=%d av-sync=%v error=%v",
				d.Path, d.Submitted, d.Evicted, d.Skipped, d.MPVDropped, d.MPVDelayed, d.AVSync, d.Err)
		}
	}
}
