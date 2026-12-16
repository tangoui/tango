package ui

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
)

func TestOverlayInSkippedScopeStaysLive(t *testing.T) {
	tick := NewSignal(0)
	open := NewSignal[bool](true)
	d := NewDriver(func(c *Context) {
		Scope(c, "ticker", func() { Text(c, fmt.Sprint(tick.Get(c))) })
		Scope(c, "dialog", func() {
			Modal(c, open, "Hello").Body(func() { Text(c, "inside") })
		})
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Settle()
	for i := 1; i <= 5; i++ {
		tick.Set(i)
		d.Frame()
	}
	if _, ok := d.FindText("inside"); !ok {
		t.Fatal("modal from skipped scope disappeared")
	}
	d.Key(input.KeyEscape, 0)
	if open.Peek() {
		t.Fatal("Escape must close the modal")
	}
}

func TestFocusTrapInSkippedScope(t *testing.T) {
	tick := NewSignal(0)
	open := NewSignal[bool](true)
	var a = NewSignal[string]("")
	var b = NewSignal[string]("")
	var outside = NewSignal[string]("")
	var first, second ID
	d := NewDriver(func(c *Context) {
		Input(c, outside)
		Scope(c, "ticker", func() { Text(c, fmt.Sprint(tick.Get(c))) })
		Scope(c, "dialog", func() {
			Modal(c, open, "T").NoFooter().Closable(false).Body(func() {
				first = Input(c, a).ID()
				second = Input(c, b).ID()
			})
		})
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Settle()
	tick.Set(1)
	d.Frame()
	if len(d.r.c.traps) == 0 {
		t.Fatal("focus trap disappeared after a partial build")
	}
	for range 4 {
		d.Key(input.KeyTab, 0)
		if focus := d.r.c.focus; focus != first && focus != second {
			t.Fatalf("Tab escaped the modal: focus=%x", focus)
		}
	}
}

func TestRegistriesMatchFullRebuild(t *testing.T) {
	type registries struct {
		overlays, traps, native, drag []ID
		escTop                        int
		tab, escape, shortcut         ID
		back, text, ime, paste        bool
		caret                         geom.Rect
		state                         input.TextInputState
		semantics                     map[ID]semOverride
		terminal                      ID
	}
	run := func(full bool) registries {
		t.Helper()
		tick := NewSignal(0)
		var shortcut = NewSignal[string]("")
		var terminal ID
		r := NewRunner(func(c *Context) {
			Scope(c, "ticker", func() { Text(c, fmt.Sprint(tick.Get(c))) })
			Scope(c, "deferred", func() {
				TitleBar(c).Title("window")
				host := Div(c)
				c.lazy(host.n, func() {
					child := Div(c)
					c.lazy(child.n, func() {
						box := Overlay(c, OverlayOptions{}, func() { Text(c, "deferred popup") })
						c.EscapeAt(box.ID())
					})
				})
			})
			Scope(c, "ordinary", func() {
				c.ClaimBack()
				NativeView(c, "native", layout.Size(80, 50))
				panel := Overlay(c, OverlayOptions{}, func() {
					recorder := HotkeyInput(c, shortcut)
					id := recorder.frame.n.id
					c.SetFocus(id)
					recorder.ID()
					c.CaptureTab(id)
					c.ClaimEscape(id)
					c.TerminalFocus(id, func(focused bool) {
						if focused {
							terminal = id
						} else {
							terminal = 0
						}
					})
					c.WantTextInputState(geom.Rect{X: 4, Y: 5, W: 1, H: 10}, input.TextInputState{Text: "abc"})
					c.WantImagePaste()
					c.Semantics(id, a11y.RoleTextbox, "shortcut")
				})
				c.TrapFocus(panel.ID())
				c.EscapeAt(panel.ID())
			})
		}, RunnerOptions{Renderer: nopRenderer{}, NoAnimations: true})
		defer r.Close()
		r.Attach(&sysBtnWindow{})
		r.EnableAccessibility(true)
		for range 2 {
			if err := r.Frame(); err != nil {
				t.Fatal(err)
			}
		}
		tick.Set(1)
		if full {
			r.Invalidate()
		}
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
		c := r.c
		s := registries{
			escTop: c.escTop, traps: c.traps, tab: c.tabCap.cur, escape: c.escClaim.cur,
			shortcut: c.shortcutCapture, back: c.backClaimed, text: c.wantText,
			ime: c.ime.want, paste: c.ime.imagePaste, caret: c.textCaret,
			state: c.ime.st, semantics: c.semOver, terminal: terminal,
		}
		for _, ov := range c.overlays {
			s.overlays = append(s.overlays, ov.root.id)
		}
		for _, n := range c.natives.nodes {
			if c.natives.pass == c.pass {
				s.native = append(s.native, n.id)
			}
		}
		for _, n := range c.dragBars.nodes {
			if c.dragBars.pass == c.pass {
				s.drag = append(s.drag, n.id)
			}
		}
		return s
	}
	full := run(true)
	if len(full.overlays) != 2 || len(full.traps) != 1 || len(full.native) != 1 ||
		len(full.drag) != 1 || full.escTop != 2 || full.tab == 0 || full.escape == 0 ||
		full.shortcut == 0 || !full.back || !full.text || !full.ime || !full.paste ||
		full.state.Text != "abc" || len(full.semantics) != 1 || full.terminal == 0 {
		t.Fatalf("incomplete full-build fixture: %+v", full)
	}
	partial := run(false)
	if !reflect.DeepEqual(partial, full) {
		t.Fatalf("partial registries %+v\nfull registries %+v", partial, full)
	}
}

func TestDeferredReadsBelongToOwningScope(t *testing.T) {
	value := NewSignal("before")
	var root, child int
	d := NewDriver(func(c *Context) {
		root++
		Scope(c, "deferred", func() {
			child++
			host := Div(c)
			c.lazy(host.n, func() { Text(c, value.Get(c)) })
		})
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	value.Set("after")
	d.Frame()
	_, visible := d.FindText("after")
	if root != 1 || child != 2 || !visible {
		t.Fatalf("root=%d child=%d updated text visible=%t", root, child, visible)
	}
}
