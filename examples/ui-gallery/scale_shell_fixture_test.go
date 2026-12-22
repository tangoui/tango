package main

import (
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/editor"
)

type shellFixture struct {
	reset func()
	fresh func() func(*ui.Context)
}

var shellFixtures = func() map[string]shellFixture {
	fixtures := map[string]shellFixture{}
	registerGalleryFixture = func(name string, reset func(), fresh func() func(*ui.Context)) {
		fixtures[name] = shellFixture{reset: reset, fresh: fresh}
	}
	return fixtures
}()

func withShellValue[T any](t *testing.T, slot *T, value T) {
	t.Helper()
	old := *slot
	*slot = value
	t.Cleanup(func() { *slot = old })
}

func withShellSignal[T any](t *testing.T, slot **ui.Signal[T], value T) {
	t.Helper()
	withShellValue(t, slot, ui.NewSignal(value))
}

func prepareShellPage(t *testing.T, p gallery.Page) (gallery.Page, func(*ui.Runner) bool) {
	t.Helper()
	fixture := shellFixtures[p.Name]
	if fixture.reset != nil {
		fixture.reset()
	}
	if fixture.fresh != nil {
		p.Render = fixture.fresh()
	}
	oldDash, oldOverlay := dash, ov
	t.Cleanup(func() { dash, ov = oldDash, oldOverlay })
	var ready func(*ui.Runner) bool
	switch p.Name {
	case "Icon":
		withShellSignal(t, &icons.set, "lucide")
		withShellSignal(t, &icons.page, 1)
		withShellSignal(t, &icons.query, "")
	case "Form", "Input", "InputNumber", "FormSize", "Compact":
		withShellValue(t, &fd, newFormDemo())
	case "Select":
		withShellValue(t, &fd, newFormDemo())
		withShellSignal(t, &selLong, "")
		withShellValue(t, &selLongOpen, false)
	case "Checkbox", "Switch":
		withShellValue(t, &fd, newFormDemo())
		withShellValue(t, &choiceFill, newChoiceFillDemo())
	case "Tabs":
		withShellSignal(t, &navState.tab, "1")
		withShellSignal(t, &navState.tab2, "b")
	case "Table":
		withShellSignal(t, &tableSel, []int{1})
		withShellSignal(t, &tableSort, ui.SortState{Column: "age", Order: ui.SortAsc})
	case "ListAlign":
		withShellSignal(t, &b2fListPage, 2)
	case "Pagination":
		withShellSignal(t, &navState.page, 6)
		withShellSignal(t, &navState.page2, 1)
		withShellSignal(t, &navState.size, 10)
		withShellSignal(t, &navPager.page, 12)
		withShellSignal(t, &navPager.page2, 50)
		withShellSignal(t, &navPager.size, 10)
	case "Segmented":
		withShellSignal(t, &rateDemo.seg1, "每周")
		withShellSignal(t, &rateDemo.seg2, "列表")
		withShellSignal(t, &rateDemo.seg3, "中")
		withShellSignal(t, &rateDemo.seg4, "Kanban")
		withShellSignal(t, &rateDemo.seg5, "每月")
		withShellSignal(t, &rateDemo.seg6, "看板")
	case "AutoComplete":
		withShellSignal(t, &selAC1, "")
		withShellSignal(t, &selAC2, "杭")
		withShellSignal(t, &selAC3, "")
		withShellSignal(t, &selAC4, "无效地址")
		withShellSignal(t, &selAC5, "西")
		withShellSignal(t, &selAC6, "")
		withShellSignal(t, &selAC7, "Wall Street")
	case "Mentions":
		withShellSignal(t, &selMT1, "你好 @")
		withShellSignal(t, &selMT2, "请 @李雷 审阅一下")
		withShellSignal(t, &selMT3, "")
		withShellSignal(t, &selMT4, "抄送 @韩")
		withShellSignal(t, &selMT5, "请 @李雷 和 @Lucy 看看 ")
		withShellSignal(t, &selMT6, "变体示例")
	case "TooltipAlign":
		withShellSignal(t, &b2gTipOpen, true)
	case "CommandAlign":
		withShellSignal(t, &b3iCmdVal, "")
	case "Tree":
		withShellSignal(t, &treeExp1, []string{"0-0", "0-0-0", "0-0-1"})
		withShellSignal(t, &treeSel1, []string{"0-0-1"})
		withShellSignal(t, &treeChk1, []string{"0-0-0-0", "0-0-1"})
		withShellSignal(t, &treeExp2, []string{"0-0", "0-0-0", "0-0-2"})
		withShellSignal(t, &treeSel2, []string{"0-0-0-0"})
		withShellSignal(t, &treeExp3, []string(nil))
		withShellSignal(t, &treeSearchKw, "区")
		withShellSignal(t, &treeLazyExp, []string{"l1", "l2"})
	case "Popover":
		withShellSignal(t, &dataPopOpen, true)
	case "JSONView":
		withShellSignal(t, &viewerDemo.jsonQuery, "")
	case "ModalAlign":
		withShellSignal(t, &b3k.modal, true)
	case "DrawerAlign":
		withShellSignal(t, &b3k.drawer, true)
	case "Tour":
		withShellSignal(t, &dataTourOpen, true)
		withShellSignal(t, &dataTourCur, 1)
		withShellValue(t, &dataTourTarget, [3]ui.ID{})
	case "Carousel":
		withShellSignal(t, &dataCarCur, 0)
	case "ProDescriptions":
		// The edit control is also present before the request completes.
		ready = shellLabelReady("按值类型渲染")
	case "ProListRequest":
		ready = shellLabelReady("#01")
	case "CodeEditor", "CodeEditorLarge":
		demo := newCodeEditorDemo(p.Name == "CodeEditorLarge")
		t.Cleanup(demo.close)
		highlightShellEditor(t, demo.activeState())
		p.Render = demo.render
	case "DiffView", "DiffViewInline", "DiffViewFolded":
		demo := &diffViewDemo{mode: ui.NewSignal(""), folded: ui.NewSignal(p.Name == "DiffViewFolded")}
		state := demo.state()
		t.Cleanup(state.Close)
		if p.Name == "DiffViewInline" {
			demo.mode.Set("inline")
		}
		highlightShellEditor(t, state.Original)
		highlightShellEditor(t, state.Modified)
		p.Render = demo.render
		ready = func(*ui.Runner) bool {
			_, done := state.Result()
			return done
		}
	}
	return p, ready
}

func shellLabelReady(label string) func(*ui.Runner) bool {
	return func(r *ui.Runner) bool {
		for _, node := range galleryNodes(r) {
			if strings.Contains(node.label, label) {
				return true
			}
		}
		return false
	}
}

func settleShellPage(t *testing.T, r *ui.Runner, ready func(*ui.Runner) bool) {
	t.Helper()
	for range 3 {
		shellFrame(r)
	}
	if ready == nil {
		return
	}
	deadline := time.Now().Add(5 * time.Second)
	for !ready(r) {
		if time.Now().After(deadline) {
			t.Fatal("page fixture did not reach its initial state")
		}
		time.Sleep(time.Millisecond)
		shellFrame(r)
	}
}

func highlightShellEditor(t *testing.T, state *editor.State) {
	t.Helper()
	if hl := state.Highlighter(); hl != nil {
		snapshot := state.Snapshot()
		if !hl.Highlight(snapshot, snapshot.LineCount(), 10*time.Second) {
			t.Fatal("editor fixture highlighting did not finish")
		}
	}
}
