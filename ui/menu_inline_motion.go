package ui

import (
	"time"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

var (
	menuCSSEaseInOut = cubicBezier(0.42, 0, 0.58, 1)
	menuCSSEaseOut   = cubicBezier(0, 0, 0.58, 1)
	menuArcoEase     = cubicBezier(0.34, 0.69, 0.1, 1)
)

func menuInlineTiming(flavor theme.Flavor) (time.Duration, func(float64) float64) {
	switch flavor {
	case theme.Element: // el-collapse-transition uses height ease-in-out.
		return 300 * time.Millisecond, menuCSSEaseInOut
	case theme.StyleShadcn: // tw-animate-css collapsible-up/down.
		return 200 * time.Millisecond, menuCSSEaseOut
	case theme.StyleArco: // menu-inline-content, transition-duration-2 and standard.
		return 200 * time.Millisecond, menuArcoEase
	default: // antd genCollapseMotion: motionDurationMid and motionEaseInOut.
		return 200 * time.Millisecond, EaseInOut
	}
}

// inlineSubmenu builds navigation entries in the menu's input scope. Its
// height alone updates in a child scope, so animation ticks reuse the items.
func (m *MenuW) inlineSubmenu(it MenuItem, item *node, level, parent int, open, closing bool) {
	c, th := m.c, m.th
	tk := &th.Components.Menu
	outer := c.box("menu-inline-motion", layout.Column, nil)
	motion := state[*Box](c, outer.n.id, nil)
	owner := c.rs
	var a float32
	dur, ease := menuInlineTiming(th.Flavor)
	outer.inline(func() {
		Scope(c, "height", func() {
			a = c.anim(outer.n.id, "open", b2f(open), b2f(open), dur, ease)
			if open || a > 0 {
				collMotionHeight(c, outer.n, *motion, a)
			} else if *motion != nil {
				owner.obs.MarkDirty() // release the last closing child on this frame
			}
		})
		if !open && a <= 0 {
			*motion = nil
			return
		}
		sub := inlineColumn(c, func() { m.list(it.Children, level+1, parent, closing || !open) }, layout.Shrink(0))
		*motion = sub
		if closing || !open {
			sub.A11yHidden()
		} else {
			m.subSem(item, sub, it.Label)
		}
		if gi := tk.SubMenuGuideInset; gi > 0 {
			// SidebarMenuSub's guide and children share the same clip.
			in := tk.SubMenuItemInset - tk.ItemMarginInline
			pb := tk.SubMenuPaddingBlock
			sub.n.ln.Margin = geom.Insets{Left: in, Right: in}
			sub.n.ln.Padding = geom.Insets{Top: pb, Bottom: pb}
			sub.Paint(func(l *paint.List, r geom.Rect) {
				navVLine(l, c.inline(r).X(gi-in, 1), r.Y+pb, r.H-2*pb, tk.SubMenuGuideColor)
			})
		} else if _, _, _, _, _, _, bg := m.colors(); bg.A > 0 {
			sub.Bg(bg)
		}
	})
}
