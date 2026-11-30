// Command trayonly-demo demonstrates a tray daemon and a window process
// shipped together in a main application and its macOS helper app.
package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/appctl"
	"github.com/tangoui/tango/sys/menu"
	"github.com/tangoui/tango/sys/notify"
	"github.com/tangoui/tango/sys/single"
	"github.com/tangoui/tango/sys/tray"
)

const (
	appID        = "dev.tango.trayonly-demo"
	daemonHelper = "daemon"
)

func parseLaunchRole(args []string, executable string) (string, []string) {
	if len(args) > 0 && (args[0] == daemonHelper || args[0] == "window") {
		return args[0], args[1:]
	}
	if filepath.Base(executable) == daemonHelper && filepath.Base(filepath.Dir(executable)) == "MacOS" {
		return daemonHelper, args
	}
	return "window", args
}

func notificationArgs(role, action, id, data string) []string {
	return []string{role, action, id, base64.RawURLEncoding.EncodeToString([]byte(data))}
}

func notificationTarget(args []string, action string) (id, data string, ok bool) {
	if len(args) != 3 || args[0] != action || args[1] == "" {
		return "", "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(args[2])
	return args[1], string(raw), err == nil
}

func main() {
	executable, _ := os.Executable()
	role, args := parseLaunchRole(os.Args[1:], executable)
	log.SetPrefix("")
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	if f := openLog(); f != nil {
		defer f.Close()
		log.SetOutput(f)
	}
	log.SetPrefix(role + " ")
	log.Printf("START pid=%d", os.Getpid())
	daemon := role == daemonHelper
	quitOnLastClose := !daemon
	app := tango.New(tango.Options{
		Name: "Tray Only Demo", ID: appID, QuitOnLastClose: &quitOnLastClose,
		StartAccessory: daemon,
		Assets: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!doctype html><title>Tray Only Demo</title><p>The window process is running.</p>"))
		}),
	})

	var command func([]string)
	if daemon {
		command = daemonRole(app)
	} else {
		command = windowRole(app)
	}
	primary, err := single.Claim(app, single.Options{
		Key: appID + "." + role, NoFocus: true,
		OnSecondInstance: func(forwarded []string, _ string) {
			_, commandArgs := parseLaunchRole(forwarded, executable)
			log.Printf("IPC pid=%d args=%q", os.Getpid(), commandArgs)
			command(commandArgs)
		},
	})
	if err != nil {
		log.Printf("single instance: %v", err)
		return
	}
	if !primary {
		log.Printf("FORWARDED pid=%d", os.Getpid())
		return
	}
	app.OnReady(func() {
		log.Printf("READY pid=%d surfaces=%d", os.Getpid(), len(app.Surfaces()))
		command(args)
	})
	if err := app.Run(); err != nil {
		log.Printf("run: %v", err)
	}
	log.Printf("EXIT pid=%d", os.Getpid())
}

func openLog() *os.File {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil
	}
	dir := filepath.Join(cache, appID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil
	}
	f, err := os.OpenFile(filepath.Join(dir, "demo.log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		log.Printf("open demo log: %v", err)
	}
	return f
}

func daemonRole(app *tango.App) func([]string) {
	open := func() { startRole("window") }
	send := func() {
		go func() {
			log.Printf("PERMISSION_REQUEST pid=%d", os.Getpid())
			ok, err := notify.RequestPermission(app)
			log.Printf("PERMISSION pid=%d granted=%t err=%v", os.Getpid(), ok, err)
			if err != nil || !ok {
				return
			}
			for _, data := range []string{"session-1/pane-1", "session-2/pane-2"} {
				id, err := notify.Send(app, notify.Message{
					Title: "Tray Only Demo", Subtitle: data,
					Body: "An agent is waiting for approval", Silent: true, Data: data,
				})
				log.Printf("SENT id=%q data=%q err=%v", id, data, err)
			}
		}()
	}
	remove := func(id string) {
		err := notify.RemoveDelivered(app, id)
		log.Printf("REMOVE id=%q err=%v", id, err)
	}
	clearNotes := func() {
		log.Printf("REMOVE_ALL err=%v", notify.RemoveAllDelivered(app))
	}
	markRead := func(id, data string) {
		log.Printf("READ pid=%d id=%q data=%q", os.Getpid(), id, data)
		remove(id)
	}
	notify.OnClickWithData(app, func(id, data string) {
		log.Printf("CLICK pid=%d id=%q data=%q", os.Getpid(), id, data)
		markRead(id, data)
		startRole(notificationArgs("window", "--target", id, data)...)
	})
	app.OnReady(func() {
		icon, err := tray.New(app, tray.Options{Icon: statusIcon(), Template: true, Tooltip: "Tray Only Demo"})
		if err != nil {
			log.Printf("tray: %v", err)
			app.Quit()
			return
		}
		m := menu.New()
		m.Add("Open Window", open)
		m.Add("Send Test Notification", send)
		m.Add("Clear Test Notifications", clearNotes)
		m.Add("Quit Daemon", app.Quit)
		if err := icon.SetMenu(m); err != nil {
			log.Printf("tray menu: %v", err)
			app.Quit()
		}
	})
	return func(args []string) {
		if id, data, ok := notificationTarget(args, "--clicked"); ok {
			markRead(id, data)
			return
		}
		if len(args) == 0 {
			return
		}
		switch args[0] {
		case "--open":
			open()
		case "--send":
			send()
		case "--remove":
			if len(args) == 2 {
				remove(args[1])
			}
		case "--clear":
			clearNotes()
		case "--quit":
			app.Quit()
		case "--probe-last-window":
			s, err := app.NewSurface(tango.SurfaceOptions{Title: "Daemon lifecycle probe", Hidden: true})
			if err != nil {
				log.Printf("lifecycle probe: %v", err)
				return
			}
			s.OnClosed(func() { log.Printf("PROBE_CLOSED pid=%d surfaces=%d", os.Getpid(), len(app.Surfaces())) })
			s.Close()
		}
	}
}

func windowRole(app *tango.App) func([]string) {
	var win *tango.Surface
	var pendingTarget string
	showTarget := func(id, data string) {
		log.Printf("TARGET pid=%d id=%q data=%q", os.Getpid(), id, data)
		if win == nil {
			pendingTarget = data
			return
		}
		win.SetTitle("Tray Only Demo — " + data)
		if os.Getenv("TANGO_LAUNCH_BACKGROUND") != "1" {
			win.Show()
			win.Focus()
		}
	}
	notify.OnClickWithData(app, func(id, data string) {
		log.Printf("CLICK pid=%d id=%q data=%q", os.Getpid(), id, data)
		showTarget(id, data)
		err := notify.RemoveDelivered(app, id)
		log.Printf("REMOVE id=%q err=%v", id, err)
		startRole(notificationArgs(daemonHelper, "--clicked", id, data)...)
	})
	app.OnReady(func() {
		var err error
		win, err = app.NewSurface(tango.SurfaceOptions{Title: "Tray Only Demo", Width: 400, Height: 200})
		if err != nil {
			log.Printf("window: %v", err)
			app.Quit()
			return
		}
		if pendingTarget != "" {
			win.SetTitle("Tray Only Demo — " + pendingTarget)
		}
	})
	return func(args []string) {
		if id, data, ok := notificationTarget(args, "--target"); ok {
			showTarget(id, data)
		} else if len(args) > 0 && args[0] == "--start-daemon" {
			startRole(append([]string{daemonHelper}, args[1:]...)...)
		} else if win != nil && len(args) > 0 && args[0] == "--close" {
			win.Close()
		} else if win != nil && len(args) == 0 && os.Getenv("TANGO_LAUNCH_BACKGROUND") != "1" {
			win.Show()
			win.Focus()
		}
	}
}

func startRole(args ...string) {
	launch := appctl.LaunchMain
	if args[0] == daemonHelper {
		launch = func(args ...string) error { return appctl.LaunchHelper(daemonHelper, args...) }
	}
	if err := launch(args...); err != nil {
		log.Printf("launch %q: %v", args[0], err)
	}
}

func statusIcon() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 36, 36))
	for y := 6; y < 30; y++ {
		for x := 6; x < 30; x++ {
			if (x-18)*(x-18)+(y-18)*(y-18) < 144 {
				img.SetNRGBA(x, y, color.NRGBA{A: 255})
			}
		}
	}
	var out bytes.Buffer
	_ = png.Encode(&out, img)
	return out.Bytes()
}
