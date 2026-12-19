package paint

import (
	"bytes"
	"image"
	"image/color"
	"reflect"
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func TestFlattenLayersMatchesAbsolute(t *testing.T) {
	ink := color.NRGBA{R: 70, G: 120, B: 175, A: 255}
	radii := geom.Rad(3)
	bitmap := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	bitmap.SetNRGBA(0, 0, ink)
	bitmap.SetNRGBA(1, 1, red)
	viewport := geom.R(4, 5, 65, 54)
	draw := func(l *List, x, y float32) {
		l.Fill(geom.R(x+3, y+2, 11, 9), radii, ink)
		l.Stroke(geom.R(x+15, y+3, 16, 14), radii, 2, ink)
		l.Shadows(geom.R(x+38, y+10, 13, 13), radii, []Shadow{{X: 1, Y: 2, Blur: 3, Color: ink}})
		l.Glyphs(geom.Pt(x+8, y+27), []Glyph{{Src: squareGlyphs{}, Size: 7}}, ink)
		l.Path(NewPath().MoveTo(x+19, y+20).QuadTo(x+25, y+27, x+29, y+21).
			LineTo(x+28, y+33).Close(), ink)
		l.LinearStops(geom.R(x+5, y+33, 27, 18), radii,
			geom.Pt(x+5, y+33), geom.Pt(x+32, y+42),
			Stop{0, ink}, Stop{0.7, color.NRGBA{R: 213, G: 11, A: 173}}, Stop{1, ink})
		l.Clip(geom.R(x+30, y+28, 21, 22), radii)
		l.Opacity(0.6)
		l.DrawImage(bitmap, geom.R(x+32, y+29, 17, 21), radii)
		l.Pop()
		l.Pop()
	}
	for _, tt := range []struct {
		name   string
		scale  float32
		offset geom.Point
	}{
		{"vertical", 1, geom.Pt(0, -37)},
		{"half-logical-pixel", 2, geom.Pt(0, -37.5)},
		{"two-axes", 1, geom.Pt(12, -200)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			local, absolute := List{Background: white}, List{Background: white}
			p := tt.offset
			parent := PushLayer{ID: 1, Viewport: viewport, Offset: p, Opacity: 1, Content: geom.R(0, 0, 80, 270)}
			local.PushLayer(parent)
			draw(&local, 0, -p.Y)
			nested := viewport.Offset(-p.X, -p.Y)
			local.PushLayer(PushLayer{ID: 2, Viewport: nested, Offset: nested.Min(), Opacity: 0.35})
			draw(&local, 0, 0)
			local.PopLayer()
			local.PopLayer()

			absolute.Clip(viewport, geom.Radii{})
			draw(&absolute, p.X, 0)
			absolute.Clip(viewport, geom.Radii{})
			absolute.Opacity(0.35)
			draw(&absolute, viewport.X, viewport.Y)
			absolute.Pop()
			absolute.Pop()
			absolute.Pop()

			var flat List
			FlattenLayers(&flat, &local, nil)
			a, b := NewCPU(), NewCPU()
			size := geom.Size{W: 75, H: 60}
			if err := a.Render(&flat, size, tt.scale); err != nil {
				t.Fatal(err)
			}
			if err := b.Render(&absolute, size, tt.scale); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(a.Image().Pix, b.Image().Pix) {
				t.Fatal("flattened and absolute rasters differ")
			}
		})
	}
}

func TestFlattenCacheReusesUnchangedLayers(t *testing.T) {
	build := func(offset geom.Point) *List {
		l := new(List)
		l.PushLayer(PushLayer{ID: 1, Viewport: geom.R(0, 0, 30, 40), Offset: offset, Opacity: 1})
		l.Fill(geom.R(0, 10, 30, 8), geom.Radii{}, red)
		l.PopLayer()
		l.PushLayer(PushLayer{ID: 2, Viewport: geom.R(40, 0, 50, 40), Offset: geom.Pt(40, 0), Opacity: 1})
		l.Path(NewPath().MoveTo(1, 1).LineTo(9, 2).LineTo(3, 8).Close(), blu)
		l.PopLayer()
		return l
	}
	var cached, uncached List
	var cache FlattenCache
	FlattenLayers(&cached, build(geom.Pt(0, 0)), &cache)
	path := cached.Ops[4].(FillPath).Path
	FlattenLayers(&cached, build(geom.Pt(0, -2)), &cache)
	if got := cached.Ops[4].(FillPath).Path; got != path {
		t.Fatal("unchanged layer regenerated its translated path")
	}
	FlattenLayers(&uncached, build(geom.Pt(0, -2)), nil)
	if !reflect.DeepEqual(cached.Ops, uncached.Ops) {
		t.Fatal("cached expansion differs from uncached expansion")
	}
}

func TestCPURejectsUnflattenedLayer(t *testing.T) {
	var l List
	l.PushLayer(PushLayer{ID: 1, Viewport: geom.R(0, 0, 10, 10), Opacity: 1})
	l.PopLayer()
	if err := NewCPU().Render(&l, geom.Size{W: 10, H: 10}, 1); err == nil {
		t.Fatal("CPU accepted local coordinates without flattening")
	}
}

func TestFlattenLayersExceptNested(t *testing.T) {
	var l, partial, flat, expanded List
	l.Background = white
	l.PushLayer(PushLayer{ID: 1, Kind: LayerScroll, Viewport: geom.R(4, 4, 40, 40), Offset: geom.Pt(4, -5), Opacity: 1})
	l.PushLayer(PushLayer{ID: 2, Kind: LayerOpacity, Viewport: geom.R(0, 8, 20, 20), Offset: geom.Pt(2, 8), Opacity: .4})
	l.Fill(geom.R(1, 1, 12, 12), geom.Radii{}, red)
	l.PopLayer()
	l.PopLayer()
	var cache FlattenCache
	FlattenLayersExcept(&partial, &l, &cache, func(kind LayerKind) bool { return kind == LayerScroll })
	count := 0
	for _, op := range partial.Ops {
		if layer, ok := op.(PushLayer); ok {
			count++
			if layer.ID != 1 {
				t.Fatal("unsupported inner layer retained")
			}
		}
	}
	if count != 1 {
		t.Fatalf("got %d retained layers", count)
	}
	FlattenLayers(&flat, &partial, &cache)
	FlattenLayers(&expanded, &l, nil)
	a, b := NewCPU(), NewCPU()
	size := geom.Size{W: 60, H: 60}
	if err := a.Render(&flat, size, 1); err != nil {
		t.Fatal(err)
	}
	if err := b.Render(&expanded, size, 1); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Image().Pix, b.Image().Pix) {
		t.Fatal("partial flatten changes pixels")
	}
}
