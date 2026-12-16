package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

func tipTestItems() []MenuItem {
	return []MenuItem{
		{Key: "open", Label: "Open"},
		{Key: "export", Label: "Export", Disabled: true, Tip: "Export PDF\nComing in M3"},
		{Key: "save", Label: "Save", Tip: "Save the document"},
	}
}

// TestMenuItemTipHover: hovering an item with a Tip shows the tooltip,
// disabled items included, beside the item; it goes away when the pointer
// leaves, and the tip is the item's accessible description.
func TestMenuItemTipHover(t *testing.T) {
	for _, flavor := range []string{"antd", "element", "shadcn"} {
		th := theme.AntDesign()
		switch flavor {
		case "element":
			th = theme.ElementPlus()
		case "shadcn":
			th = theme.Shadcn()
		}
		d := NewDriver(func(c *Context) {
			Dropdown(c, tipTestItems()).Trigger(TriggerClick).Body(func() { Button(c, "File") })
		}, DriverOptions{Width: 800, Height: 500, Theme: th, Accessibility: true})
		d.Settle()
		d.ClickLabel("File")
		if _, ok := d.FindText("Save the document"); ok {
			t.Fatalf("%s: tip shown before hover", flavor)
		}
		ex := mustFind(t, d, "Export")
		d.Move(ex.Center())
		d.Settle()
		tr, ok := d.FindText("Export PDF\nComing in M3")
		if !ok {
			t.Fatalf("%s: no tip for the disabled item", flavor)
		}
		if tr.X < ex.Right() {
			t.Errorf("%s: tip %v not beside item %v", flavor, tr, ex)
		}
		one := d.measureTextH("Save the document")
		if tr.H < 1.5*one {
			t.Errorf("%s: two-line tip is %v high (one line %v)", flavor, tr.H, one)
		}
		d.Move(mustFind(t, d, "Open").Center())
		d.Settle()
		if _, ok := d.FindText("Export PDF\nComing in M3"); ok {
			t.Errorf("%s: tip stays after the pointer left", flavor)
		}
		if n := mustNode(t, d, a11y.RoleMenuItem, "Save"); n.Description != "Save the document" {
			t.Errorf("%s: description %q", flavor, n.Description)
		}
		if n := mustNode(t, d, a11y.RoleMenuItem, "Open"); n.Description != "" {
			t.Errorf("%s: description leaked: %q", flavor, n.Description)
		}
	}
}

// measureTextH is the height FindText reports for a one-line text drawn
// by a visible tip.
func (d *Driver) measureTextH(s string) float32 {
	r, _ := d.FindText(s)
	if r.H == 0 {
		return 20
	}
	return r.H
}

// TestMenuItemTipKeyboard: moving through the panel with the arrow keys
// shows the tip of the focused item; keyboard navigation still skips the
// disabled item.
func TestMenuItemTipKeyboard(t *testing.T) {
	var picked string
	d := NewDriver(func(c *Context) {
		if k := Dropdown(c, tipTestItems()).Trigger(TriggerClick).Body(func() { Button(c, "File") }).Clicked(); k != "" {
			picked = k
		}
	}, DriverOptions{Width: 800, Height: 500})
	d.Settle()
	d.Key(input.KeyTab, 0)
	d.Key(input.KeyEnter, 0) // opens, focus on Open
	d.Key(input.KeyDown, 0)  // skips Export
	d.Settle()
	if _, ok := d.FindText("Save the document"); !ok {
		t.Fatal("no tip for the focused item")
	}
	d.Key(input.KeyEnter, 0)
	if picked != "save" {
		t.Fatalf("picked %q", picked)
	}
}

// TestMenuItemTipSurfaces: Menubar menus, ContextMenuAt and a Menu's
// pop-out submenu show item tips too.
func TestMenuItemTipSurfaces(t *testing.T) {
	t.Run("Menubar", func(t *testing.T) {
		menus := []MenubarMenu{{Label: "Edit", Items: []MenubarItem{
			{Label: "Undo"},
			{Label: "Paste special", Disabled: true, Tip: "Coming in M2", Swatch: theme.Hex("#ff0000")},
		}}}
		d := NewDriver(func(c *Context) { Menubar(c, menus) }, DriverOptions{Width: 800, Height: 500})
		d.Settle()
		d.ClickLabel("Edit")
		d.Settle()
		d.Move(mustFind(t, d, "Paste special").Center())
		d.Settle()
		if _, ok := d.FindText("Coming in M2"); !ok {
			t.Fatal("no menubar tip")
		}
		if len(swatchFills(d, theme.Fade(theme.Hex("#ff0000"), .45))) == 0 { // disabled: faded
			t.Fatal("no menubar swatch")
		}
	})
	t.Run("ContextMenuAt", func(t *testing.T) {
		p := &ctxPage{}
		d := ctxDriver(p, tipTestItems())
		d.Settle()
		area := d.r.c.rects[p.area]
		d.RightClick(geom.Pt(area.X+40, area.Y+30))
		d.Settle()
		d.Move(mustFind(t, d, "Save").Center())
		d.Settle()
		if _, ok := d.FindText("Save the document"); !ok {
			t.Fatal("no context menu tip")
		}
	})
	t.Run("MenuSubmenu", func(t *testing.T) {
		sel := NewSignal[string]("")
		items := []MenuItem{{Key: "f", Label: "File", Children: tipTestItems()}}
		d := NewDriver(func(c *Context) { Menu(c, items, sel).Mode(MenuVertical).Width(160).Show() },
			DriverOptions{Width: 800, Height: 500})
		d.Settle()
		d.Move(mustFind(t, d, "File").Center())
		d.Settle()
		d.Move(mustFind(t, d, "Save").Center())
		d.Settle()
		if _, ok := d.FindText("Save the document"); !ok {
			t.Fatal("no submenu tip")
		}
	})
}

// swatchFills returns the fills of colour col.
func swatchFills(d *Driver, col theme.Color) []paint.FillRect {
	var out []paint.FillRect
	for _, op := range d.r.List().Ops {
		if f, ok := op.(paint.FillRect); ok && f.Color == col {
			out = append(out, f)
		}
	}
	return out
}

// TestMenuItemSwatch: a Swatch alone is an icon-sized square in the icon
// slot (the label moves past it like after an icon); with an Icon it is a
// bar under the icon. Items without one draw nothing extra.
func TestMenuItemSwatch(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		th := theme.AntDesign()
		tk := th.Components.Dropdown
		red, blue := theme.Hex("#e03131"), theme.Hex("#1971c2")
		items := []MenuItem{
			{Key: "r", Label: "Red", Swatch: red},
			{Key: "b", Label: "Font colour", Icon: icon.Edit, Swatch: blue},
			{Key: "n", Label: "None"},
		}
		d := NewDriver(func(c *Context) {
			dir := LTR
			if rtl {
				dir = RTL
			}
			ConfigProvider(c).Direction(dir).Body(func() {
				Dropdown(c, items).Trigger(TriggerClick).Body(func() { Button(c, "Colour") })
			})
		}, DriverOptions{Width: 800, Height: 500, Theme: th})
		d.Settle()
		d.ClickLabel("Colour")
		d.Settle()
		rr := mustFind(t, d, "Red")
		sq := swatchFills(d, red)
		if len(sq) != 1 || sq[0].Rect.W != tk.IconSize || sq[0].Rect.H != tk.IconSize {
			t.Fatalf("rtl=%v: swatch fills %v", rtl, sq)
		}
		s := sq[0].Rect
		if s.Y < rr.Y || s.Bottom() > rr.Bottom() {
			t.Errorf("rtl=%v: swatch %v outside item %v", rtl, s, rr)
		}
		lx, ok := glyphRunX(d, rr, 3)
		if !ok {
			t.Fatalf("rtl=%v: no label run in %v", rtl, rr)
		}
		if !rtl && (s.X != rr.X+tk.ItemPaddingInline || lx < s.Right()) {
			t.Errorf("LTR: swatch %v label at %v item %v", s, lx, rr)
		}
		if rtl && (s.Right() != rr.Right()-tk.ItemPaddingInline || lx > s.X) {
			t.Errorf("RTL: swatch %v label at %v item %v", s, lx, rr)
		}
		bar := swatchFills(d, blue)
		if len(bar) != 1 || bar[0].Rect.W != tk.IconSize || bar[0].Rect.H != 3 {
			t.Fatalf("rtl=%v: bar fills %v", rtl, bar)
		}
	}
}

// glyphRunX returns the start of the n-glyph text run drawn inside r.
func glyphRunX(d *Driver, r geom.Rect, n int) (float32, bool) {
	for _, op := range d.r.List().Ops {
		if t, ok := op.(paint.Text); ok && len(t.Glyphs) == n && r.Contains(t.Origin) {
			return t.Origin.X, true
		}
	}
	return 0, false
}
