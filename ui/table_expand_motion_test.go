package ui

import (
	"testing"
	"time"

	"github.com/tangoui/tango/ui/theme"
)

// TestTableExpandIconMotion: the expand and tree toggle icons turn over
// 300ms with CSS ease-out (antd 6.7 table/style/expand.js).
func TestTableExpandIconMotion(t *testing.T) {
	cols := []TableColumn{{Key: "a", Title: "A", Width: 120, Text: func(int) string { return "x" }}}
	pages := []struct {
		name, icon string
		page       func(c *Context)
	}{
		{"row", "expand:0", func(c *Context) {
			Table(c, cols, 1).Expandable(func(int) { Text(c, "detail") }).Show()
		}},
		{"tree", "tree:0", func(c *Context) {
			Table(c, cols, 2).Tree([]int{0}, func(i int) []int {
				if i == 0 {
					return []int{1}
				}
				return nil
			}).Show()
		}},
	}
	for _, tc := range pages {
		t.Run(tc.name, func(t *testing.T) {
			d := NewDriver(tc.page, DriverOptions{Width: 300, Height: 240, Theme: theme.AntDesign(), Animations: true})
			d.Settle()
			value := func() float32 {
				t.Helper()
				var icons []float32
				for k, a := range d.r.c.anims {
					if k.slot == "open" {
						icons = append(icons, a.val)
					}
				}
				if len(icons) != 1 {
					t.Fatalf("%d icon animations, want 1", len(icons))
				}
				return icons[0]
			}
			menuMotionClick(t, d, tc.icon)
			start := value()
			menuMotionStep(d, 150*time.Millisecond)
			if got := value(); start > 0.01 || got < 0.67 || got > 0.70 {
				t.Errorf("open: start %g, 150ms %g, want 0 and 0.685", start, got)
			}
			menuMotionStep(d, 140*time.Millisecond)
			if got := value(); got >= 1 {
				t.Errorf("open: 290ms %g, want still moving", got)
			}
			menuMotionStep(d, 20*time.Millisecond)
			if got := value(); got != 1 {
				t.Errorf("open: 310ms %g, want 1", got)
			}
			menuMotionClick(t, d, tc.icon)
			menuMotionStep(d, 150*time.Millisecond)
			if got := value(); got < 0.30 || got > 0.33 {
				t.Errorf("close: 150ms %g, want 0.315", got)
			}
			menuMotionStep(d, 160*time.Millisecond)
			if got := value(); got != 0 {
				t.Errorf("close: 310ms %g, want 0", got)
			}
		})
	}
}
