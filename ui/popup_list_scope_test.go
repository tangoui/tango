package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/input"
)

func TestAutoCompleteFocusLeavesPageScopeClean(t *testing.T) {
	value := NewSignal("")
	d := driver(func(c *Context) {
		Text(c, "Sibling")
		AutoComplete(c, value, Opts("Alpha", "Beta")).TriggerOnFocus()
	})
	defer d.Runner().Close()
	d.Frame()
	root := d.r.c.rootScope
	before := root.runs
	d.Key(input.KeyTab, 0)
	if _, ok := d.Find("Alpha"); !ok {
		t.Fatal("suggestions did not open on focus")
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("suggestion focus ran the page scope %d times, want 0", runs)
	}
}

func TestCustomOptionHoverLeavesPageScopeClean(t *testing.T) {
	value := NewSignal("")
	d := driver(func(c *Context) {
		Text(c, "Sibling")
		VirtualSelect(c, value, Opts("Alpha", "Beta")).OptionRender(func(o Option, state VirtualOptionState) {
			label := o.Label
			if state.Active {
				label += " active"
			}
			Text(c, label)
		}).Open()
	})
	defer d.Runner().Close()
	d.Frame()
	d.Frame()
	target, ok := d.Find("Beta")
	if !ok {
		t.Fatal("custom option missing")
	}
	root := d.r.c.rootScope
	before := root.runs
	d.Move(target.Center())
	d.Frame()
	if _, ok := d.FindText("Beta active"); !ok {
		t.Fatal("hover did not update the option")
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("custom option hover ran the page scope %d times, want 0", runs)
	}
}
