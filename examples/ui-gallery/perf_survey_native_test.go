//go:build darwin || linux || windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/uihost"
)

func init() {
	if os.Getenv("TANGO_SURVEY_NATIVE_CHILD") == "1" {
		runtime.LockOSThread()
	}
}

func TestMain(m *testing.M) {
	if os.Getenv("TANGO_SURVEY_NATIVE_CHILD") == "1" {
		surveyNativeChild()
		return
	}
	os.Exit(m.Run())
}

func TestPerfSurveyNative(t *testing.T) {
	if !slices.Contains(os.Args, "survey-r2-native") {
		t.Skip("measurement only: pass -args survey-r2-native")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "linux" && os.Getenv("TANGO_SURVEY_ISOLATED_DISPLAY") != "1" {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "xvfb-run", "-a", exe, "-test.run", "^TestPerfSurveyNative$", "-test.v", "survey-r2-native")
		cmd.WaitDelay = 2 * time.Second
		cmd.Env = append(os.Environ(), "TANGO_SURVEY_ISOLATED_DISPLAY=1", "GDK_BACKEND=x11", "WAYLAND_DISPLAY=")
		out, err := cmd.CombinedOutput()
		fmt.Print(string(out))
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	for pair := range 5 {
		arms := []string{"default", "gpu", "cpu"}
		if pair%2 != 0 {
			slices.Reverse(arms)
		}
		for _, arm := range arms {
			func() {
				ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, exe)
				renderer := arm
				if arm == "default" {
					renderer = ""
				}
				cmd.Env = append(os.Environ(), "TANGO_SURVEY_NATIVE_CHILD=1", "TANGO_STARTUP_TRACE=1",
					"TANGO_LAUNCH_BACKGROUND=1", "TANGO_RENDERER="+renderer)
				start := time.Now()
				out, err := cmd.CombinedOutput()
				fmt.Printf("NATIVE pair=%d arm=%s parent_unix_ns=%d\n%s", pair+1, arm, start.UnixNano(), out)
				if err != nil {
					t.Errorf("pair %d %s: %v", pair+1, arm, err)
				}
			}()
		}
	}
}

// TestPerfSurveyStartupApps lets xtest dispatch the two release executables
// through a private X display on its Linux target.
func TestPerfSurveyStartupApps(t *testing.T) {
	if !slices.Contains(os.Args, "survey-r2-startup-apps") {
		t.Skip("measurement only: pass -args survey-r2-startup-apps")
	}
	if runtime.GOOS != "linux" {
		t.Skip("xtest startup dispatcher is for private Linux displays")
	}
	cmd := exec.CommandContext(t.Context(), "xvfb-run", "-a", "python3", "scripts/perf/r2-startup.py")
	cmd.Dir = "../.."
	cmd.Env = append(os.Environ(), "TANGO_SURVEY_ISOLATED_DISPLAY=1", "GDK_BACKEND=x11", "WAYLAND_DISPLAY=")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}

func surveyNativeChild() {
	if os.Getenv("TANGO_LAUNCH_BACKGROUND") != "1" ||
		runtime.GOOS == "linux" && os.Getenv("TANGO_SURVEY_ISOLATED_DISPLAY") != "1" {
		fmt.Fprintln(os.Stderr, "survey requires a background window and an isolated display on Linux")
		os.Exit(2)
	}
	app := tango.New(tango.Options{Name: "Tango performance survey", ID: "dev.tango.perfsurvey", StartAccessory: true})
	var runner *ui.Runner
	var surface *tango.Surface
	populated := ui.NewSignal(false)
	activity := ui.NewSignal(0)
	var presented bool
	var ended bool
	sample := func(stage string) {
		fmt.Printf("MEMORY_BEFORE stage=%s renderer=%s pid=%d\n", stage, uihost.Renderer(runner), os.Getpid())
		if err := surveyReadMemory(stage); err != nil {
			fmt.Fprintf(os.Stderr, "memory: %v\n", err)
		}
	}
	after := func(fn func()) { time.AfterFunc(400*time.Millisecond, func() { app.Post(fn) }) }
	app.OnReady(func() {
		dash = newDash()
		var err error
		runner, surface, err = uihost.Open(app, uihost.Options{
			Surface: tango.SurfaceOptions{
				Title: "Tango gallery performance survey", Width: 1080, Height: 720, Kind: tango.KindPanel,
			},
			OnFirstPresent: func(p uihost.FirstPresent) {
				presented = true
				fmt.Printf("NATIVE_PRESENT unix_ns=%d\n", p.ReturnedAt.UnixNano())
				after(func() {
					sample("idle")
					populated.Set(true)
					after(func() {
						sample("list100k")
						afterActivity := func() {
							sample("after-activity")
							text.TrimFontCaches()
							runner.TrimCaches()
							after(func() {
								sample("after-trim")
								ended = true
								app.Quit()
							})
						}
						surveyWindowActivity(app, runner, activity, afterActivity)
					})
				})
			},
		}, func(c *ui.Context) {
			if !populated.Get(c) {
				dashboard(c)
				return
			}
			ui.Text(c, fmt.Sprintf("更新 %d", activity.Get(c)))
			ui.VirtualList(c, 100000, 26, func(i int) {
				ui.Text(c, fmt.Sprintf("项目 %d  ·  Row with mixed text", i))
			}, layout.W(950)).Height(660)
		}, ui.RunnerOptions{NoAnimations: true})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			app.Quit()
			return
		}
		if runtime.GOOS == "windows" && surface.IsFocused() {
			fmt.Fprintln(os.Stderr, "panel unexpectedly obtained focus")
			app.Quit()
		}
	})
	if err := app.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !presented || !ended {
		os.Exit(1)
	}
}

// Keep the default native window changing until its normal sustained-frame
// promotion runs. The probe sends no platform input or focus events.
func surveyWindowActivity(app *tango.App, runner *ui.Runner, activity *ui.Signal[int], done func()) {
	if uihost.Renderer(runner) != "native" || activity.Peek() == 90 {
		done()
		return
	}
	activity.Update(func(n int) int { return n + 1 })
	time.AfterFunc(time.Second/60, func() {
		app.Post(func() { surveyWindowActivity(app, runner, activity, done) })
	})
}

var surveyWorkingSet func() (uintptr, error) // assigned only on Windows

func surveyReadMemory(stage string) error {
	switch runtime.GOOS {
	case "darwin":
		out, err := exec.Command("/usr/bin/footprint", "-p", fmt.Sprint(os.Getpid()),
			"-f", "bytes", "--noCategories").CombinedOutput()
		fmt.Printf("FOOTPRINT %s\n%s", stage, out)
		return err
	case "windows":
		bytes, err := surveyWorkingSet()
		if err == nil {
			fmt.Printf("MEMORY %s working_set_bytes %d\n", stage, bytes)
		}
		return err
	default:
		b, err := os.ReadFile("/proc/self/status")
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "VmRSS:") {
				fmt.Printf("MEMORY %s rss_kib %s\n", stage, strings.Fields(line)[1])
			}
		}
		return err
	}
}
