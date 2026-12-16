//go:build darwin || linux || windows

package main

import (
	"fmt"
	"image"
	"math"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/internal/render/gpu/d3d11"
	"github.com/tangoui/tango/internal/render/gpu/gl"
	"github.com/tangoui/tango/internal/render/gpu/metal"
	"github.com/tangoui/tango/scripts/perf/surveyclock"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/editor"
	editortheme "github.com/tangoui/tango/ui/editor/theme"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
)

type surveyWindow struct {
	hintWin
	presented time.Time
}

func (w *surveyWindow) Present(*image.RGBA) error {
	w.presented = surveyclock.Now()
	return nil
}

func (w *surveyWindow) PresentDamage(img *image.RGBA, _ []image.Rectangle) error {
	return w.Present(img)
}

type surveyDevice interface {
	gpu.Device
	ReadPixels() (*image.RGBA, error)
	Close()
}

type surveyGPU struct {
	surveyDevice
	submit                  time.Duration
	gpuTime                 time.Duration
	batches, draws, uploads int
}

func (d *surveyGPU) Retained(size image.Point) bool {
	if r, ok := d.surveyDevice.(interface{ Retained(image.Point) bool }); ok {
		return r.Retained(size)
	}
	return false
}

func (d *surveyGPU) Execute(f *gpu.Frame) error {
	start := surveyclock.Now()
	err := d.surveyDevice.Execute(f)
	d.submit += surveyclock.Since(start)
	d.batches += len(f.Batches)
	for _, u := range f.ImageUploads {
		d.uploads += u.Size.X * u.Size.Y * 4
	}
	countUploads := func(uploads []gpu.Upload) {
		for _, u := range uploads {
			bytes := 1
			switch u.Tex {
			case gpu.TexColor:
				bytes = 4
			case gpu.TexRamp:
				bytes = 8
			}
			d.uploads += u.Rect.Dx() * u.Rect.Dy() * bytes
		}
	}
	countUploads(f.Uploads)
	for _, b := range f.Batches {
		countUploads(b.Uploads)
		if len(b.Instances) == 0 {
			continue
		}
		if len(f.Dirty) == 0 || b.Target != 0 {
			d.draws++
			continue
		}
		for _, rect := range f.Dirty {
			if b.Scissor.Empty() || b.Scissor.Overlaps(rect) {
				d.draws++
			}
		}
	}
	return err
}

func surveyNewGPU(t *testing.T) (*surveyGPU, string) {
	t.Helper()
	var d surveyDevice
	var err error
	kind := ""
	switch runtime.GOOS {
	case "darwin":
		d, err = metal.NewDevice()
		kind = "metal"
	case "windows":
		d, err = d3d11.NewDevice()
		kind = "d3d11"
	case "linux":
		d, err = gl.NewDevice()
		kind = "gl"
	}
	if err != nil {
		t.Skipf("%s device unavailable: %v", kind, err)
	}
	s := &surveyGPU{surveyDevice: d}
	if m, ok := d.(*metal.Device); ok {
		m.SetTimeline(func(frame metal.Timing) {
			if frame.Kind == "frame" && frame.GPUKnown {
				s.gpuTime += frame.GPUEnd - frame.GPUStart
			}
		})
	}
	return s, kind
}

type surveyRenderer struct {
	paint.Renderer
	start   time.Time
	elapsed time.Duration
}

func (r *surveyRenderer) Render(l *paint.List, size geom.Size, scale float32) error {
	r.start = surveyclock.Now()
	err := r.Renderer.Render(l, size, scale)
	r.elapsed += surveyclock.Since(r.start)
	return err
}

func surveyCase(t *testing.T, scene string) (func(*ui.Context), func(*ui.Runner, int), func()) {
	t.Helper()
	empty := func() {}
	switch scene {
	case "gallery":
		dash = newDash()
		return dashboard, func(r *ui.Runner, i int) {
			r.HandleEvent(input.Pointer{Kind: input.Move, Pos: geom.Pt(500+float32(i%2)*200, 500)})
		}, empty
	case "gallery-page":
		dash = newDash()
		return dashboard, func(r *ui.Runner, i int) {
			dash.page.Set(1 + i%2)
			r.Invalidate()
		}, empty
	case "table-hover":
		page, ok := gallery.Find("TableBasic")
		if !ok {
			t.Fatal("TableBasic missing from gallery")
		}
		return page.Render, func(r *ui.Runner, i int) {
			r.HandleEvent(input.Pointer{Kind: input.Move, Pos: geom.Pt(120, 176+float32(i%2)*56)})
		}, empty
	case "list100k":
		var list *ui.VirtualListW
		return func(c *ui.Context) {
				list = ui.VirtualList(c, 100000, 24, func(i int) { ui.Text(c, "项目 Row "+strconv.Itoa(i)) }, layout.Grow(1)).Height(640)
			}, func(r *ui.Runner, i int) {
				if i == -1 && list.Offset() <= 0 {
					t.Fatal("list never scrolled")
				}
				r.HandleEvent(input.Scroll{Pos: geom.Pt(360, 300), DY: 48})
			}, empty
	case "editor-type", "editor-scroll":
		st := editor.NewState(strings.Repeat("const price = calculateTotal(items); // 中英混排示例\n", 20000), "survey.ts", editortheme.Base("vs-dark"))
		var vw *editor.ViewW
		initial := st.Snapshot().Len()
		return func(c *ui.Context) {
				vw = editor.View(c, st)
			}, func(r *ui.Runner, i int) {
				switch {
				case i == -1:
					if scene == "editor-type" && st.Snapshot().Len() <= initial {
						t.Fatal("editor never received text")
					}
					if scene == "editor-scroll" && st.Viewport.TopLine <= 0 {
						t.Fatal("editor never scrolled")
					}
				case scene == "editor-scroll":
					r.HandleEvent(input.Scroll{Pos: geom.Pt(480, 340), DY: 48})
				default:
					r.Context().SetFocus(vw.Box().ID())
					r.HandleEvent(input.TextInput{Text: "x"})
				}
			}, st.Close
	}
	t.Fatalf("unknown scene %s", scene)
	return nil, nil, nil
}

func TestPerfSurveyFrames(t *testing.T) {
	if !slices.Contains(os.Args, "survey-r2-frames") {
		t.Skip("measurement only: pass -args survey-r2-frames")
	}
	for _, scene := range []string{"gallery", "gallery-page", "editor-type", "editor-scroll", "list100k", "table-hover"} {
		t.Run(scene, func(t *testing.T) {
			for pair := range 5 {
				arms := []string{"cpu", "gpu", "noop"}
				if pair%2 != 0 {
					slices.Reverse(arms)
				}
				for _, arm := range arms {
					t.Run(fmt.Sprintf("%d-%s", pair+1, arm), func(t *testing.T) {
						surveyFrames(t, scene, pair+1, arm)
					})
				}
			}
		})
	}
}

func surveyFrames(t *testing.T, scene string, pair int, arm string) {
	t.Helper()
	page, event, cleanup := surveyCase(t, scene)
	defer cleanup()
	w := &surveyWindow{hintWin: hintWin{size: geom.Size{W: 1080, H: 720}}}
	now := time.Unix(1700000000, 0)
	var build time.Duration
	var renderer paint.Renderer
	var timed *surveyRenderer
	var device *surveyGPU
	backend := arm
	switch arm {
	case "noop":
		timed = &surveyRenderer{Renderer: nopRenderer{}}
	case "gpu":
		device, backend = surveyNewGPU(t)
		defer device.Close()
		renderer := gpu.NewRenderer(device)
		renderer.SetVerify(false) // Match release renderers instead of comparing each partial frame to a CPU replay.
		timed = &surveyRenderer{Renderer: renderer}
	}
	if timed != nil {
		renderer = timed
	}
	r := ui.NewRunner(func(c *ui.Context) {
		start := surveyclock.Now()
		page(c)
		build += surveyclock.Since(start)
	}, ui.RunnerOptions{Clock: func() time.Time { return now }, NoAnimations: true, Renderer: renderer})
	defer r.Close()
	r.Attach(w)
	frame := func() {
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	frame()
	var stats strings.Builder
	for i := range 132 {
		now = now.Add(16 * time.Millisecond)
		build = 0
		if timed != nil {
			timed.start, timed.elapsed = time.Time{}, 0
		}
		if device != nil {
			device.submit, device.gpuTime = 0, 0
			device.batches, device.draws, device.uploads = 0, 0, 0
		}
		start := surveyclock.Now()
		event(r, i)
		frame()
		ns := surveyclock.Since(start).Nanoseconds()
		beforeRender := w.presented.Sub(start).Nanoseconds()
		render, submit, gpuNS := int64(-1), int64(-1), int64(-1)
		batches, draws, uploadBytes := -1, -1, -1
		if timed != nil {
			beforeRender, render = timed.start.Sub(start).Nanoseconds(), timed.elapsed.Nanoseconds()
		}
		if device != nil {
			submit = device.submit.Nanoseconds()
			batches, draws, uploadBytes = device.batches, device.draws, device.uploads
			if m, ok := device.surveyDevice.(*metal.Device); ok {
				if err := m.Wait(); err != nil {
					t.Fatal(err)
				}
				if device.gpuTime > 0 {
					gpuNS = device.gpuTime.Nanoseconds()
				}
			}
		}
		if i >= 12 {
			fmt.Fprintf(&stats, "FRAME %s %d %s %d %d %d %d %d %d %d %d %d %d %d\n",
				scene, pair, backend, i, ns, build.Nanoseconds(), beforeRender, render, submit, gpuNS,
				len(r.List().Ops), batches, draws, uploadBytes)
		}
	}
	event(r, -1)
	if device != nil {
		if _, err := device.ReadPixels(); err != nil {
			t.Fatal(err)
		}
	}
	fmt.Print(stats.String())
}

func TestPerfSurveyText(t *testing.T) {
	if !slices.Contains(os.Args, "survey-r2-text") {
		t.Skip("measurement only: pass -args survey-r2-text")
	}
	for _, content := range []struct{ name, line string }{
		{"latin", "The quick brown fox jumps over the lazy dog and finds another route. "},
		{"mixed", "Tango 编辑器逐行排版，英文 Latin text 与中文混排，保留正确断行。 "},
	} {
		for pair := range 5 {
			engines := []bool{true, false}
			if pair%2 != 0 {
				slices.Reverse(engines)
			}
			for _, useSystem := range engines {
				previous := text.UseSystemEngine(useSystem)
				surveyText(t, content.name, content.line, pair+1, useSystem)
				text.UseSystemEngine(previous)
			}
		}
	}
}

func surveyText(t *testing.T, name, line string, pair int, system bool) {
	t.Helper()
	body := strings.Repeat(line, 180)
	style := text.Style{Size: 14}
	cache := make([]int64, 21)
	for _, wrap := range []bool{false, true} {
		for i := range cache {
			text.TrimCaches()
			start := surveyclock.Now()
			l := text.Shape(body, style, text.Options{NoWrap: !wrap, MaxWidth: 740})
			cache[i] = surveyclock.Since(start).Nanoseconds()
			if l.Width == 0 {
				t.Fatal("text did not shape")
			}
		}
		slices.Sort(cache)
		fmt.Printf("TEXT %s %d %s requested_system=%t wrap=%t n=%d p50=%d p95=%d\n",
			name, pair, text.Engine(), system, wrap, len(cache), cache[len(cache)/2], cache[int(math.Ceil(.95*float64(len(cache))))-1])
	}
}
