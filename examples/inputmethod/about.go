package main

import (
	"path"
	"path/filepath"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/theme"
	"github.com/tangoui/tango/uihost"
)

// version matches "version" in tan.json (TestVersionMatchesTanJSON).
const version = "0.1.0"

// aboutVisibleFor is how long the About card stays up unless clicked.
const aboutVisibleFor = 4 * time.Second

// logDir is where the input method writes ime.log. The system starts the
// input method with stdout and stderr discarded, so the log file is the
// only place its messages can be read.
func logDir(goos, home, cache, xdgState string) string {
	switch goos {
	case "windows":
		if cache == "" {
			return ""
		}
		return filepath.Join(cache, "Tango Pinyin")
	// macOS and Linux paths always use slashes, whatever the build host.
	case "darwin":
		if home == "" {
			return ""
		}
		return path.Join(home, "Library", "Logs", "Tango Pinyin")
	default:
		if path.IsAbs(xdgState) {
			return path.Join(xdgState, "tango-pinyin")
		}
		if home == "" {
			return ""
		}
		return path.Join(home, ".local", "state", "tango-pinyin")
	}
}

func aboutText(v string) (title, body string) {
	body = "Tango 输入法示例"
	if v != "" {
		body = "版本 " + v + " · " + body
	}
	return "Tango Pinyin", body
}

// aboutBounds centres a w×h card horizontally in work, a quarter of the
// way down, clamped inside it.
func aboutBounds(w, h int, work tango.Rect) tango.Rect {
	w, h = min(w, work.Width), min(h, work.Height)
	x := work.X + (work.Width-w)/2
	y := min(work.Y+work.Height/4, work.Y+work.Height-h)
	return tango.Rect{X: x, Y: y, Width: w, Height: h}
}

// aboutCard is a KindOverlay card: an input method never becomes the
// active app, so an ordinary window could not come to the front.
type aboutCard struct {
	app     *tango.App
	surface *tango.Surface
	runner  *ui.Runner
	hideAt  time.Time
}

func newAboutCard(app *tango.App) (*aboutCard, error) {
	th := theme.AntDesign()
	th.BgLayout = theme.Color{}
	a := &aboutCard{app: app}
	r, s, err := uihost.Open(app, uihost.Options{Surface: tango.SurfaceOptions{
		Title: "关于 Tango Pinyin", Kind: tango.KindOverlay, Hidden: true, Auxiliary: true,
		Width: 320, Height: 120, Appearance: tango.Appearance{Transparent: true},
	}}, a.page, ui.RunnerOptions{Theme: th})
	if err != nil {
		return nil, err
	}
	a.surface, a.runner = s, r
	return a, nil
}

func (a *aboutCard) page(c *ui.Context) {
	th := c.Theme
	title, body := aboutText(version)
	ui.Column(c, func() {
		ui.Title(c, title, 4)
		ui.Text(c, body)
		if ui.Button(c, "知道了").Small().Clicked() {
			a.app.Post(a.hide)
		}
	}, layout.Fill(), layout.Pad(th.PaddingLG), layout.Gap(th.PaddingXS)).
		Bg(th.BgElevated).Radius(th.RadiusLG)
}

func (a *aboutCard) show() {
	display, err := screen.Primary(a.app)
	if err != nil {
		return
	}
	a.surface.SetBounds(aboutBounds(320, 120, display.WorkArea))
	a.surface.Show()
	// Redraw the native about panel after the host shows it.
	a.runner.Invalidate()
	a.hideAt = time.Now().Add(aboutVisibleFor)
	time.AfterFunc(aboutVisibleFor, func() {
		a.app.Post(func() {
			if !time.Now().Before(a.hideAt) {
				a.hide()
			}
		})
	})
}

func (a *aboutCard) hide() { a.surface.Hide() }
