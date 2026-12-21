package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"
)

func TestGlobalScopesKeepOverlayOrder(t *testing.T) {
	refresh := NewSignal(0)
	d := driver(func(c *Context) {
		for _, name := range []string{"Upper", "Lower"} {
			kind := globalNotification
			if name == "Lower" {
				kind = globalConfirm
			}
			c.useGlobalLayer(kind, func(c *Context) {
				if kind == globalConfirm {
					refresh.Get(c)
				}
				Overlay(c, OverlayOptions{Place: ScreenCenter}, func() { Text(c, name) }).n.label = name
			})
		}
	})
	defer d.Runner().Close()
	d.Frame()
	check := func() {
		t.Helper()
		var labels []string
		for _, overlay := range d.r.c.overlays {
			labels = append(labels, overlay.root.label)
		}
		if !slices.Equal(labels, []string{"Lower", "Upper"}) {
			t.Fatalf("overlay order = %v", labels)
		}
	}
	check()
	before := d.r.c.rootScope.runs
	refresh.Set(1)
	d.Frame()
	check()
	if d.r.c.rootScope.runs != before {
		t.Fatal("refreshing the lower layer reran the page")
	}
}

func TestGlobalConfirmCloseRunsOnlyItsLayer(t *testing.T) {
	var ref *ConfirmRef
	var otherRuns int
	d := driver(func(c *Context) {
		moreBoxPage(func(c *Context) {
			ref = Confirm(c, ConfirmOptions{Title: "Confirm"})
		})(c)
		c.useGlobalLayer(globalNotification, func(c *Context) {
			otherRuns++
		})
	})
	defer d.Runner().Close()
	d.Frame()
	before := d.r.c.rootScope.runs
	if err := d.ClickLabel("打开"); err != nil {
		t.Fatal(err)
	}
	if ref == nil || !ref.IsOpen() {
		t.Fatal("confirm did not open")
	}
	if d.r.c.rootScope.runs != before {
		t.Fatal("opening the confirm from a child scope reran the page")
	}
	otherBefore := otherRuns
	d.Key(input.KeyEscape, 0)
	if ref.IsOpen() {
		t.Fatal("Escape left the confirm open")
	}
	if d.r.c.rootScope.runs != before || otherRuns != otherBefore {
		t.Fatal("closing the confirm reran the page or another global layer")
	}
}

func TestGlobalConfirmRestoresFocus(t *testing.T) {
	var opener ID
	d := NewDriver(func(c *Context) {
		Column(c, func() {
			w := Button(c, "Open")
			opener = w.ID()
			if w.Clicked() {
				Confirm(c, ConfirmOptions{Title: "Confirm", OkText: "Accept", CancelText: "Dismiss"})
			}
		})
	}, DriverOptions{Width: 600, Height: 400, Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	if err := d.ClickLabel("Open"); err != nil {
		t.Fatal(err)
	}
	accept, ok := d.A11yFind(a11y.RoleButton, "Accept")
	if !ok || ID(accept.ID) != d.r.c.focus {
		t.Fatal("confirm did not focus its OK button")
	}
	if err := d.ClickLabel("Dismiss"); err != nil {
		t.Fatal(err)
	}
	if d.r.c.focus != opener {
		t.Fatalf("focus = %v, want opener %v", d.r.c.focus, opener)
	}
}

func TestGlobalConfirmAnimationLeavesPageClean(t *testing.T) {
	var ref *ConfirmRef
	d := NewDriver(moreBoxPage(func(c *Context) {
		ref = Confirm(c, ConfirmOptions{Title: "Confirm"})
	}), DriverOptions{Width: 600, Height: 400, Animations: true})
	defer d.Runner().Close()
	d.Frame()
	if err := d.ClickLabel("打开"); err != nil {
		t.Fatal(err)
	}
	before := d.r.c.rootScope.runs
	ref.Close()
	d.Frame()
	if !d.r.Animating() || len(d.r.c.overlays) == 0 {
		t.Fatal("confirm did not retain its closing animation")
	}
	d.Advance(time.Second)
	d.Settle()
	if d.r.Animating() || len(d.r.c.overlays) != 0 || d.r.c.rootScope.runs != before {
		t.Fatal("closing animation failed to finish in the global layer")
	}
}

func TestGlobalConfirmWorkerCloseAfterOpenerUnmount(t *testing.T) {
	present := NewSignal(true)
	var ref *ConfirmRef
	d := NewDriver(func(c *Context) {
		if present.Get(c) {
			moreBoxPage(func(c *Context) {
				ref = Confirm(c, ConfirmOptions{Title: "Confirm"})
			})(c)
		}
	}, DriverOptions{Width: 600, Height: 400, Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	if err := d.ClickLabel("打开"); err != nil {
		t.Fatal(err)
	}
	present.Set(false)
	d.Frame()
	if _, ok := d.A11yFind(a11y.RoleAlertDialog, "Confirm"); !ok {
		t.Fatal("dialog was removed with the opener")
	}
	before := d.r.c.rootScope.runs
	d.w.invalid.Store(false)
	done := make(chan struct{})
	go func() {
		ref.Close()
		close(done)
	}()
	<-done
	if !d.w.invalid.Load() {
		t.Fatal("worker close did not wake the runner")
	}
	d.Frame()
	if len(d.r.c.overlays) != 0 || d.r.c.rootScope.runs != before {
		t.Fatal("worker close failed to remove the dialog in the global layer")
	}
}
