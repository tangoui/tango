package ui

import (
	"bytes"
	"image/color"
	"reflect"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	uitext "github.com/tangoui/tango/ui/text"
)

func layerWorkRunner(t testing.TB, height int, renderer paint.Renderer) *Runner {
	t.Helper()
	return layerWorkRunnerSized(t, height, 120, renderer)
}

func layerWorkRunnerSized(t testing.TB, height int, side float32, renderer paint.Renderer) *Runner {
	t.Helper()
	r := NewRunner(func(c *Context) {
		box := Scroll(c, func() {
			for rowIndex := range height / 40 {
				row := Div(c, layout.H(40), layout.Shrink(0))
				row.n.paintKey, row.n.translationInvariantPaint = true, true
				row.n.paint = func(l *paint.List, rect geom.Rect) {
					l.Fill(rect, geom.Radii{}, color.NRGBA{R: uint8(rowIndex * 17), G: 149, A: 255})
				}
			}
		}, layout.Size(side, side))
		box.Bg(color.NRGBA{A: 255})
		// The thumb's proportional position intentionally depends on content
		// height. Isolate content work; overlay correctness is tested separately.
		box.n.over = nil
	}, RunnerOptions{Renderer: renderer, NoAnimations: true})
	r.Attach(&damageWin{size: geom.Size{W: side + 10, H: side + 10}, scale: 1})
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCPUScrollLayerWorkIsIndependentOfContent(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	t.Setenv("TANGO_PAINT_SHADOW", "0")
	type work struct{ pixels, commands int64 }
	var expected [32]work
	for index, height := range []int{10000, 100000, 1000000} {
		cpu := paint.NewCPU()
		r := layerWorkRunner(t, height, cpu)
		total := work{}
		for frame := range expected {
			r.HandleEvent(input.Scroll{Pos: geom.Pt(60, 60), DY: 40})
			if err := r.Frame(); err != nil {
				t.Fatal(err)
			}
			value := reflect.ValueOf(cpu).Elem()
			got := work{value.FieldByName("repaintPixels").Int(), value.FieldByName("repaintCommands").Int()}
			if got.pixels < 120*40 || got.pixels >= 120*120 {
				t.Fatalf("height %d frame %d did not repaint a strip: %+v", height, frame, got)
			}
			if index == 0 {
				expected[frame] = got
			}
			if got != expected[frame] {
				t.Fatalf("height %d frame %d work=%+v want %+v", height, frame, got, expected[frame])
			}
			total.pixels += got.pixels
			total.commands += got.commands
		}
		t.Logf("height=%d pixels=%d commands=%d frame0=%+v", height, total.pixels, total.commands, expected[0])
		r.Close()
	}
}

func TestCPUScrollLayerRealFontWork(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	t.Setenv("TANGO_PAINT_SHADOW", "0")
	shape := uitext.Shape("Hello world 123", uitext.Style{Size: 13}, uitext.Options{})
	if len(shape.Glyphs) == 0 {
		t.Fatal("missing real font glyphs")
	}
	cpu, ref := paint.NewCPU(), paint.NewCPU()
	r := NewRunner(func(c *Context) {
		box := Scroll(c, func() {
			for rowIndex := range 2500 {
				row := Div(c, layout.H(40), layout.Shrink(0))
				row.n.paintKey, row.n.translationInvariantPaint = true, true
				row.n.paint = func(l *paint.List, rect geom.Rect) {
					l.Fill(rect, geom.Radii{}, color.NRGBA{R: uint8(rowIndex * 17), G: 149, A: 255})
					l.Glyphs(geom.Pt(rect.X+3.25, rect.Y+6), shape.Glyphs, color.NRGBA{A: 255})
				}
			}
		}, layout.Size(120, 120))
		box.Bg(color.NRGBA{A: 255})
		box.n.over = nil
	}, RunnerOptions{Renderer: cpu, NoAnimations: true})
	defer r.Close()
	r.Attach(&damageWin{size: geom.Size{W: 130, H: 130}, scale: 1})
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	for frame := range 32 {
		r.HandleEvent(input.Scroll{Pos: geom.Pt(60, 60), DY: 40})
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
		if err := ref.Render(r.List(), r.renderSize, r.renderScale); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(cpu.Image().Pix, ref.Image().Pix) {
			t.Fatalf("frame %d: font pixels differ", frame)
		}
		got := reflect.ValueOf(cpu).Elem().FieldByName("repaintPixels").Int()
		if got != 120*40 {
			t.Logf("layers=%+v dirty=%v state=%v", r.layers(), r.lastDirty, reflect.ValueOf(cpu).Elem().FieldByName("scrollLayers"))
			for _, layer := range reflect.ValueOf(cpu).Elem().FieldByName("scrollLayers").MapKeys() {
				entry := reflect.ValueOf(cpu).Elem().FieldByName("scrollLayers").MapIndex(layer).Elem()
				t.Logf("unsafe=%v damage=%v overlay=%v", entry.FieldByName("unsafe"), entry.FieldByName("damage"), entry.FieldByName("overlay"))
			}
			t.Fatalf("frame %d replay pixels=%d, want 4800", frame, got)
		}
	}
	t.Log("32 real-font frames: 4800 pixels/frame, byte equality")
}

// The ordinary TableSticky list was replayed once per wheel frame at 2f291bb1.
// Its two coincident scroll viewports cannot be copied independently in
// the CPU framebuffer. Publication must preserve the inexpensive flat path.
func TestCPUStickyScrollKeepsFlatReplay(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	t.Setenv("TANGO_PAINT_SHADOW", "0")
	cpu := paint.NewCPU()
	r, pos, _ := makeStickyScrollRunner(t, true)
	r.renderer, r.cpu = cpu, cpu
	r.dmg.started = false
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	for i := range 32 {
		dy := float32(120)
		if i%16 >= 8 {
			dy = -dy
		}
		r.HandleEvent(input.Scroll{Pos: pos, DY: dy})
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
		if len(r.layers()) < 2 {
			t.Fatalf("fixture lost nested candidates: %+v", r.layers())
		}
		if r.renderList() != &r.list {
			t.Fatal("published redundant nested scroll layers")
		}
		commands := reflect.ValueOf(cpu).Elem().FieldByName("repaintCommands").Int()
		if commands > int64(len(r.list.Ops)) {
			t.Fatalf("replayed %d commands for %d ordinary ops", commands, len(r.list.Ops))
		}
	}
}

func TestRetainedScrollLayerReusesInk(t *testing.T) {
	r := layerWorkRunner(t, 10000, paint.NewCPU())
	defer r.Close()
	// Establish a published layer and then reuse its entire retained body.
	assertCPUScrollPixels(t, r, true)
	layers := r.layers()
	if len(layers) != 1 {
		t.Fatalf("expected one scroll layer, got %d", len(layers))
	}
	id := layers[0].ID
	old := r.scrollPaint.previous[id]
	if !old.output || len(old.ink) == 0 {
		t.Fatal("fixture lacks published ink")
	}
	assertCPUScrollPixels(t, r, true)
	layer := r.scrollPaint.previous[id]
	if len(layer.Damage) != 0 {
		t.Fatalf("unchanged layer damaged: %v", layer.Damage)
	}
	if reflect.ValueOf(old.ink).UnsafePointer() != reflect.ValueOf(layer.ink).UnsafePointer() {
		t.Fatal("unchanged retained layer rebuilt its ink map")
	}
	// A genuine scroll still updates content and remains pixel-equivalent.
	r.HandleEvent(input.Scroll{Pos: geom.Pt(60, 60), DY: 40})
	assertCPUScrollPixels(t, r, true)
}
