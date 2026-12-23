package main

import (
	"testing"
	"time"

	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/theme"
)

// The overview is intentionally clipped to the maximum screenshot height.
// A demo below that clip must not keep requesting focus and redraw the image.
func TestOverviewScreenshotSettles(t *testing.T) {
	previous := inx.otp1.Peek()
	inx.otp1.Set("")
	t.Cleanup(func() { inx.otp1.Set(previous) })
	dash, ov = newDash(), newOverlayState()
	d := ui.NewDriver(overview, ui.DriverOptions{Width: 1200, Height: 3000, Scale: 2, Theme: white(theme.AntDesign())})
	t.Cleanup(d.Runner().Close)
	for range 8 {
		d.Frame()
		if !d.NeedsFrame() {
			return
		}
		d.Advance(16 * time.Millisecond)
	}
	t.Fatal("overview still needs frames after eight screenshot frames")
}

func TestOTPDemoInitialFocus(t *testing.T) {
	previous := inx.otp1.Peek()
	inx.otp1.Set("")
	t.Cleanup(func() { inx.otp1.Set(previous) })
	p, ok := gallery.Find("OTP")
	if !ok {
		t.Fatal("OTP page missing")
	}
	for _, tc := range []struct {
		name    string
		height  float32
		focused bool
	}{
		{"visible", 900, true},
		{"clipped", 40, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := ui.NewDriver(func(c *ui.Context) {
				gallery.Frame(c, p.Title, func() { p.Render(c) })
			}, ui.DriverOptions{Width: 960, Height: tc.height})
			t.Cleanup(d.Runner().Close)
			for range 8 {
				d.Frame()
				if !d.NeedsFrame() {
					break
				}
				d.Advance(16 * time.Millisecond)
			}
			if d.NeedsFrame() {
				t.Fatal("OTP demo did not settle")
			}
			c := d.Runner().Context()
			if got := c.Focused() != 0; got != tc.focused {
				t.Fatalf("focused = %t, want %t", got, tc.focused)
			}
			if tc.focused {
				c.SetFocus(0)
				d.Frame()
				if c.Focused() != 0 {
					t.Fatal("OTP restored focus after it was cleared")
				}
			}
		})
	}
}
