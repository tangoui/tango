package ui

import (
	"bytes"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/theme"
)

func TestOverlayFollowsScrollAndScale(t *testing.T) {
	for _, tc := range []struct {
		name    string
		build   func(*Context)
		trigger string
		role    a11y.Role
		label   string
	}{
		{"tooltip", func(c *Context) {
			Tooltip(c, "Help", func() { Button(c, "Anchor") }).Open(NewSignal(true))
		}, "", a11y.RoleTooltip, "Help"},
		{"submenu", func(c *Context) {
			Menu(c, []MenuItem{{Key: "parent", Label: "Parent", Children: []MenuItem{{Key: "child", Label: "Child"}}}}, nil).
				Mode(MenuHorizontal).TriggerSubMenuAction(TriggerClick).Show()
		}, "Parent", a11y.RoleMenu, ""},
		{"palette", func(c *Context) {
			ColorPicker(c, NewSignal(theme.Hex("#1677ff"))).Trigger(TriggerHover).Open()
		}, "", a11y.RoleDialog, ZhCN.A11y.Color},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := NewDriver(func(c *Context) {
				Scroll(c, func() {
					Column(c, func() {
						Gap(c, 100)
						tc.build(c)
						Gap(c, 450)
					}, layout.Pad(64))
				}, layout.Size(540, 340))
			}, DriverOptions{Width: 640, Height: 500, Accessibility: true})
			defer d.Runner().Close()
			d.Settle()
			if tc.trigger != "" {
				if err := d.ClickLabel(tc.trigger); err != nil {
					t.Fatal(err)
				}
			}
			bounds := func() a11y.Rect {
				t.Helper()
				node, ok := d.A11yFind(tc.role, tc.label)
				if !ok {
					t.Fatal("overlay is missing")
				}
				return node.Bounds
			}
			before := bounds()
			d.Scroll(geom.Pt(12, 240), 40)
			after := bounds()
			if after.Y >= before.Y {
				t.Fatalf("overlay did not follow scroll: %+v → %+v", before, after)
			}
			check := func() {
				t.Helper()
				d.Settle()
				previous := bounds()
				pixels := bytes.Clone(d.Image().Pix)
				d.Runner().Invalidate()
				d.Settle()
				if rebuilt := bounds(); rebuilt != previous || !bytes.Equal(d.Image().Pix, pixels) {
					t.Fatalf("overlay differs from full rebuild: %+v vs %+v", previous, rebuilt)
				}
			}
			check()
			d.Runner().SetUIScale(1.25)
			d.Settle()
			if scaled := bounds(); scaled == after {
				t.Fatal("overlay geometry did not change with UI scale")
			}
			check()
		})
	}
}
