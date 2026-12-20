package paint

import (
	"image"
	"testing"
)

func TestCPUScrollDamageStopsAtFullReplayBudget(t *testing.T) {
	for _, tc := range []struct {
		name string
		tile int
		want int
	}{
		{name: "rectangle limit", tile: 2, want: 17},
		{name: "pixel limit", tile: 20, want: 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := NewCPU()
			r.img = image.NewRGBA(image.Rect(0, 0, 80, 80))
			var damage []image.Rectangle
			for y := 0; y < 80; y += tc.tile {
				for x := 0; x < 80; x += tc.tile {
					damage = append(damage, image.Rect(x, y, x+tc.tile, y+tc.tile))
				}
			}
			if got := len(r.shiftScrollLayers(nil, damage)); got != tc.want {
				t.Fatalf("split %d damage rectangles, want to stop at %d", got, tc.want)
			}
		})
	}
}
