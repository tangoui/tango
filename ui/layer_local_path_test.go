package ui

import (
	"bytes"
	"image/color"
	"reflect"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

// A scroll layer rebases the outer transform, but the path's local control
// points must survive every publication and expansion bit for bit.
func TestPublishedScrollLayerKeepsLocalPathCoordinates(t *testing.T) {
	path := paint.NewPath().MoveTo(12.656855, 9.343145).
		CubeTo(9.343145, 1.3431457, 1.3431457, 12.656855, 4, 8).Close()
	viewport := geom.R(8, 10, 100, 90)
	background := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	ink := color.NRGBA{R: 13, G: 21, B: 34, A: 255}
	r := &Runner{c: &Context{}}
	var cache paint.FlattenCache
	for _, tc := range []struct{ offset, position float32 }{{0, 25}, {-37, 25}, {-38.5, 25}, {-65536, 25.1234}, {0, 25}} {
		y := tc.offset
		body := paint.List{Background: background}
		body.Transform(geom.Translate(18, tc.position))
		body.Clip(geom.R(0, 0, 20, 20), geom.Radii{})
		body.Transform(geom.Translate(2, 3))
		body.Path(path, ink)
		body.Pop()
		body.Pop()
		body.Pop()
		r.list = body
		r.scrollPaint.frame.layers = []scrollLayer{{
			scrollLayerInfo: scrollLayerInfo{ID: 1, Viewport: viewport, Offset: geom.Pt(0, y)},
			begin:           0, end: len(body.Ops), bodyBegin: 0, bodyEnd: len(body.Ops),
			eligible: true, output: true, opacity: 1,
		}}
		r.publishScrollLayers()
		for _, op := range r.scrollPaint.published.Ops {
			if fill, ok := op.(paint.FillPath); ok && !reflect.DeepEqual(fill.Path, path) {
				t.Errorf("published path coordinates changed at offset %v", y)
			}
		}
		var flat paint.List
		paint.FlattenLayers(&flat, r.scrollPaint.published, &cache)
		var actual []paint.Op
		for _, op := range flat.Ops[1 : len(flat.Ops)-1] {
			if _, ok := op.(paint.Damage); !ok {
				actual = append(actual, op)
			}
		}
		if len(actual) == len(body.Ops)+2 {
			// A separate rebase preserves a fractional outer transform when
			// the layer origin is too large for lossless float32 addition.
			if actual[0] != (paint.PushTransform{M: geom.Identity()}) || actual[len(actual)-1] != (paint.Pop{}) {
				t.Fatalf("layer rebase did not cancel at offset %v", y)
			}
			actual = actual[1 : len(actual)-1]
		}
		if !reflect.DeepEqual(actual, body.Ops) {
			t.Errorf("expanded commands differ at offset %v", y)
		}
		var expected paint.List
		expected.Background = background
		expected.Clip(viewport, geom.Radii{})
		expected.Ops = append(expected.Ops, body.Ops...)
		expected.Pop()
		a, b := paint.NewCPU(), paint.NewCPU()
		size := geom.Size{W: 120, H: 110}
		if err := a.Render(&flat, size, 2); err != nil {
			t.Fatal(err)
		}
		if err := b.Render(&expected, size, 2); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a.Image().Pix, b.Image().Pix) {
			t.Errorf("CPU pixels differ at offset %v", y)
		}
	}
}
