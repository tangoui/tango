package main

import (
	"bytes"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

var visualRebuildDebt = map[string]string{}

// Gallery tests inspect the retained runner without adding public test APIs.
func scopeRuns(r *ui.Runner) uint64 {
	var runs func(reflect.Value) uint64
	runs = func(s reflect.Value) uint64 {
		scope := s.Elem()
		total := scope.FieldByName("runs").Uint()
		kids := scope.FieldByName("kids")
		for i := 0; i < kids.Len(); i++ {
			total += runs(kids.Index(i))
		}
		return total
	}
	return runs(reflect.ValueOf(r.Context()).Elem().FieldByName("rootScope"))
}

func visualTargets(r *ui.Runner) []geom.Point {
	hits := reflect.ValueOf(r.Context()).Elem().FieldByName("hits")
	points := make([]geom.Point, 0, hits.Len())
	seen := make(map[geom.Point]bool, hits.Len())
	for i := 0; i < hits.Len(); i++ {
		rect := hits.Index(i).FieldByName("rect")
		p := geom.Pt(float32(rect.FieldByName("X").Float()+rect.FieldByName("W").Float()/2),
			float32(rect.FieldByName("Y").Float()+rect.FieldByName("H").Float()/2))
		if !seen[p] {
			seen[p] = true
			points = append(points, p)
		}
	}
	return points
}

func hoverSweep(r *ui.Runner, trace *visualReadTrace) (reruns int) {
	for _, p := range visualTargets(r) {
		n, err := visualFrame(r, input.Pointer{Kind: input.Move, Pos: p}, trace)
		if err != nil {
			panic(err)
		}
		reruns += n
	}
	return reruns
}

// Observe visual dependencies invalidated by this event. Advance the
// independent work queued by the previous frame before tracing the event.
func visualFrame(r *ui.Runner, event input.Event, trace *visualReadTrace) (int, error) {
	if err := r.Frame(); err != nil {
		return 0, err
	}
	trace.beginEvent()
	r.HandleEvent(event)
	if err := r.Frame(); err != nil {
		return 0, err
	}
	builds := trace.builtinRuns()
	if builds > 0 {
		trace.rememberFailure()
	}
	return builds, nil
}

func TestBuiltinVisualStateDoesNotRebuild(t *testing.T) {
	for _, p := range gallery.Pages() {
		if gallery.IsVariant(p) {
			continue
		}
		t.Run(p.Name, func(t *testing.T) {
			r, trace := newVisualRunner(p)
			defer r.Close()
			defer trace.logApplicationReads(t)
			reruns := hoverSweep(r, trace)
			tabRuns := 0
			seen := make(map[ui.ID]bool)
			for step := 0; step <= len(visualTargets(r)); step++ {
				n, err := visualFrame(r, visualTab(r), trace)
				if err != nil {
					t.Fatal(err)
				}
				tabRuns += n
				id := r.Context().Focused()
				if id == 0 || seen[id] {
					break
				}
				seen[id] = true
			}
			if reruns != 0 || tabRuns != 0 {
				t.Logf("内置读取点 %v", slices.Sorted(maps.Keys(trace.fail)))
				t.Fatalf("visual changes caused %d hover builds and %d Tab builds", reruns, tabRuns)
			}
		})
	}
}

func TestVisualSweepApplicationRead(t *testing.T) {
	updates := 0
	p := gallery.Page{Render: func(c *ui.Context) {
		updates++
		if ui.Div(c, layout.Size(80, 60)).Interact(input.CursorDefault).Hovered() {
			ui.Text(c, "hover")
		}
	}}
	r, trace := newVisualRunner(p)
	defer r.Close()
	before := updates
	builds, err := visualFrame(r, input.Pointer{Kind: input.Move, Pos: geom.Pt(25, 25)}, trace)
	if err != nil {
		t.Fatal(err)
	}
	if updates == before || builds != 0 {
		t.Fatalf("got %d application builds, of which %d were attributed to built-ins", updates-before, builds)
	}
}

func visualTab(r *ui.Runner) input.KeyEvent {
	ev := input.KeyEvent{Key: input.KeyTab, Down: true}
	c := reflect.ValueOf(r.Context()).Elem()
	if captured := c.FieldByName("tabCap").FieldByName("cur").Uint(); captured != 0 && ui.ID(captured) == r.Context().Focused() {
		ev.Mods = input.ModCtrl
	}
	return ev
}

func drawingOps(list *paint.List) []paint.Op {
	ops := make([]paint.Op, 0, len(list.Ops))
	for _, op := range list.Ops {
		switch op.(type) {
		case paint.Damage, paint.ScrollRegion:
		default:
			ops = append(ops, op)
		}
	}
	return ops
}

func TestVisualFramesMatchFullRebuild(t *testing.T) {
	checkVisualFramesMatchFullRebuild(t, nil, false)
}

func TestArcoVisualFramesMatchFullRebuild(t *testing.T) {
	for _, mode := range []struct {
		name  string
		theme *theme.Theme
		rtl   bool
	}{
		{"light", theme.Arco(), false},
		{"dark", theme.Arco(theme.Dark()), false},
		{"light-compact-rtl", theme.Arco(theme.Compact()), true},
		{"dark-compact-rtl", theme.Arco(theme.Dark(), theme.Compact()), true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			checkVisualFramesMatchFullRebuild(t, mode.theme, mode.rtl)
		})
	}
}

func checkVisualFramesMatchFullRebuild(t *testing.T, th *theme.Theme, rtl bool) {
	t.Helper()
	for _, p := range gallery.Pages() {
		if gallery.IsVariant(p) {
			continue
		}
		t.Run(p.Name, func(t *testing.T) {
			dash, ov = newDash(), newOverlayState()
			prepareCodeEditorHighlighting(t, p.Name)
			render := p.Render
			if rtl {
				render = rtlPage(render)
			}
			d := ui.NewDriver(render, ui.DriverOptions{Width: 1440, Height: 900, Theme: th})
			defer d.Runner().Close()
			for range 3 {
				d.Frame()
			}
			if p.Name == "ProListRequest" && p.Setup != nil {
				p.Setup(d)
			}
			if p.Name == "ProDescriptions" {
				deadline := time.Now().Add(5 * time.Second)
				for {
					if _, ok := d.Find("编辑负责人"); ok {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("description request did not finish")
					}
					time.Sleep(time.Millisecond)
					d.Frame()
				}
			}
			check := func(label string) {
				t.Helper()
				for i := 0; i < 8 && d.NeedsFrame(); i++ {
					d.Frame()
				}
				ops := drawingOps(d.Runner().List())
				pixels := bytes.Clone(d.Image().Pix)
				// Force a full host frame to compare pixels after hover.
				d.Runner().Invalidate()
				d.Frame()
				list := d.Runner().List()
				if !reflect.DeepEqual(ops, drawingOps(list)) || !bytes.Equal(pixels, d.Image().Pix) {
					size, scale := d.Runner().FrameMetrics()
					ref := paint.NewCPU()
					if err := ref.Render(list, size, scale); err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(pixels, ref.Image().Pix) {
						t.Errorf("%s changed the pixels on a forced rebuild", label)
					}
				}
			}
			targets := visualTargets(d.Runner())
			if len(targets) == 0 {
				return
			}
			for _, i := range []int{0, len(targets) / 2, len(targets) - 1} {
				d.Move(targets[i])
				check("hover")
			}
			spot := targets[len(targets)/2]
			d.Key(input.KeyTab, visualTab(d.Runner()).Mods)
			check("Tab")
			d.Inject(input.Pointer{Kind: input.Press, Button: input.ButtonLeft, Pos: spot})
			d.Frame()
			check("press")
		})
	}
}

func prepareCodeEditorHighlighting(t *testing.T, page string) {
	t.Helper()
	if page == "CodeEditorLarge" {
		// Compare visual frames after model work has caught up. The
		// demo normally processes only a small batch per build.
		old := codeEditorLarge
		codeEditorLarge = newCodeEditorDemo(true)
		t.Cleanup(func() {
			codeEditorLarge.close()
			codeEditorLarge = old
		})
		st := codeEditorLarge.activeState()
		if hl := st.Highlighter(); hl != nil {
			snap := st.Snapshot()
			if !hl.Highlight(snap, snap.LineCount(), 10*time.Second) {
				t.Fatal("large preview highlighting did not finish")
			}
		}
	}
}
