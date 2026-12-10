//go:build darwin || linux || windows

// Command startupprobe opens a small self-drawn window and exits after its
// first presentation. Run with TANGO_STARTUP_TRACE=1 and
// TANGO_LAUNCH_BACKGROUND=1. On Linux run in an isolated display.
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/uihost"
)

func main() {
	if os.Getenv("TANGO_LAUNCH_BACKGROUND") != "1" {
		log.Fatal("startupprobe requires TANGO_LAUNCH_BACKGROUND=1")
	}
	created := processCreation()
	app := tango.New(tango.Options{Name: "Tango startup probe", ID: "dev.tango.startupprobe", StartAccessory: true})
	var surface *tango.Surface
	var runner *ui.Runner
	var focused, presented bool
	app.OnReady(func() {
		var err error
		runner, surface, err = uihost.Open(app, uihost.Options{
			Surface: tango.SurfaceOptions{
				Title: "Tango startup probe", Width: 640, Height: 420,
				Kind: tango.KindPanel, Centered: true, Resizable: true,
			},
			OnFirstPresent: func(p uihost.FirstPresent) {
				presented = true
				focused = focused || surface.IsFocused() || processHasFocus()
				fmt.Printf("startup-probe created_unix_ns=%d present_unix_ns=%d renderer=%s focused=%t\n",
					created, p.ReturnedAt.UnixNano(), uihost.Renderer(runner), focused)
				app.Quit()
			},
		}, func(c *ui.Context) {
			ui.Column(c, func() {
				ui.Title(c, "Tango startup probe", 3)
				ui.Text(c, "Native canvas  ·  自绘界面")
				ui.Button(c, "Open")
			})
		}, ui.RunnerOptions{})
		if err != nil {
			log.Fatal(err)
		}
		focused = surface.IsFocused() || processHasFocus()
		surface.OnFocused(func() { focused = true })
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
	if !presented || focused {
		log.Fatalf("startupprobe: presented=%t, focused=%t", presented, focused)
	}
}
