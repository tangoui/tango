package main

import (
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/ui"
)

const uiPackage = "github.com/tangoui/tango/ui"

type visualReadKey struct {
	scope any
	id    ui.ID
	read  uint32
}

type visualReadSites struct {
	run      uint64
	builtins map[string]bool
	app      map[string]bool
}

type visualReadTrace struct {
	reads  map[visualReadKey]visualReadSites
	marked map[any]visualReadSites
	app    map[string]bool
	fail   map[string]bool
}

func newVisualRunner(p gallery.Page) (*ui.Runner, *visualReadTrace) {
	r, _ := buildGalleryRunner(p)
	trace := &visualReadTrace{
		reads: make(map[visualReadKey]visualReadSites),
		app:   make(map[string]bool),
		fail:  make(map[string]bool),
	}
	// Install the per-runner test probe before the first build, without an
	// exported API or a process-wide hook shared by the benchmarks.
	field := reflect.ValueOf(r.Context()).Elem().FieldByName("visualReadTrace")
	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Set(reflect.ValueOf(trace.record))
	for range 3 {
		if err := r.Frame(); err != nil {
			panic(err)
		}
	}
	return r, trace
}

func visualReadCaller() (site string, builtin bool) {
	var pcs [24]uintptr
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs[:])])
	for {
		f, more := frames.Next()
		switch f.Function {
		case uiPackage + ".(*Context).readInput", uiPackage + ".(*Context).readVisualState",
			uiPackage + ".(*Context).readNodeState", uiPackage + ".(*Context).focusedOn",
			uiPackage + ".(*Context).focusID", uiPackage + ".(*Context).Focused",
			uiPackage + ".(*Context).pointerPos", uiPackage + ".(*Context).Pointer",
			uiPackage + ".(*Context).focusWithin", uiPackage + ".(*Context).visibleFocusWithin",
			uiPackage + ".(*Context).hoverOrVisibleFocus", uiPackage + ".(*Context).pointerOver",
			uiPackage + ".(*Context).pointerInHoveredParent", uiPackage + ".(*Context).watchVisual",
			uiPackage + ".(*Context).watchPointer":
		case uiPackage + ".(*Box).Hovered", uiPackage + ".(*IconButtonW).Hovered",
			uiPackage + ".Interaction.visualState", uiPackage + ".Interaction.Hovered",
			uiPackage + ".Interaction.Pressed", uiPackage + ".Interaction.Focused",
			uiPackage + ".Interaction.FocusVisible":
		default:
			return fmt.Sprintf("%s:%d", f.Function, f.Line),
				strings.HasPrefix(f.Function, uiPackage+".") || strings.HasPrefix(f.Function, uiPackage+"/")
		}
		if !more {
			return "unknown reader", true
		}
	}
}

func (t *visualReadTrace) record(scope any, run uint64, id ui.ID, read uint32, dirty bool) {
	key := visualReadKey{scope: scope, id: id, read: read}
	sites, exists := t.reads[key]
	if !exists || sites.run != run {
		sites = visualReadSites{run: run, builtins: make(map[string]bool), app: make(map[string]bool)}
	}
	if !dirty {
		site, builtin := visualReadCaller()
		if builtin {
			sites.builtins[site] = true
		} else {
			sites.app[site] = true
		}
		t.reads[key] = sites
		return
	}
	if t.marked == nil {
		return
	}
	mark := t.marked[scope]
	if mark.builtins == nil {
		mark = visualReadSites{run: run, builtins: make(map[string]bool), app: make(map[string]bool)}
	}
	for site := range sites.builtins {
		mark.builtins[site] = true
	}
	for site := range sites.app {
		mark.app[site] = true
		t.app[site] = true
	}
	t.marked[scope] = mark
}

func (t *visualReadTrace) beginEvent() { t.marked = make(map[any]visualReadSites) }

func (t *visualReadTrace) builtinRuns() int {
	total := 0
	for scope, mark := range t.marked {
		if len(mark.builtins) != 0 && !scopedVisualReads(scope, mark.builtins) {
			after := reflect.ValueOf(scope).Elem().FieldByName("runs").Uint()
			total += int(after - mark.run)
		}
	}
	return total
}

// A structural visual read may rebuild its own component. Reads from
// the page or a shared container still count as regressions.
func scopedVisualReads(scope any, sites map[string]bool) bool {
	value := reflect.ValueOf(scope).Elem()
	host, body := value.FieldByName("host"), value.FieldByName("body")
	if value.FieldByName("parent").IsNil() || host.IsNil() || body.IsNil() {
		return false
	}
	kind := host.Elem().FieldByName("kind").String()
	owner := strings.TrimPrefix(runtime.FuncForPC(body.Pointer()).Name(), uiPackage+".")
	for site := range sites {
		fn, _, _ := strings.Cut(strings.TrimPrefix(site, uiPackage+"."), ":")
		switch fn {
		case "(*TooltipW).build":
			if owner != "(*TooltipW).build-fm" {
				return false
			}
		case "(*PopoverW).build":
			if !strings.HasPrefix(owner, "(*PopoverW).Body.func") {
				return false
			}
		case "(*FloatButtonW).hoverTip":
			if owner != fn+"-fm" || kind != "float-button" {
				return false
			}
		case "(*SplitterW).bar.func4":
			if owner != fn || kind != "splitter-arrow" {
				return false
			}
		case "(*SliderW).handleTip":
			if !strings.HasPrefix(owner, "(*SliderW).tooltips.func") || kind != "slider-handle" {
				return false
			}
		case "(*Label).suffixHovered":
			if owner != "(*Label).suffixTip.func1" || kind != "text" {
				return false
			}
		case "scopeWatchPointer":
			if owner != uiPackage+"/chart.(*frame).plot.func2" || kind != "div" {
				return false
			}
		case "(*StatusBarItemW).buildTip":
			if owner != fn+"-fm" || kind != "statusbar-item" {
				return false
			}
		case "(*tblFrame).hoverTip.func1":
			if owner != fn || (kind != "th" && kind != "pro-tool") {
				return false
			}
		case "(*FormItemW).trackBlur":
			if !strings.HasPrefix(owner, "(*FormItemW).Body.func") {
				return false
			}
		case "(*ColorPickerW).hoverOpen":
			if kind != "colorpicker" {
				return false
			}
		case "(*MenuW).horizontal", "(*MenuW).popups", "(*MenuW).list":
			if kind != "menu" {
				return false
			}
		case "(*DropdownW).build":
			if !strings.HasPrefix(owner, "(*DropdownW).Body.func") && !strings.HasPrefix(owner, "(*DropdownW).Button.func") {
				return false
			}
		case "(*ConversationsW).rowActions", "(*ConversationsW).rowActions.func1":
			if !strings.HasPrefix(owner, "(*ConversationsW).item.func") {
				return false
			}
		case "(*AutoCompleteW).finish":
			if owner != "(*AutoCompleteW).finish-fm" {
				return false
			}
		case "(*MentionsW).finish":
			if kind != "mentions" {
				return false
			}
		case "(*VirtualSelectW).dropdown.func1":
			if kind != "virtualselect" && kind != "select" && kind != "multiselect" {
				return false
			}
		case "(*HotkeyInputW).build":
			if kind != "hotkey-input" {
				return false
			}
		case "(*CarouselW).build", "(*CarouselW).indicators.func1":
			if kind != "carousel-outer" {
				return false
			}
		default:
			return false
		}
	}
	return len(sites) != 0
}

func (t *visualReadTrace) logApplicationReads(test *testing.T) {
	if len(t.app) == 0 {
		return
	}
	sites := make([]string, 0, len(t.app))
	for site := range t.app {
		sites = append(sites, site)
	}
	slices.Sort(sites)
	test.Logf("应用显式读取\n  %s", strings.Join(sites, "\n  "))
}

func (t *visualReadTrace) rememberFailure() {
	for _, mark := range t.marked {
		for site := range mark.builtins {
			t.fail[site] = true
		}
	}
}
