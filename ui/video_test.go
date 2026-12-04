package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
)

func init() {
	registerPerf(perfFixture{
		Name: "Video",
		Build: func(c *Context) {
			Video(c, nil, layout.Size(480, 270)).Radius(c.Theme.RadiusLG)
		},
	})
}

func TestVideoFit(t *testing.T) {
	bounds := geom.Rect{X: 30, Y: 50, W: 160, H: 160}
	for _, tc := range []struct {
		fit  VideoFit
		want geom.Rect
	}{
		{VideoContain, geom.Rect{X: 30, Y: 90, W: 160, H: 80}},
		{VideoCover, geom.Rect{X: -50, Y: 50, W: 320, H: 160}},
		{VideoFill, bounds},
	} {
		if got := videoRect(bounds, 640, 320, tc.fit); got != tc.want {
			t.Errorf("fit %d: got %+v, want %+v", tc.fit, got, tc.want)
		}
	}
}
