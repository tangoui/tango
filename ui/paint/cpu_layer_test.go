package paint

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func scrollLayerScene(view geom.Rect, offset float32, ancestor geom.Rect, overlay int) *List {
	l := &List{Background: white}
	if !ancestor.Empty() {
		l.Clip(ancestor, geom.Radii{})
	}
	l.PushLayer(PushLayer{ID: 1, Kind: LayerScroll, Viewport: view, Offset: geom.Pt(view.X, view.Y-offset), Opacity: 1, Clear: white})
	for row := range 40 {
		y := float32(row * 20)
		l.Fill(geom.R(0, y, view.W, 20), geom.Radii{}, color.NRGBA{R: uint8(row * 31), G: 100, B: 150, A: 100})
		l.Glyphs(geom.Pt(8, y+14), []Glyph{{Src: squareGlyphs{}, Size: 8, X: .25}, {Src: squareGlyphs{}, Size: 8, X: 10.75}}, red)
	}
	l.Add(Damage{})
	l.PopLayer()
	if !ancestor.Empty() {
		l.Pop()
	}
	if overlay != 0 {
		l.Fill(geom.R(view.Right()-8, view.Y+25+float32(overlay), 6, 45), geom.Rad(3), color.NRGBA{A: 130})
		l.Stroke(geom.R(view.Right()-30, view.Y+75, 40, 20), geom.Rad(3), 2, blueOrRed(overlay))
	}
	return l
}

func blueOrRed(i int) color.NRGBA {
	if i%2 == 0 {
		return blu
	}
	return red
}

func checkCPUScrollFrames(t *testing.T, view, ancestor geom.Rect, scale float32, overlay bool, checkWork bool) {
	t.Helper()
	size := geom.Size{W: 300, H: 220}
	r, ref := NewCPU(), NewCPU()
	var flat List
	for frame := range 24 {
		offset := float32(frame * 7)
		if frame >= 12 {
			offset = float32((24 - frame) * 7)
		}
		decor := 0
		if overlay && frame%5 != 0 {
			decor = frame + 1
		}
		l := scrollLayerScene(view, offset, ancestor, decor)
		var dirty []image.Rectangle
		if frame != 0 {
			dirty = []image.Rectangle{image.Rect(0, 0, int(size.W*scale), int(size.H*scale))}
		}
		// The presenter only needs the view and overlay areas. In this fixture
		// the overlay test uses a full-window rectangle to exercise subtraction.
		if !overlay && frame != 0 {
			dirty = []image.Rectangle{r.devRect(view)}
		}
		if _, err := r.RenderDamage(l, size, scale, dirty); err != nil {
			t.Fatal(err)
		}
		FlattenLayers(&flat, l, nil)
		if err := ref.Render(&flat, size, scale); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(r.Image().Pix, ref.Image().Pix) {
			for y := range r.Image().Rect.Dy() {
				for x := range r.Image().Rect.Dx() {
					if r.Image().RGBAAt(x, y) != ref.Image().RGBAAt(x, y) {
						t.Fatalf("frame %d pixel (%d,%d): got %v, want %v", frame, x, y, r.Image().RGBAAt(x, y), ref.Image().RGBAAt(x, y))
					}
				}
			}
		}
		if frame > 0 && frame != 12 && r.repaintPixels >= r.img.Rect.Dx()*r.img.Rect.Dy() {
			t.Fatalf("frame %d replayed the complete frame instead of moving pixels", frame)
		}
		if checkWork && frame > 0 && frame != 12 {
			want := int(view.W * 7 * scale * scale)
			if r.repaintPixels != want {
				t.Fatalf("frame %d replayed %d pixels, want %d", frame, r.repaintPixels, want)
			}
		}
	}
}

func TestCPUScrollLayerShiftsInPlace(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		checkCPUScrollFrames(t, geom.R(20, 20, 240, 160), geom.Rect{}, scale, false, true)
	}
}

func TestCPUScrollLayerOverlayRedrawn(t *testing.T) {
	checkCPUScrollFrames(t, geom.R(20, 20, 240, 160), geom.Rect{}, 1, true, false)
}

func TestCPUScrollLayerPartlyClipped(t *testing.T) {
	checkCPUScrollFrames(t, geom.R(20, -80, 240, 160), geom.R(40, 0, 200, 100), 1, false, false)
}
