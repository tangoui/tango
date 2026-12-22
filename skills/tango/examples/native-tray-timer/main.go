// Native Tray Timer pairs a countdown and tray menu with a saved checklist.
package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/service/paths"
	"github.com/tangoui/tango/sys/menu"
	"github.com/tangoui/tango/sys/tray"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/uihost"
)

const appID = "io.tangoui.examples.traytimer"

//go:embed timer.png
var trayIcon []byte

type task struct {
	ID   int64
	Text string
	Done bool
}

type timerPage struct {
	runner   *ui.Runner
	deadline *ui.Signal[time.Time]
	tasks    *ui.Collection[int64, *ui.Signal[task]]
	draft    *ui.Signal[string]
	file     string
}

func (p *timerPage) load() error {
	data, err := os.ReadFile(p.file)
	var saved []task
	switch {
	case errors.Is(err, os.ErrNotExist):
		saved = []task{{ID: 1, Text: "Pick a task for this focus session"}}
	case err != nil:
		return err
	default:
		if err := json.Unmarshal(data, &saved); err != nil {
			return err
		}
	}
	entries := make([]ui.Entry[int64, *ui.Signal[task]], 0, len(saved))
	for _, row := range saved {
		entries = append(entries, ui.Entry[int64, *ui.Signal[task]]{Key: row.ID, Val: ui.NewSignal(row)})
	}
	p.tasks = ui.NewCollection(entries...)
	return nil
}

func (p *timerPage) save() {
	if err := p.writeTasks(); err != nil {
		log.Printf("save checklist: %v", err)
	}
}

func (p *timerPage) writeTasks() error {
	if err := os.MkdirAll(filepath.Dir(p.file), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p.file), ".checklist-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	entries := p.tasks.Peek()
	saved := make([]task, 0, len(entries))
	for _, row := range entries {
		saved = append(saved, row.Val.Peek())
	}
	err = errors.Join(json.NewEncoder(f).Encode(saved), f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), p.file)
}

func (p *timerPage) start() {
	deadline := time.Now().Add(25 * time.Minute)
	p.deadline.Set(deadline)
	time.AfterFunc(time.Until(deadline), func() {
		p.runner.Post(func() {
			if p.deadline.Peek().Equal(deadline) {
				p.deadline.Set(time.Time{})
			}
		})
	})
}

func (p *timerPage) draw(c *ui.Context) {
	ui.Column(c, func() {
		ui.Card(c, "Focus timer").Body(func() {
			deadline := p.deadline.Get(c)
			seconds := int(max(0, time.Until(deadline)).Seconds() + 0.999)
			if deadline.IsZero() {
				seconds = 25 * 60
			} else if seconds > 0 {
				c.WakeAt(deadline.Add(-time.Duration(seconds-1) * time.Second))
			}
			ui.Row(c, func() {
				ui.Text(c, fmt.Sprintf("%02d:%02d", seconds/60, seconds%60))
				if ui.Button(c, "Start 25 minutes").Primary().Clicked() {
					p.start()
				}
			}, layout.Gap(12), layout.Middle())
		})
		ui.Card(c, "Checklist").Body(func() {
			ui.Column(c, func() {
				ui.Row(c, func() {
					input := ui.Input(c, p.draft).Placeholder("New task").Layout(layout.Grow(1))
					if ui.Button(c, "Add").Clicked() || input.Submitted() {
						if text := strings.TrimSpace(p.draft.Peek()); text != "" {
							id := time.Now().UnixNano()
							p.tasks.Insert(-1, id, ui.NewSignal(task{ID: id, Text: text}))
							p.draft.Set("")
							p.save()
						}
					}
				}, layout.Gap(8))
				p.tasks.Range(c, 0, p.tasks.Len(c), func(_ int, id int64, row *ui.Signal[task]) bool {
					ui.Scope(c, id, func() {
						done := ui.Field(row, func(t *task) *bool { return &t.Done })
						ui.Row(c, func() {
							if ui.Checkbox(c, row.Get(c).Text, done).Changed() {
								p.save()
							}
							ui.Spacer(c)
							if ui.Button(c, "Remove").Clicked() {
								p.tasks.Remove(id)
								p.save()
							}
						}, layout.Gap(8), layout.Middle())
					})
					return true
				})
			}, layout.Gap(8))
		})
	}, layout.Pad(24), layout.Gap(16))
}

func installMenus(app *tango.App, s *tango.Surface, page *timerPage) {
	bar := menu.New()
	bar.Submenu("Tray Timer").Role(menu.Quit)
	bar.Submenu("Timer").Add("Start 25 minutes", func() {
		page.runner.Post(page.start)
	}).Accelerator = "CmdOrCtrl+T"
	bar.Role(menu.EditMenu)
	if err := menu.SetAppMenu(app, bar); err != nil {
		log.Print(err)
	}

	t, err := tray.New(app, tray.Options{Icon: trayIcon, Tooltip: "Tray Timer", Template: true})
	if err != nil {
		log.Print(err)
		return
	}
	m := menu.New()
	var toggle *menu.Item
	toggle = m.Add("Hide window", func() {
		if s.IsVisible() {
			s.Hide()
			toggle.SetLabel("Show window")
		} else {
			s.Show()
			s.Focus()
			toggle.SetLabel("Hide window")
		}
		if err := m.Update(); err != nil {
			log.Print(err)
		}
	})
	m.Add("Quit", app.Quit)
	if err := t.SetMenu(m); err != nil {
		log.Print(err)
	}
}

func main() {
	dir := flag.String("data-dir", "", "directory for the saved checklist")
	flag.Parse()
	if *dir == "" {
		var err error
		*dir, err = paths.Data(appID)
		if err != nil {
			log.Fatal(err)
		}
	}
	page := &timerPage{deadline: ui.NewSignal(time.Time{}), draft: ui.NewSignal(""), file: filepath.Join(*dir, "checklist.json")}
	if err := page.load(); err != nil {
		log.Fatal(err)
	}
	app := tango.New(tango.Options{Name: "Tray Timer", ID: appID})
	app.OnReady(func() {
		runner, surface, err := uihost.Open(app, uihost.Options{Surface: tango.SurfaceOptions{
			Title: "Tray Timer", Width: 620, Height: 430, Resizable: true,
		}}, page.draw, ui.RunnerOptions{})
		if err != nil {
			log.Fatal(err)
		}
		page.runner = runner
		installMenus(app, surface, page)
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
