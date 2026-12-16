package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

func TestCauselessFrameDoesNotBuild(t *testing.T) {
	value := NewSignal("before")
	builds := 0
	d := NewDriver(func(c *Context) {
		builds++
		Text(c, value.Get(c))
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	d.Frame()
	if builds != 1 {
		t.Fatalf("builds after an idle frame = %d, want 1", builds)
	}
	value.Set("after")
	d.Frame()
	if _, ok := d.FindText("after"); !ok || builds != 2 {
		t.Fatalf("signal change visible = %t, builds = %d, want true and 2", ok, builds)
	}
}

func TestUnconsumedWheelDoesNotBuild(t *testing.T) {
	builds := 0
	d := NewDriver(func(c *Context) {
		builds++
		Text(c, "static")
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	d.Inject(input.Scroll{Pos: geom.Pt(20, 20), DY: 120})
	d.Frame()
	if builds != 1 {
		t.Fatalf("root built %d times, want 1", builds)
	}
}

func TestWheelScrollBuildsOnceWithUpdatedOffset(t *testing.T) {
	builds := 0
	var offset float64
	d := NewDriver(func(c *Context) {
		builds++
		scroller := Scroll(c, func() { Div(c, layout.H(400)) }, layout.Size(160, 120))
		_, offset = scroller.Offset()
	}, DriverOptions{Width: 200, Height: 180})
	defer d.r.Close()
	d.Frame()
	before := builds
	d.Scroll(geom.Pt(30, 30), 80)
	if builds-before != 1 || offset != 80 {
		t.Fatalf("scroll builds=%d offset=%v, want 1 and 80", builds-before, offset)
	}
}

func TestInputReaderScopeReceivesWheelAndKeys(t *testing.T) {
	tick := NewSignal(0)
	var rootRuns, readerRuns, siblingRuns, keys int
	var wheel float32
	var target ID
	d := NewDriver(func(c *Context) {
		rootRuns++
		Scope(c, "reader", func() {
			readerRuns++
			_, dy, _ := c.WheelFor(target)
			wheel += dy
			for _, key := range c.KeysFor(target) {
				if key.Key == input.KeyA && key.Down {
					keys++
				}
			}
		})
		Scope(c, "target", func() {
			target = Button(c, "target").ID()
		})
		Scope(c, "sibling", func() {
			siblingRuns++
			tick.Get(c)
		})
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	d.Runner().Context().SetFocus(target)
	d.Frame()
	rect, ok := d.Find("target")
	if !ok {
		t.Fatal("wheel target missing")
	}
	before := readerRuns
	tick.Set(1)
	d.Frame()
	d.Inject(input.Scroll{Pos: rect.Center(), DY: 120})
	d.Frame()
	d.Inject(input.KeyEvent{Key: input.KeyA, Down: true})
	d.Frame()
	if wheel != 120 || keys != 1 || readerRuns <= before {
		t.Fatalf("wheel=%v keys=%d reader runs=%d (was %d)", wheel, keys, readerRuns, before)
	}
	if rootRuns != 2 || siblingRuns != 3 {
		t.Fatalf("root and sibling should only run during setup: root=%d sibling=%d", rootRuns, siblingRuns)
	}
}

func TestUnconsumedWheelSkipsWheelListener(t *testing.T) {
	var listenerRuns int
	d := NewDriver(func(c *Context) {
		Scope(c, "wheel", func() {
			listenerRuns++
			b := Div(c, layout.Size(80, 60))
			b.Interact(input.CursorDefault)
			c.WheelFor(b.ID())
		})
	}, DriverOptions{Width: 200, Height: 180})
	defer d.r.Close()
	d.Frame()
	d.Move(geom.Pt(150, 130))
	before := listenerRuns
	d.Scroll(geom.Pt(150, 130), 60)
	if listenerRuns != before {
		t.Fatalf("wheel listener rebuilt %d times for input outside its bounds", listenerRuns-before)
	}
}

func TestGlobalContextMenuReaderReceivesUnownedPress(t *testing.T) {
	var rootRuns, contextMenus int
	d := NewDriver(func(c *Context) {
		rootRuns++
		Scope(c, "reader", func() {
			if _, ok := c.ContextMenu(); ok {
				contextMenus++
			}
		})
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	d.Inject(input.Pointer{Kind: input.Press, Button: input.ButtonRight, Pos: geom.Pt(20, 20)})
	d.Frame()
	if rootRuns != 1 || contextMenus != 1 {
		t.Fatalf("root runs=%d context menus=%d, want 1 each", rootRuns, contextMenus)
	}
}

func TestRunnerInvalidateStillRebuildsAll(t *testing.T) {
	var root, child int
	card := func(c *Context, _ struct{}) { child++; Text(c, "card") }
	d := NewDriver(func(c *Context) {
		root++
		Comp(c, card, struct{}{})
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	d.r.Invalidate()
	d.Frame()
	if root != 2 || child != 2 {
		t.Fatalf("root builds = %d, child builds = %d, want 2 each", root, child)
	}
}

func TestResizeRerunsOnlySizeReaders(t *testing.T) {
	var builds, sizeRuns, layoutRuns int
	var size geom.Size
	var reader, sibling *Box
	d := NewDriver(func(c *Context) {
		builds++
		Row(c, func() {
			Scope(c, "reader", func() {
				sizeRuns++
				size = c.Size()
				reader = Column(c, nil, layout.Grow(1))
			})
			Scope(c, "layout", func() {
				layoutRuns++
				sibling = Column(c, nil, layout.Grow(1))
			})
		})
	}, DriverOptions{Width: 200, Height: 100})
	defer d.r.Close()
	d.Frame()
	beforeReader, beforeSibling := reader.Rect(), sibling.Rect()
	d.Resize(400, 100)
	d.Frame()
	if builds != 1 || sizeRuns != 2 || layoutRuns != 1 || size.W != 400 {
		t.Fatalf("builds root=%d size=%d layout=%d, size=%v", builds, sizeRuns, layoutRuns, size)
	}
	if after := reader.Rect(); beforeReader.W != 100 || after.W != 200 {
		t.Fatalf("size reader rect went from %v to %v", beforeReader, after)
	}
	if after := sibling.Rect(); beforeSibling.W != 100 || after.X != 200 || after.W != 200 {
		t.Fatalf("layout sibling rect went from %v to %v", beforeSibling, after)
	}
}

func TestThemeChangeRebuildsAll(t *testing.T) {
	var root, child int
	var seen *theme.Theme
	card := func(c *Context, _ struct{}) { child++; seen = c.Theme }
	d := NewDriver(func(c *Context) {
		root++
		Comp(c, card, struct{}{})
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	next := theme.ElementPlus()
	d.SetTheme(next)
	d.Frame()
	if root != 2 || child != 2 || seen != next {
		t.Fatalf("root builds = %d, child builds = %d, child saw new theme = %t", root, child, seen == next)
	}
}

func TestWindowFocusRerunsOnlyReaders(t *testing.T) {
	var root, reader, sibling int
	var focused bool
	d := NewDriver(func(c *Context) {
		root++
		Scope(c, "focus", func() { reader++; focused = c.WindowFocused() })
		Scope(c, "sibling", func() { sibling++ })
	}, DriverOptions{})
	defer d.r.Close()
	d.Frame()
	d.Inject(input.WindowFocus{Focused: false})
	d.Frame()
	if root != 1 || reader != 2 || sibling != 1 || focused {
		t.Fatalf("builds root=%d reader=%d sibling=%d, focused=%t", root, reader, sibling, focused)
	}
	d.Inject(input.WindowFocus{Focused: true})
	d.Frame()
	if root != 1 || reader != 3 || sibling != 1 || !focused {
		t.Fatalf("builds root=%d reader=%d sibling=%d, focused=%t", root, reader, sibling, focused)
	}
}

func TestEnvironmentReadsDuringPaintUseLiveValues(t *testing.T) {
	var builds int
	var size geom.Size
	var scale float32
	var safe, keyboard geom.Insets
	var focused bool
	d := NewDriver(func(c *Context) {
		Scope(c, "paint", func() {
			builds++
			Div(c, layout.Size(40, 40)).Paint(func(_ *paint.List, _ geom.Rect) {
				size, scale = c.Size(), c.PixelScale()
				safe, keyboard = c.SafeArea(), c.KeyboardInset()
				focused = c.WindowFocused()
			})
		})
	}, DriverOptions{Width: 100, Height: 100})
	defer d.r.Close()
	d.Frame()
	d.Resize(200, 120)
	d.w.scale = 2
	d.SetSafeArea(geom.Insets{Top: 10})
	d.SetKeyboardInset(geom.Insets{Bottom: 20})
	d.Inject(input.WindowFocus{Focused: false})
	d.Frame()
	if builds != 1 || size.W != 200 || scale != 2 || safe.Top != 10 || keyboard.Bottom != 20 || focused {
		t.Fatalf("builds=%d size=%v scale=%g safe=%v keyboard=%v focused=%t", builds, size, scale, safe, keyboard, focused)
	}
}
