package ui

import (
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/theme"
)

func TestSliderRailStyle(t *testing.T) {
	value := NewSignal[float64](50.0)
	border := color.NRGBA{R: 230, A: 255}
	th := theme.AntDesign().Override(theme.Components{Slider: theme.SliderToken{
		RailSize: 8, RailOverhang: 5, RailBorderWidth: 1, RailBorderColor: border,
	}})
	var slider *SliderW
	d := NewDriver(func(c *Context) {
		Column(c, func() {
			slider = Slider(c, value, 0, 100).Layout(layout.W(140))
		}, layout.Pad(12))
	}, DriverOptions{Theme: th, Width: 180, Height: 46, Scale: 2})
	img := d.Frame()
	track := p2bRect(t, d, slider.track)
	x, y := int((track.X+track.W-2)*2), int((track.Y+11)*2)
	if pixel := img.RGBAAt(x, y); pixel.R < 170 {
		t.Fatalf("rail end lacks the stroke color: %v", pixel)
	}
	d.Click(geom.Pt(track.X+6+(track.W-12)*.25, track.Y+11))
	if value.Peek() != 25 {
		t.Fatalf("rail styling changed pointer mapping: value %v", value.Peek())
	}
}
