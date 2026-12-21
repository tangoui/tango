package main

import (
	"maps"
	"reflect"
	"slices"
	"testing"
	"unsafe"

	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/theme"
)

// scaleDebt lists page/action pairs whose scope or node work grows with the shell.
var scaleDebt = map[string]string{
	"Breadcrumb/click":      "控件交互重跑外层作用域，连带重建全部填充节点。",
	"Calendar/click":        "弹层、展示控件或对话框交互重跑外层作用域，连带重建全部填充节点。",
	"Carousel/click":        "弹层、展示控件或对话框交互重跑外层作用域，连带重建全部填充节点。",
	"Carousel/hover":        "弹层、展示控件或对话框交互重跑外层作用域，连带重建全部填充节点。",
	"Carousel/tab":          "弹层、展示控件或对话框交互重跑外层作用域，连带重建全部填充节点。",
	"CellEditorTable/click": "表格或树交互重跑外层作用域，连带重建全部填充节点。",
	"Compact/type":          "编辑或分页交互重跑外层作用域，连带重建全部填充节点。",
	"Confirm/click":         "弹层、展示控件或对话框交互重跑外层作用域，连带重建全部填充节点。",
	"ConfirmAlign/click":    "弹层、展示控件或对话框交互重跑外层作用域，连带重建全部填充节点。",
	"DrawerAlign/click":     "弹层、展示控件或对话框交互重跑外层作用域，连带重建全部填充节点。",
	"ERDiagram/click":       "弹层、展示控件或对话框交互重跑外层作用域，连带重建全部填充节点。",
	"ERDiagram/scroll":      "弹层、展示控件或对话框交互重跑外层作用域，连带重建全部填充节点。",
	"FloatButton/click":     "控件交互重跑外层作用域，连带重建全部填充节点。",
	"FloatButton/hover":     "控件交互重跑外层作用域，连带重建全部填充节点。",
	"FormRules/type":        "编辑或分页交互重跑外层作用域，连带重建全部填充节点。",
	"FormSize/type":         "编辑或分页交互重跑外层作用域，连带重建全部填充节点。",
	"InputNumber/type":      "编辑或分页交互重跑外层作用域，连带重建全部填充节点。",
	"InputNumberAlign/type": "编辑或分页交互重跑外层作用域，连带重建全部填充节点。",
	"InputNumberMore/type":  "编辑或分页交互重跑外层作用域，连带重建全部填充节点。",
	"ListToolBar/click":     "表格或树交互重跑外层作用域，连带重建全部填充节点。",
	"ListToolBar/hover":     "表格或树交互重跑外层作用域，连带重建全部填充节点。",
	"ListToolBar/tab":       "表格或树交互重跑外层作用域，连带重建全部填充节点。",
	"ListToolBar/type":      "表格或树交互重跑外层作用域，连带重建全部填充节点。",
	"MessageBox/click":      "弹层、展示控件或对话框交互重跑外层作用域，连带重建全部填充节点。",
	"ModalAlign/click":      "弹层、展示控件或对话框交互重跑外层作用域，连带重建全部填充节点。",
	"Pagination/click":      "编辑或分页交互重跑外层作用域，连带重建全部填充节点。",
	"Pagination/type":       "编辑或分页交互重跑外层作用域，连带重建全部填充节点。",
	"ProFieldMore/type":     "编辑或分页交互重跑外层作用域，连带重建全部填充节点。",
	"Prompt/click":          "弹层、展示控件或对话框交互重跑外层作用域，连带重建全部填充节点。",
	"RowEditorTable/click":  "表格或树交互重跑外层作用域，连带重建全部填充节点。",
	"ShadButtonStates/type": "控件交互重跑外层作用域，连带重建全部填充节点。",
	"Switch/click":          "控件交互重跑外层作用域，连带重建全部填充节点。",
	"Switch/hover":          "控件交互重跑外层作用域，连带重建全部填充节点。",
	"Table/Dark/click":      "表格或树交互重跑外层作用域，连带重建全部填充节点。",
	"Table/Dark/hover":      "表格或树交互重跑外层作用域，连带重建全部填充节点。",
	"Table/RTL/click":       "表格或树交互重跑外层作用域，连带重建全部填充节点。",
	"Table/RTL/hover":       "表格或树交互重跑外层作用域，连带重建全部填充节点。",
	"Table/Zoom/click":      "表格或树交互重跑外层作用域，连带重建全部填充节点。",
	"Table/Zoom/hover":      "表格或树交互重跑外层作用域，连带重建全部填充节点。",
	"Table/click":           "表格或树交互重跑外层作用域，连带重建全部填充节点。",
	"Table/hover":           "表格或树交互重跑外层作用域，连带重建全部填充节点。",
	"TableEdit/type":        "编辑或分页交互重跑外层作用域，连带重建全部填充节点。",
	"Tabs/Dark/click":       "控件交互重跑外层作用域，连带重建全部填充节点。",
	"Tabs/RTL/click":        "控件交互重跑外层作用域，连带重建全部填充节点。",
	"Tabs/Zoom/click":       "控件交互重跑外层作用域，连带重建全部填充节点。",
	"Tabs/click":            "控件交互重跑外层作用域，连带重建全部填充节点。",
	"TextArea/type":         "编辑或分页交互重跑外层作用域，连带重建全部填充节点。",
	"TopNavHeader/click":    "控件交互重跑外层作用域，连带重建全部填充节点。",
	"Tour/click":            "弹层、展示控件或对话框交互重跑外层作用域，连带重建全部填充节点。",
	"TreeVirtual/click":     "表格或树交互重跑外层作用域，连带重建全部填充节点。",
}

type shellAction struct {
	name string
	run  func(*ui.Runner)
}

func shellRunner(p gallery.Page, filler int) *ui.Runner {
	return shellRunnerWithDirection(p, filler, nil)
}

func shellRunnerWithDirection(p gallery.Page, filler int, direction *ui.Signal[ui.Direction]) *ui.Runner {
	render := p.Render
	p.Render = func(c *ui.Context) {
		body := func() {
			// Keep the filler out of the viewport and in the same build scope
			// as the page. A scope regression can rebuild both.
			render(c)
			ui.Key(c, "scale-shell-filler", func() {
				for range filler {
					ui.Div(c, layout.Size(1, 1), layout.Abs(-2, -2, layout.Unset, layout.Unset))
				}
			})
		}
		if direction == nil {
			body()
		} else {
			ui.ConfigProvider(c).Direction(direction.Get(c)).Body(body)
		}
	}
	r, _ := buildGalleryRunner(p)
	return r
}

func shellFrame(r *ui.Runner) {
	if err := r.Frame(); err != nil {
		panic(err)
	}
}

func shellEvent(r *ui.Runner, e input.Event) {
	r.HandleEvent(e)
	shellFrame(r)
}

func shellContext(r *ui.Runner) reflect.Value {
	return reflect.ValueOf(r.Context()).Elem()
}

func shellFirstFocus(r *ui.Runner, textOnly bool) (geom.Point, bool) {
	ctx := shellContext(r)
	order := ctx.FieldByName("focusOrder")
	hits := ctx.FieldByName("hits")
	for i := range order.Len() {
		id := order.Index(i).FieldByName("id").Uint()
		for j := range hits.Len() {
			hit := hits.Index(j)
			if hit.FieldByName("id").Uint() != id {
				continue
			}
			if textOnly && hit.FieldByName("cursor").Uint() != uint64(input.CursorText) {
				continue
			}
			rect := hit.FieldByName("rect")
			if rect.FieldByName("W").Float() > 0 && rect.FieldByName("H").Float() > 0 {
				return geom.Pt(
					float32(rect.FieldByName("X").Float()+rect.FieldByName("W").Float()/2),
					float32(rect.FieldByName("Y").Float()+rect.FieldByName("H").Float()/2),
				), true
			}
		}
	}
	return geom.Point{}, false
}

func shellWindowPoint(r *ui.Runner, p geom.Point) geom.Point {
	scale := r.UIScale()
	return geom.Pt(p.X*scale, p.Y*scale)
}

func shellClick(r *ui.Runner, p geom.Point) {
	p = shellWindowPoint(r, p)
	shellEvent(r, input.Pointer{Kind: input.Press, Button: input.ButtonLeft, Pos: p})
	shellEvent(r, input.Pointer{Kind: input.Release, Button: input.ButtonLeft, Pos: p})
}

func pageActions(r *ui.Runner) []shellAction {
	actions := []shellAction{}
	if p, ok := shellFirstFocus(r, false); ok {
		actions = append(actions, shellAction{"click", func(r *ui.Runner) {
			shellClick(r, p)
		}})
	}
	if _, ok := shellFirstFocus(r, true); ok || shellTextFocused(r) {
		actions = append(actions, shellAction{"type", func(r *ui.Runner) {
			shellEvent(r, input.TextInput{Text: "a"})
		}})
	}
	actions = append(actions, shellAction{"scroll", func(r *ui.Runner) { galleryInteract(r, 0) }})
	if shellContext(r).FieldByName("hits").Len() != 0 {
		actions = append(actions, shellAction{"hover", func(r *ui.Runner) {
			for _, p := range visualTargets(r) {
				shellEvent(r, input.Pointer{Kind: input.Move, Pos: shellWindowPoint(r, p)})
			}
		}})
	}
	if shellContext(r).FieldByName("focusOrder").Len() != 0 {
		actions = append(actions, shellAction{"tab", func(r *ui.Runner) {
			shellEvent(r, visualTab(r))
		}})
	}
	return actions
}

func shellTextFocused(r *ui.Runner) bool {
	return r.Context().Focused() != 0 && reflect.ValueOf(r).Elem().FieldByName("textOn").Bool()
}

func shellScopeStats(r *ui.Runner) reflect.Value {
	field := shellContext(r).FieldByName("rootScope").Elem().FieldByName("stats")
	return reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem()
}

func measureAction(r *ui.Runner, a shellAction) (scopes, nodes int) {
	stats := shellScopeStats(r)
	stats.Set(reflect.New(stats.Type().Elem()))
	defer stats.SetZero()
	a.run(r)
	s := stats.Elem()
	return int(s.FieldByName("scopes").Int()), int(s.FieldByName("nodes").Int())
}

func TestScaleShellCountsRebuiltNodes(t *testing.T) {
	p := gallery.Page{Render: func(c *ui.Context) {
		if ui.Div(c, layout.Size(80, 60)).Interact(input.CursorDefault).Hovered() {
			ui.Text(c, "hover")
		}
	}}
	r := shellRunner(p, 1000)
	defer r.Close()
	shellFrame(r)
	scopes, nodes := measureAction(r, shellAction{"hover", func(r *ui.Runner) {
		shellEvent(r, input.Pointer{Kind: input.Move, Pos: geom.Pt(25, 25)})
	}})
	if scopes == 0 || nodes < 1002 {
		t.Fatalf("root hover built %d scopes and %d nodes, want a build of the 1000 filler nodes and the page", scopes, nodes)
	}
}

func TestGalleryScaleIndependent(t *testing.T) {
	checkGalleryScale(t, 10000, scaleDebt)
}

func TestGalleryScaleShellRepeatable(t *testing.T) {
	checkGalleryScale(t, 1000, nil)
}

type shellCounts struct {
	applicable    bool
	scopes, nodes int
}

func measureShellPage(t *testing.T, p gallery.Page, mode, action string, filler int) shellCounts {
	t.Helper()
	p, ready := prepareShellPage(t, p)
	var direction *ui.Signal[ui.Direction]
	if mode == "RTL" {
		direction = ui.NewSignal(ui.LTR)
	}
	r := shellRunnerWithDirection(p, filler, direction)
	defer r.Close()
	shellFrame(r)
	switch mode {
	case "RTL":
		direction.Set(ui.RTL)
	case "Dark":
		r.SetTheme(theme.AntDesign(theme.Dark()))
	case "Zoom":
		r.SetUIScale(1.5)
	}
	settleShellPage(t, r, ready)
	for _, a := range pageActions(r) {
		if a.name != action {
			continue
		}
		if a.name == "type" && !shellTextFocused(r) {
			if point, ok := shellFirstFocus(r, true); ok {
				shellClick(r, point)
			}
			if !shellTextFocused(r) {
				return shellCounts{}
			}
		}
		scopes, nodes := measureAction(r, a)
		return shellCounts{true, scopes, nodes}
	}
	return shellCounts{}
}

func checkGalleryScale(t *testing.T, secondSize int, debt map[string]string) {
	t.Helper()
	seenDebt := make(map[string]bool)
	for _, p := range gallery.Pages() {
		if gallery.IsVariant(p) {
			continue
		}
		modes := []string{""}
		switch p.Name {
		case "Tabs", "Form", "Table":
			modes = append(modes, "RTL", "Dark", "Zoom")
		}
		for _, mode := range modes {
			name := p.Name
			if mode != "" {
				name += "/" + mode
			}
			t.Run(name, func(t *testing.T) {
				for _, action := range []string{"click", "type", "scroll", "hover", "tab"} {
					t.Run(action, func(t *testing.T) {
						var a, b shellCounts
						okA := t.Run("first", func(t *testing.T) {
							a = measureShellPage(t, p, mode, action, 1000)
						})
						okB := t.Run("second", func(t *testing.T) {
							b = measureShellPage(t, p, mode, action, secondSize)
						})
						if !okA || !okB {
							return
						}
						if a.applicable || b.applicable {
							t.Logf("first (1000)=%+v, second (%d)=%+v", a, secondSize, b)
						}
						key := name + "/" + action
						reason, listed := debt[key]
						if listed {
							seenDebt[key] = true
						}
						switch {
						case a.applicable != b.applicable:
							t.Errorf("applicability differs: first=%v, second=%v", a.applicable, b.applicable)
						case a != b && !listed:
							t.Errorf("first (1000)=%+v, second (%d)=%+v", a, secondSize, b)
						case a == b && listed:
							t.Errorf("remove stale debt (%s)", reason)
						}
					})
				}
			})
		}
	}
	for _, key := range slices.Sorted(maps.Keys(debt)) {
		if !seenDebt[key] {
			t.Errorf("remove unmeasured debt %s", key)
		}
	}
}
