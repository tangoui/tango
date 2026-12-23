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

func TestCPUDamageManyAdjacentRectsKeepsLocalReplay(t *testing.T) {
	size := geom.Size{W: 1280, H: 800}
	dirty := make([]image.Rectangle, 0, 36)
	build := func(ink color.NRGBA) *List {
		l := &List{Background: color.NRGBA{R: 255, G: 255, B: 255, A: 255}}
		for y := range 3 {
			for x := range 12 {
				l.Fill(geom.R(float32(x*94+6), float32(y*36+6), 92, 34), geom.Rad(4), ink)
			}
		}
		l.Path(NewPath().MoveTo(20, 400).LineTo(800, 460).LineTo(600, 580).Close(), color.NRGBA{B: 180, A: 255})
		return l
	}
	for y := range 3 {
		for x := range 12 {
			dirty = append(dirty, image.Rect(x*94+5, y*36+5, x*94+99, y*36+41))
		}
	}
	r, ref := NewCPU(), NewCPU()
	if err := r.Render(build(color.NRGBA{R: 200, A: 255}), size, 1); err != nil {
		t.Fatal(err)
	}
	after := build(color.NRGBA{G: 160, A: 255})
	partial, err := r.RenderDamage(after, size, 1, dirty)
	if err != nil {
		t.Fatal(err)
	}
	if !partial || r.repaintPixels > 125000 {
		t.Fatalf("36 adjacent damage rectangles replayed %d pixels, partial=%v", r.repaintPixels, partial)
	}
	if err := ref.Render(after, size, 1); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Image().Pix, ref.Image().Pix) {
		t.Fatal("coalesced damage replay differs from full replay")
	}
	// Widely separated rectangles still exceed the existing pixel budget.
	dirty = append(dirty, image.Rect(1260, 780, 1280, 800))
	if partial, err := r.RenderDamage(after, size, 1, dirty); err != nil || partial {
		t.Fatalf("over-budget bounding rectangle partial=%v err=%v", partial, err)
	}
	// The scroll-layer damage partitioner may return only a prefix when
	// it exceeds the rectangle budget. That prefix cannot bound all damage.
	layered := func(ink color.NRGBA) *List {
		body := build(ink)
		l := &List{Background: body.Background}
		l.PushLayer(PushLayer{ID: 1, Viewport: geom.R(0, 0, size.W, size.H), Opacity: 1})
		l.Ops = append(l.Ops, body.Ops...)
		l.PopLayer()
		return l
	}
	if err := r.Render(layered(color.NRGBA{R: 200, A: 255}), size, 1); err != nil {
		t.Fatal(err)
	}
	partial, err = r.RenderDamage(layered(color.NRGBA{G: 160, A: 255}), size, 1, dirty[:36])
	if err != nil || partial || !slices.Equal(r.Image().Pix, ref.Image().Pix) {
		t.Fatalf("bounded scroll damage partial=%v err=%v", partial, err)
	}
}
