package ui

import (
	"image/color"
	"slices"
	"testing"
	"time"
	"unsafe"

	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/internal/render/gpu/cpuexec"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/internal/paintstate"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

func TestScrollLayerWorkIsIndependentOfContent(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	t.Setenv("TANGO_PAINT_SHADOW", "0")
	type work struct {
		callbacks, commands, pixels, rects, hits int
	}
	var expected [32]work
	for sizeIndex, height := range []int{10_000, 100_000, 1_000_000} {
		var box *ScrollBox
		var paints int
		var offscreen ID
		device := cpuexec.NewDevice()
		renderer := gpu.NewRenderer(device)
		renderer.SetVerify(false)
		r := NewRunner(func(c *Context) {
			box = Scroll(c, func() {
				for rowIndex := range height / 40 {
					row := Div(c, layout.H(40), layout.Shrink(0))
					if rowIndex == 240 {
						offscreen = row.ID()
					}
					row.n.paintKey, row.n.translationInvariantPaint = true, true
					row.n.paint = func(l *paint.List, r geom.Rect) {
						// Count frame paints independently of development probes.
						if c.painting == row.n {
							paints++
						}
						l.Fill(r, geom.Radii{}, color.NRGBA{G: 149, A: 255})
					}
				}
			}, layout.Size(120, 120))
			box.Bg(color.NRGBA{A: 255})
		}, RunnerOptions{Renderer: renderer, NoAnimations: true})
		t.Cleanup(r.Close)
		r.Attach(&damageWin{size: geom.Size{W: 130, H: 130}, scale: 1})
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
		total := work{}
		start := time.Now()
		for frame := range expected {
			paints = 0
			r.HandleEvent(input.Scroll{Pos: geom.Pt(60, 60), DY: 40})
			if err := r.Frame(); err != nil {
				t.Fatal(err)
			}
			layers := device.Last().Retained
			if len(layers) != 1 {
				t.Fatalf("height %d frame %d: %d retained layers", height, frame, len(layers))
			}
			got := work{paints, r.c.fp.paintEnd, layers[0].UpdatedPixels, len(r.c.paintSubtrees.rects), len(r.c.hits)}
			if got.callbacks != 1 || got.pixels != 120*40 {
				t.Logf("layers=%+v fullLayout=%v fullPaint=%v ops=%d", r.layers(), r.layoutFull, r.c.fullPaint, len(r.List().Ops))

				t.Fatalf("height %d frame %d: work %+v, expected one new row and a 40 px strip", height, frame, got)
			}
			if sizeIndex == 0 {
				expected[frame] = got
			}
			if got != expected[frame] {
				t.Fatalf("height %d frame %d: work %+v vs %+v", height, frame, got, expected[frame])
			}
			if rect, ok := r.c.RectOf(offscreen); !ok || rect.Y != float32((240-frame-1)*40) {
				t.Fatalf("height %d frame %d: lazy offscreen rectangle %v, present %v", height, frame, rect, ok)
			}
			total.rects += got.rects
			total.hits += got.hits
			total.callbacks += got.callbacks
			total.commands += got.commands
			total.pixels += got.pixels
		}
		t.Logf("height=%d callbacks=%d commands=%d updated_pixels=%d rects/frame=%d hits/frame=%d retained_bytes=%d node_bytes=%d reference_us_per_frame=%.3f", height, total.callbacks,
			total.commands, total.pixels, total.rects/32, total.hits/32, renderer.ResourceStats().RetainedBytes, unsafe.Sizeof(node{}),
			float64(time.Since(start).Nanoseconds())/1000/float64(len(expected)))
		r.Close()
	}
}

func TestTableStickyScrollPaintWork(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	t.Setenv("TANGO_PAINT_SHADOW", "0")
	r, pt, _ := makeStickyScrollRunner(t, false)
	r.HandleEvent(input.Scroll{Pos: pt, DY: 120})
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	if len(r.layers()) == 0 {
		t.Fatal("TableSticky never produced a layer")
	}
	prior := make(map[ID]geom.Rect)
	for _, rec := range r.c.fp.previousSnapshot() {
		if rec.n.kind == "tr" || rec.n.kind == "td" {
			prior[rec.id] = rec.rect
		}
	}
	oldOffset := r.layers()[0].Offset
	calls, reused := 0, 0
	type invocation struct {
		id   ID
		rect geom.Rect
	}
	var painted []invocation
	r.observeScrollPainter = func(n *node, retained bool) {
		if n.kind == "tr" || n.kind == "td" {
			if retained {
				reused++
			} else {
				calls++
				painted = append(painted, invocation{n.id, n.abs})
			}
		}
	}
	r.HandleEvent(input.Scroll{Pos: pt, DY: 120})
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	delta := r.layers()[0].Offset.Sub(oldOffset)
	var entering, moved, remained int
	for _, call := range painted {
		old, ok := prior[call.id]
		switch {
		case !ok:
			entering++
		case old.Offset(delta.X, delta.Y) != call.rect:
			moved++
		default:
			remained++
		}
	}
	t.Logf("TableSticky body painters called=%d reused=%d entering=%d moved=%d unchanged=%d", calls, reused, entering, moved, remained)
	if reused == 0 || remained != 0 {
		t.Fatalf("TableSticky repainted %d body nodes whose geometry follows scroll", remained)
	}
}

func TestScrollLayerTablePainterTranslation(t *testing.T) {
	r, _, _ := makeStickyScrollRunner(t, false)
	tested := make(map[string]int)
	for _, rec := range r.c.fp.previousSnapshot() {
		n := rec.n
		if !n.translationInvariantPaint || n.kind != "tr" && n.kind != "td" {
			continue
		}
		for _, painter := range []PaintFunc{n.paint, n.over} {
			if painter == nil {
				continue
			}
			var origin, moved paint.List
			painter(&origin, n.abs)
			painter(&moved, n.abs.Offset(0, -37))
			offset := make([]paint.Op, 0, len(origin.Ops))
			for _, op := range origin.Ops {
				offset = append(offset, paintstate.TranslateOp(op, 0, -37).(paint.Op))
			}
			if !slices.EqualFunc(offset, moved.Ops, func(a, b paint.Op) bool { return paintstate.EqualOp(a, b) }) {
				t.Fatalf("%s painter changed drawing under a vertical translation", n.kind)
			}
			tested[n.kind]++
		}
	}
	if tested["tr"] == 0 || tested["td"] == 0 {
		t.Fatalf("tested table painter categories %v", tested)
	}
}

func TestScrollLayerClockPaintUpdatesTexture(t *testing.T) {
	now := time.Unix(1, 0)
	device := cpuexec.NewDevice()
	renderer := gpu.NewRenderer(device)
	renderer.SetVerify(false)
	r := NewRunner(func(c *Context) {
		box := Scroll(c, func() {
			Custom(c, nil, func(l *paint.List, r geom.Rect) {
				value := uint8(c.Now().Unix())
				l.Fill(r, geom.Radii{}, color.NRGBA{R: value, G: 120, A: 255})
			}, layout.Size(30, 20))
			Gap(c, 200)
		}, layout.Size(80, 70))
		box.Bg(color.NRGBA{A: 255})
	}, RunnerOptions{Renderer: renderer, Clock: func() time.Time { return now }})
	defer r.Close()
	r.Attach(&damageWin{size: geom.Size{W: 100, H: 100}, scale: 1})
	for _, tick := range []uint8{1, 2} {
		now = time.Unix(int64(tick), 0)
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
		if got := device.Target().RGBAAt(5, 5); got.R != tick || got.G != 120 {
			t.Fatalf("clock frame %d sampled stale layer at (5,5): %v", tick, got)
		}
	}
	if layers := device.Last().Retained; len(layers) != 1 || layers[0].UpdatedPixels != 30*20 {
		t.Fatalf("clock update did not stay local: %+v", layers)
	}
}

func TestProcessingBadgeTracksPaintClock(t *testing.T) {
	d := NewDriver(func(c *Context) { Badge(c).Status("processing", "Pending") },
		DriverOptions{Width: 120, Height: 40, Animations: true})
	defer d.Runner().Close()
	paintPaths := func() []paint.Op {
		d.Frame()
		var paths []paint.Op
		for _, op := range d.Runner().List().Ops {
			if _, ok := op.(paint.FillPath); ok {
				paths = append(paths, op)
			}
		}
		return paths
	}
	old := paintPaths()
	d.Advance(128 * time.Millisecond)
	next := paintPaths()
	if len(old) < 2 || len(old) != len(next) ||
		slices.EqualFunc(old, next, func(a, b paint.Op) bool { return paintstate.EqualOp(a, b) }) {
		t.Fatal("processing badge did not advance its ripple with the paint clock")
	}
}
