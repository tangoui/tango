package ui

import (
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

func TestArcoInputPixels(t *testing.T) {
	for _, tc := range []struct {
		name, status           string
		disabled, hover, focus bool
		fill, border           string
	}{
		{name: "default", fill: "#f2f3f5", border: "#f2f3f5"},
		{name: "hover", hover: true, fill: "#e5e6eb", border: "#e5e6eb"},
		{name: "focus", focus: true, fill: "#ffffff", border: "#165dff"},
		{name: "disabled", disabled: true, fill: "#f2f3f5", border: "#f2f3f5"},
		{name: "error", status: "error", fill: "#ffece8", border: "#ffece8"},
		{name: "error-focus", status: "error", focus: true, fill: "#ffffff", border: "#f53f3f"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value := NewSignal("Input")
			var frame, edit ID
			d := NewDriver(func(c *Context) {
				Column(c, func() {
					w := Input(c, value).Width(150).Status(tc.status).Disabled(tc.disabled)
					frame, edit = w.box.id, w.ed.id
				}, layout.Pad(8))
			}, DriverOptions{Width: 220, Height: 60, Theme: theme.Arco()})
			defer d.Runner().Close()
			d.Settle()
			r, ok := d.Runner().Context().RectOf(frame)
			if !ok {
				t.Fatal("input frame not found")
			}
			if tc.hover {
				d.Move(r.Center())
			}
			if tc.focus {
				d.Runner().Context().SetFocus(edit)
			}
			d.Settle()
			arcoPixel(t, d, int(r.Right())-8, int(r.Center().Y), tc.fill)
			arcoPixel(t, d, int(r.Center().X), int(r.Y), tc.border)
		})
	}
}

func TestArcoButtonPixels(t *testing.T) {
	for _, tc := range []struct {
		name         string
		set          func(*ButtonW)
		fill, border string
		dashed       bool
	}{
		{"primary", func(b *ButtonW) { b.Primary() }, "#165dff", "", false},
		{"secondary", func(b *ButtonW) { b.Secondary() }, "#f2f3f5", "", false},
		{"default", func(*ButtonW) {}, "#f2f3f5", "", false},
		{"outline", func(b *ButtonW) { b.Appearance(ButtonOutlined) }, "#ffffff", "#165dff", false},
		{"text", func(b *ButtonW) { b.Text() }, "#ffffff", "", false},
		{"dashed", func(b *ButtonW) { b.Dashed() }, "#f2f3f5", "#e5e6eb", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var id ID
			d := NewDriver(func(c *Context) {
				Column(c, func() {
					b := Button(c, "Test").Layout(layout.W(100))
					tc.set(b)
					id = b.n.id
				}, layout.Pad(8))
			}, DriverOptions{Width: 160, Height: 60, Theme: theme.Arco()})
			defer d.Runner().Close()
			d.Settle()
			r, ok := d.Runner().Context().RectOf(id)
			if !ok {
				t.Fatal("button frame not found")
			}
			arcoPixel(t, d, int(r.Right())-8, int(r.Center().Y), tc.fill)
			if tc.border == "" {
				return
			}
			if !tc.dashed {
				arcoPixel(t, d, int(r.Center().X), int(r.Y), tc.border)
			}
			arcoButtonBorder(t, d.Runner().List().Ops, r, tc.border, tc.dashed)
		})
	}
}

func arcoPixel(t *testing.T, d *Driver, x, y int, want string) {
	t.Helper()
	got := color.NRGBAModel.Convert(d.Image().At(x, y)).(color.NRGBA)
	if got != theme.Hex(want) {
		t.Errorf("pixel (%d, %d) = %s, want %s", x, y, theme.HexString(got), want)
	}
}

func arcoButtonBorder(t *testing.T, ops []paint.Op, r geom.Rect, want string, dashed bool) {
	t.Helper()
	for _, op := range ops {
		if s, ok := op.(paint.StrokeRect); ok && s.Rect == r && s.Color == theme.Hex(want) && (len(s.Dash) > 0) == dashed {
			return
		}
	}
	t.Errorf("no button border with color %s and dashed=%t", want, dashed)
}
