//go:build windows && (amd64 || arm64)

package d3d11

import (
	"image"
	"image/color"
	"testing"
	"unsafe"

	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/internal/render/gpu/internal/gputest"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

func TestRetainedScrollCompositeAfterRedraw(t *testing.T) {
	d := newTestDevice(t)
	r := gpu.NewRenderer(d)
	r.SetVerify(true)
	shape := gputest.Shape(t, "Tango  •  abcdefg  012345", 14)
	clear := color.NRGBA{R: 232, G: 234, B: 239, A: 255}
	ink := color.NRGBA{R: 22, G: 44, B: 70, A: 255}
	size := geom.Size{W: 800, H: 600}
	viewport := geom.R(0, 0, size.W, size.H)
	for frame, step := range []int{0, 1, 3, 53, 54} {
		top := step * 12
		list := paint.List{Background: clear}
		list.PushLayer(paint.PushLayer{
			ID: 1, Viewport: viewport, Content: geom.R(0, 0, size.W, 2040),
			Offset: geom.Pt(0, -float32(top)), Opacity: 1, Clear: clear,
		})
		list.Add(paint.Damage{})
		list.Clip(viewport.Offset(0, float32(top)), geom.Radii{})
		for y := top / 24 * 24; y < top+int(size.H); y += 24 {
			fill := color.NRGBA{R: 249, G: 250, B: 253 - uint8(y/24%4*7), A: 255}
			list.Fill(geom.R(0, float32(y), size.W, 24), geom.Radii{}, fill)
			list.Add(paint.Text{Origin: geom.Pt(18, float32(y+3)), Glyphs: shape, Color: ink})
		}
		list.Pop()
		list.PopLayer()
		if err := r.Render(&list, size, 1); err != nil {
			t.Fatalf("scroll frame %d: %v", frame, err)
		}
	}
	checkSampledSlots(t, d, 0, 0)
}

func TestImageTilesAfterMaskFrame(t *testing.T) {
	d := newTestDevice(t)
	r := gpu.NewRenderer(d)
	do := func(l *paint.List) *image.RGBA {
		t.Helper()
		if err := r.Render(l, geom.Size{W: 192, H: 128}, 1); err != nil {
			t.Fatal(err)
		}
		p, err := d.ReadPixels()
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	ink := color.NRGBA{R: 25, G: 61, B: 121, A: 255}
	shape := gputest.Shape(t, "Tango  •  abcdefg  012345", 18)
	list := paint.List{Background: color.NRGBA{A: 255}}
	seed := paint.List{Background: list.Background}
	seed.Add(paint.Text{Origin: geom.Pt(4.25, 20), Glyphs: shape, Color: ink})
	for y := range 5 {
		list.Add(paint.Text{Origin: geom.Pt(3, 14+float32(y)*16), Glyphs: shape, Color: ink})
	}
	for i := range 11 {
		tile := image.NewRGBA(image.Rect(0, 0, 32, 10))
		c := color.RGBA{R: uint8(125 + 10*i), G: 100, B: 220, A: 255}
		for y := range 10 {
			for x := range 32 {
				tile.SetRGBA(x, y, c)
			}
		}
		list.DrawImage(tile, geom.R(145, 5+float32(i)*10, 32, 10), geom.Radii{})
	}
	do(&seed)
	for frame := range 2 {
		p := do(&list)
		for i := range 11 {
			want := color.RGBA{R: uint8(125 + 10*i), G: 100, B: 220, A: 255}
			if got := p.RGBAAt(150, 7+10*i); got != want {
				t.Fatalf("frame %d tile %d: got %v, want %v", frame, i, got, want)
			}
		}
	}
	checkSampledSlots(t, d, d.images[11].srv, 0)
}

func checkSampledSlots(t *testing.T, d *Device, imageView, layerView uintptr) {
	t.Helper()
	const getSRVs = int(unsafe.Offsetof(vtID3D11DeviceContext{}.PSGetShaderResources) / slotSize)
	var got [2]uintptr
	comCall(d.ctx, getSRVs, gpu.TexImage, uintptr(len(got)), uintptr(unsafe.Pointer(&got[0])))
	for _, srv := range got {
		release(srv)
	}
	if want := [2]uintptr{imageView, layerView}; got != want {
		t.Fatalf("image and layer SRVs: got %#x, want %#x", got, want)
	}
}
