package paint

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func TestCPUDamageMatchesFullReplay(t *testing.T) {
	const scale = 1.25
	size := geom.Size{W: 400, H: 220}
	build := func(mark color.NRGBA, blur bool) *List {
		l := opacityScene()
		l.Clip(geom.R(0, 0, 330, 150), geom.Rad(22))
		l.Transform(geom.Rotate(0.081))
		l.Path(NewPath().MoveTo(0, 12.3).LineTo(307, 116).LineTo(5, 90).Close(), color.NRGBA{B: 111, A: 195})
		l.Pop()
		l.Pop()
		l.Path(NewPath().MoveTo(9.3, 3.8).LineTo(333.4, 169).LineTo(7, 102).Close(), color.NRGBA{R: 90, A: 113})
		l.Fill(geom.R(18, 30, 18, 20), geom.Rad(4), mark)
		if blur {
			l.BackdropBlur(geom.R(14, 19, 90, 80), geom.Rad(3), 10)
		}
		return l
	}
	r, ref := NewCPU(), NewCPU()
	frames := []struct {
		mark  color.NRGBA
		dirty []image.Rectangle
		blur  bool
	}{
		{mark: color.NRGBA{G: 90, A: 200}, dirty: []image.Rectangle{}},
		{mark: color.NRGBA{R: 240, A: 190}, dirty: []image.Rectangle{image.Rect(22, 37, 41, 63), image.Rect(36, 37, 45, 63)}},
		{dirty: []image.Rectangle{image.Rect(22, 37, 45, 63)}},
		{dirty: []image.Rectangle{}},
		{mark: color.NRGBA{B: 230, A: 215}, dirty: []image.Rectangle{image.Rect(22, 37, 45, 63)}, blur: true},
	}
	for i, f := range frames {
		l := build(f.mark, f.blur)
		if _, err := r.RenderDamage(l, size, scale, f.dirty); err != nil {
			t.Fatal(err)
		}
		_ = ref.Render(l, size, scale)
		if !slices.Equal(r.Image().Pix, ref.Image().Pix) {
			for y := range ref.Image().Bounds().Dy() {
				for x := range ref.Image().Bounds().Dx() {
					got, want := r.Image().RGBAAt(x, y), ref.Image().RGBAAt(x, y)
					if got != want {
						t.Fatalf("frame %d pixel (%d,%d) = %v, want %v", i, x, y, got, want)
					}
				}
			}
		}
	}
}

func TestCPUDamageInsideRoundedClipKeepsPathCoverage(t *testing.T) {
	const scale = 1.25
	size := geom.Size{W: 320, H: 200}
	l := &List{Background: color.NRGBA{B: 193, A: 121}}
	l.Clip(geom.R(0.3, 0.8, 317, 198), geom.Rad(13))
	l.Path(NewPath().MoveTo(20.1, 40.3).LineTo(250.2, 99.8).LineTo(33, 150).Close(),
		color.NRGBA{R: 137, G: 82, A: 172})
	l.Pop()
	r, ref := NewCPU(), NewCPU()
	if err := r.Render(l, size, scale); err != nil {
		t.Fatal(err)
	}
	if err := ref.Render(l, size, scale); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RenderDamage(l, size, scale, []image.Rectangle{image.Rect(101, 54, 170, 119)}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Image().Pix, ref.Image().Pix) {
		t.Fatal("partial rasterization changed pixels under the rounded clip")
	}
}
