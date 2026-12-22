package quartz

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

func TestPlanPureTranslationPixels(t *testing.T) {
	col := color.NRGBA{R: 200, G: 52, B: 91, A: 255}
	rect := geom.R(4.25, 6.5, 19, 15)
	img := image.NewRGBA(image.Rect(0, 0, 9, 7))
	draw.Draw(img, img.Bounds(), image.NewUniform(col), image.Point{}, draw.Src)
	ops := []paint.Op{
		paint.FillRect{Rect: rect, Color: col},
		paint.FillRect{Rect: rect, Radii: geom.Rad(3), Color: col},
		paint.StrokeRect{Rect: rect, Radii: geom.Rad(3), Width: 1.5, Color: col},
		paint.ShadowRect{Rect: rect, Shadow: paint.Shadow{X: 2, Y: 3, Blur: 2, Color: col}},
		paint.FillPath{Path: paint.NewPath().MoveTo(3, 4).QuadTo(19, 1, 21, 14).LineTo(4, 20).Close(), Color: col},
		paint.LinearGradient{Rect: rect, P0: geom.Pt(4, 6), P1: geom.Pt(22, 19), From: col, To: color.NRGBA{B: 255, A: 255}},
		paint.Checker{Rect: rect, Radii: geom.Rad(2), Cell: 3.25},
		paint.Text{Origin: geom.Pt(6, 13), Glyphs: []paint.Glyph{{Src: &planGlyphSource{}, ID: 2, Size: 11, X: 1.23}}, Color: col},
		paint.Image{Rect: rect, Img: img},
	}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, leaf := range ops {
			list := &paint.List{Ops: []paint.Op{
				paint.PushTransform{M: geom.Translate(5.75, 3.5)},
				paint.PushClip{Rect: geom.R(1, 0, 30, 30)},
				paint.PushTransform{M: geom.Translate(2.125, 4.25)},
				leaf,
				paint.Pop{}, paint.Pop{}, paint.Pop{},
				paint.FillRect{Rect: geom.R(1, 1, 3, 4), Color: col},
			}}
			size := geom.Size{W: 64, H: 60}
			s := newScene(nil)
			if err := s.plan(list, size, scale); err != nil {
				t.Fatal(err)
			}
			if s.full {
				t.Fatalf("%T at %g: pure translation caused full fallback", leaf, scale)
			}
			got := image.NewRGBA(s.bounds)
			for _, it := range s.items {
				if it.kind == itemSolid {
					draw.Draw(got, it.frame, image.NewUniform(it.color), image.Point{}, draw.Over)
				} else {
					patch := s.pixels(it)
					draw.Draw(got, patch.Rect, patch, patch.Rect.Min, draw.Over)
				}
			}
			ref := paint.NewCPU()
			if err := ref.Render(list, size, scale); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Pix, ref.Image().Pix) {
				for i, v := range got.Pix {
					if v != ref.Image().Pix[i] {
						t.Fatalf("%T @%g: byte %d got %d want %d", leaf, scale, i, v, ref.Image().Pix[i])
					}
				}
			}
		}
	}
}

func TestPlanTranslationAroundScrollLayer(t *testing.T) {
	s := newScene(nil)
	var list paint.List
	list.Transform(geom.Translate(12, 8))
	list.Clip(geom.R(0, 0, 50, 40), geom.Radii{})
	list.PushLayer(paint.PushLayer{ID: 7, Kind: paint.LayerScroll, Opacity: 1, Viewport: geom.R(3, 4, 30, 20), Offset: geom.Pt(0, -5)})
	list.Transform(geom.Translate(4, 1))
	list.Fill(geom.R(3, 9, 10, 8), geom.Radii{}, color.NRGBA{R: 120, A: 255})
	list.Pop()
	list.PopLayer()
	list.Pop()
	list.Pop()
	if err := s.plan(&list, geom.Size{W: 80, H: 80}, 1); err != nil {
		t.Fatal(err)
	}
	if s.full || len(s.items) != 2 || s.items[0].kind != itemContainer {
		t.Fatalf("translated scroll plan: full=%v items=%+v", s.full, s.items)
	}
	if s.items[0].frame != image.Rect(15, 12, 45, 32) || s.items[1].frame != image.Rect(7, 10, 17, 18) {
		t.Fatalf("container=%v child=%v", s.items[0].frame, s.items[1].frame)
	}
}
