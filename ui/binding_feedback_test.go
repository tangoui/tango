package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"
)

func TestModalOpenSignalClosesFromEscape(t *testing.T) {
	open := NewSignal(true)
	d := NewDriver(func(c *Context) {
		Modal(c, open, "T").Body(func() { Text(c, "body") })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Settle()
	d.Key(input.KeyEscape, 0)
	if open.Peek() {
		t.Fatal("Escape must close the bound modal")
	}
	if _, ok := d.FindText("body"); ok {
		t.Fatal("modal body still visible")
	}
}

func TestTabsBindingDrivenFromOutside(t *testing.T) {
	key := NewSignal("a")
	d := NewDriver(func(c *Context) {
		Tabs(c, key, []TabItem{{Key: "a", Label: "A"}, {Key: "b", Label: "B"}}).Show()
		Text(c, "panel:"+key.Get(c))
	}, DriverOptions{Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	key.Set("b")
	d.Frame()
	if _, ok := d.FindText("panel:b"); !ok {
		t.Fatal("external tab switch did not update content")
	}
	if tab := mustNode(t, d, a11y.RoleTab, "B"); !tab.States.Has(a11y.Selected) {
		t.Fatal("externally selected tab was not marked selected")
	}
}
