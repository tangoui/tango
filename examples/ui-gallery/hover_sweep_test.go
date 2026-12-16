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
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

var visualRebuildDebt = map[string]string{
	"Tooltip/提示层":         "悬停或键盘聚焦时挂载提示内容，移开后卸载。",
	"PopupMenu/子菜单":       "移动到子菜单触发器时挂载有独立键盘导航的菜单。",
	"PopupList/候选列表":      "自动完成和提及控件根据聚焦状态挂载候选项。",
	"HotkeyInput/录制":      "聚焦进入录制模式，替换快捷键标签与录制提示，并移除清除按钮。",
	"Popover/提示层延迟":       "聚焦或移开安排提示内容挂载或延迟卸载，保留跨入弹层的宽限期。",
	"FormItem/失焦校验":       "失焦校验可挂载或卸载校验消息，改变表单项高度。",
	"Conversations/行操作":   "出现或移除重命名和删除按钮，改变标题的可用宽度。",
	"VirtualSelect/自定义选项": "高亮项改变时重新调用自定义渲染闭包，闭包可以返回不同的子树。",
	"ColorPicker/调色板":     "悬停触发挂载和卸载含编辑器的调色板。",
	"Carousel/导航箭头与幻灯片":   "悬停时挂载箭头，悬停切换模式会替换当前幻灯片。",
}

func hotkeyFields(r *ui.Runner) map[uint64][]string {
	result := make(map[uint64][]string)
	var walk func(reflect.Value, uint64)
	walk = func(ptr reflect.Value, field uint64) {
		if ptr.IsNil() {
			return
		}
		n := ptr.Elem()
		kind := n.FieldByName("kind").String()
		if kind == "hotkey-field" {
			field = n.FieldByName("id").Uint()
		}
		if field != 0 {
			result[field] = append(result[field], kind, n.FieldByName("label").String())
		}
		children := n.FieldByName("kids")
		for i := 0; i < children.Len(); i++ {
			walk(children.Index(i), field)
		}
	}
	walk(reflect.ValueOf(r.Context()).Elem().FieldByName("root"), 0)
	return result
}

type visualOverlay struct {
	role   a11y.Role
	name   string
	anchor geom.Rect
}

func visualOverlays(r *ui.Runner) map[uint64]visualOverlay {
	overlays := reflect.ValueOf(r.Context()).Elem().FieldByName("overlays")
	result := make(map[uint64]visualOverlay, overlays.Len())
	for i := 0; i < overlays.Len(); i++ {
		overlay := overlays.Index(i).Elem()
		root := overlay.FieldByName("root").Elem()
		anchor := overlay.FieldByName("anchor")
		result[root.FieldByName("id").Uint()] = visualOverlay{
			role: a11y.Role(root.FieldByName("role").Uint()),
			name: root.FieldByName("aName").String(),
			anchor: geom.R(float32(anchor.FieldByName("X").Float()), float32(anchor.FieldByName("Y").Float()),
				float32(anchor.FieldByName("W").Float()), float32(anchor.FieldByName("H").Float())),
		}
	}
	return result
}

func allowedVisualOverlayChange(before, after map[uint64]visualOverlay) bool {
	changed := false
	for _, pair := range [][2]map[uint64]visualOverlay{{before, after}, {after, before}} {
		for id, overlay := range pair[0] {
			other, retained := pair[1][id]
			if retained && other.role == overlay.role && (overlay.role != a11y.RoleTooltip || other == overlay) {
				continue
			}
			key := ""
			switch overlay.role {
			case a11y.RoleTooltip:
				key = "Tooltip/提示层"
			case a11y.RoleMenu:
				key = "PopupMenu/子菜单"
			case a11y.RoleListbox:
				key = "PopupList/候选列表"
			}
			if _, ok := visualRebuildDebt[key]; !ok {
				return false
			}
			changed = true
		}
	}
	return changed
}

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
	overlays := visualOverlays(r)
	var hotkeys map[uint64][]string
	focus := r.Context().Focused()
	if _, ok := event.(input.KeyEvent); ok {
		hotkeys = hotkeyFields(r)
	}
	trace.beginEvent()
	r.HandleEvent(event)
	if err := r.Frame(); err != nil {
		return 0, err
	}
	builds := trace.builtinRuns()
	if builds > 0 && allowedVisualOverlayChange(overlays, visualOverlays(r)) {
		return 0, nil
	}
	if builds > 0 && trace.structuralDebt() {
		return 0, nil
	}
	if builds > 0 && len(hotkeys) > 0 {
		changed := hotkeyFields(r)
		for _, id := range []ui.ID{focus, r.Context().Focused()} {
			if previous, ok := hotkeys[uint64(id)]; ok && !slices.Equal(previous, changed[uint64(id)]) {
				return 0, nil
			}
		}
	}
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
	for _, p := range gallery.Pages() {
		if gallery.IsVariant(p) {
			continue
		}
		t.Run(p.Name, func(t *testing.T) {
			dash, ov = newDash(), newOverlayState()
			prepareCodeEditorHighlighting(t, p.Name)
			d := ui.NewDriver(p.Render, ui.DriverOptions{Width: 1440, Height: 900})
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
