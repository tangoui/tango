package ui

import (
	"fmt"
	"testing"

	"github.com/tangoui/tango/ui/theme"
)

type labelProps struct{ Text string }

func TestCompSkipsWhenPropsUnchanged(t *testing.T) {
	other := NewSignal(0)
	runs := 0
	card := func(c *Context, p labelProps) { runs++; Text(c, p.Text) }
	d := NewDriver(func(c *Context) {
		Text(c, fmt.Sprint(other.Get(c)))
		Comp(c, card, labelProps{"hello"})
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	other.Set(1)
	d.Frame()
	if runs != 1 {
		t.Fatalf("card ran %d times, want 1", runs)
	}
	if _, ok := d.FindText("hello"); !ok {
		t.Fatal("skipped comp output must remain")
	}
}

func TestCompRerunsWhenPropsChange(t *testing.T) {
	txt := NewSignal("a")
	runs := 0
	card := func(c *Context, p labelProps) { runs++; Text(c, p.Text) }
	d := NewDriver(func(c *Context) { Comp(c, card, labelProps{txt.Get(c)}) }, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	txt.Set("b")
	d.Frame()
	if runs != 2 {
		t.Fatalf("runs=%d, want 2", runs)
	}
	if _, ok := d.FindText("b"); !ok {
		t.Fatal("updated props not rendered")
	}
}

func TestCompRerunsAloneOnOwnSignal(t *testing.T) {
	inner := NewSignal(0)
	root := 0
	card := func(c *Context, _ struct{}) { Text(c, fmt.Sprint(inner.Get(c))) }
	d := NewDriver(func(c *Context) { root++; Comp(c, card, struct{}{}) }, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	inner.Set(5)
	d.Frame()
	if root != 1 {
		t.Fatalf("root reran %d times", root-1)
	}
	if _, ok := d.FindText("5"); !ok {
		t.Fatal("child update missing")
	}
}

func TestCompDisabledWrapperNotSkipped(t *testing.T) {
	dis := NewSignal(false)
	var sawDisabled []bool
	card := func(c *Context, _ struct{}) {
		b := Button(c, "x")
		sawDisabled = append(sawDisabled, b.n.disabled)
	}
	d := NewDriver(func(c *Context) {
		Disabled(c, dis.Get(c), func() { Comp(c, card, struct{}{}) })
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	dis.Set(true)
	d.Frame()
	if len(sawDisabled) != 2 || sawDisabled[0] || !sawDisabled[1] {
		t.Fatalf("Disabled change must rerun comp: %v", sawDisabled)
	}
}

func TestEnvChangeRebuildsCompReader(t *testing.T) {
	runs := 0
	card := func(c *Context, _ struct{}) {
		runs++
		_ = c.Size()
		_ = c.PixelScale()
		Text(c, "t")
	}
	d := NewDriver(func(c *Context) { Comp(c, card, struct{}{}) }, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	d.SetTheme(theme.ElementPlus())
	d.Frame()
	d.Resize(800, 600)
	d.Frame()
	d.Runner().SetUIScale(1.25)
	d.Frame()
	if runs != 4 {
		t.Fatalf("runs=%d, want 4 after theme, size and UI scale changes", runs)
	}
}

func TestUncomparablePropsTreatedAsChanged(t *testing.T) {
	type fnProps struct{ OnClick any }
	other := NewSignal(0)
	runs := 0
	card := func(c *Context, p fnProps) { runs++ }
	d := NewDriver(func(c *Context) {
		_ = other.Get(c)
		Comp(c, card, fnProps{OnClick: func() {}})
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	other.Set(1)
	d.Frame()
	if runs != 2 {
		t.Fatalf("runs=%d, want 2", runs)
	}
}
