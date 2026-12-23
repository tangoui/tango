package ui

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"image"
	"image/color"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"github.com/tangoui/tango/ui/internal/paintstate"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
)

func TestScrollLayerPureScrollDoesNotDirtyRows(t *testing.T) {
	var box *ScrollBox
	paints := 0
	d := NewDriver(func(c *Context) {
		box = Scroll(c, func() {
			for range 100 {
				row := Column(c, nil, layout.H(20), layout.Shrink(0))
				row.n.paint = func(l *paint.List, r geom.Rect) {
					// Measure callbacks in the frame's recorded list.
					if c.painting == row.n {
						paints++
					}
					l.Fill(r, geom.Radii{}, color.NRGBA{G: 155, A: 255})
				}
				row.n.translationInvariantPaint = true
				row.n.paintKey = true
			}
		}, layout.H(80))
		box.Bg(color.NRGBA{A: 255})
	}, DriverOptions{Width: 120, Height: 100})
	defer d.Runner().Close()
	d.Frame()
	paints = 0
	box.ScrollTo(0, 37)
	d.Frame()
	layers := d.Runner().layers()
	if len(layers) != 1 || len(layers[0].Exposed) != 1 || layers[0].Exposed[0].H != 37 {
		t.Fatalf("expected one 37 px exposed strip, got %+v", layers)
	}
	if paints != 2 {
		t.Fatalf("called %d painters, want 2 entering rows", paints)
	}
}

func TestScrollLayerEligibilityPreservesPreflightPixels(t *testing.T) {
	for _, name := range []string{"absolute", "translucent-backdrop", "rounded-clip", "blur", "transform", "shift"} {
		t.Run(name, func(t *testing.T) {
			run := func(disabled bool) (*image.RGBA, int) {
				var box *ScrollBox
				d := NewDriver(func(c *Context) {
					body := func() {
						box = Scroll(c, func() {
							Custom(c, nil, func(l *paint.List, r geom.Rect) {
								switch name {
								case "absolute":
									col := color.NRGBA{R: 230, A: 255}
									if r.Y < 0 {
										col = color.NRGBA{B: 220, A: 255}
									}
									l.Fill(r, geom.Radii{}, col)
								case "translucent-backdrop":
									for range 16 {
										l.Fill(r, geom.Radii{}, color.NRGBA{A: 1})
									}
								case "blur":
									l.BackdropBlur(r, geom.Radii{}, 2)
								default:
									l.Fill(r, geom.Radii{}, color.NRGBA{R: 255, A: 255})
									l.Fill(r, geom.Radii{}, color.NRGBA{B: 255, A: 255})
								}
							}, layout.H(60), layout.W(96), layout.Shrink(0))
							Gap(c, 300)
						}, layout.H(80), layout.W(96))
						if name == "translucent-backdrop" {
							box.Bg(color.NRGBA{R: 250, A: 100})
						} else {
							box.Bg(color.NRGBA{R: 127, G: 127, B: 127, A: 255})
						}
						if name == "rounded-clip" {
							box.Radius(11)
						}
						if name == "shift" {
							box.ScrollShift(geom.R(0, 0, 96, 80), geom.Pt(0, -7))
						}
					}
					if name == "transform" {
						Column(c, body).Transform(geom.Translate(1, 0))
					} else {
						body()
					}
				}, DriverOptions{Width: 120, Height: 100})
				defer d.Runner().Close()
				d.Runner().noScrollLayers = disabled
				d.Frame()
				box.ScrollTo(0, 7)
				return d.Frame(), len(d.Runner().layers())
			}
			got, layers := run(false)
			want, _ := run(true)
			expected := 0
			if name == "rounded-clip" {
				expected = 1
			}
			if name == "absolute" {
				expected = 1
				if col := got.RGBAAt(20, 20); col.B != 220 {
					t.Errorf("position-related painter left old pixels: %v", col)
				}
			}
			if layers != expected || !bytes.Equal(got.Pix, want.Pix) {
				t.Fatalf("layers=%d, want %d; pixel equality=%v", layers, expected, bytes.Equal(got.Pix, want.Pix))
			}
		})
	}
}

type flattenedTestLayerRenderer struct {
	cpu  *paint.CPU
	list paint.List
}

func (r *flattenedTestLayerRenderer) SupportsLayers() bool { return true }

func (r *flattenedTestLayerRenderer) Render(l *paint.List, size geom.Size, scale float32) error {
	paint.FlattenLayers(&r.list, l, nil)
	return r.cpu.Render(&r.list, size, scale)
}

func TestScrollLayerFlattenMatchesLegacy(t *testing.T) {
	render := func(disabled bool) (*image.RGBA, []scrollLayerInfo) {
		var outer, inner *ScrollBox
		renderer := &flattenedTestLayerRenderer{cpu: paint.NewCPU()}
		r := NewRunner(func(c *Context) {
			outer = Scroll(c, func() {
				Gap(c, 27)
				inner = Scroll(c, func() {
					for i := range 28 {
						Column(c, nil, layout.H(12), layout.Shrink(0)).Bg(color.NRGBA{B: uint8(i * 9), A: 180})
					}
				}, layout.H(55))
				inner.Bg(color.NRGBA{R: 20, G: 20, B: 20, A: 255})
				Gap(c, 200)
			}, layout.H(85))
			outer.Bg(color.NRGBA{R: 127, G: 127, B: 127, A: 255})
		}, RunnerOptions{Renderer: renderer, NoAnimations: true})
		defer r.Close()
		r.noScrollLayers = disabled
		r.Attach(&damageWin{size: geom.Size{W: 100, H: 110}, scale: 1})
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
		inner.ScrollTo(0, 78)
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
		outer.ScrollTo(0, 23)
		inner.ScrollTo(0, 37)
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
		return renderer.cpu.Image(), r.layers()
	}
	got, layers := render(false)
	want, _ := render(true)
	if len(layers) != 2 || !bytes.Equal(got.Pix, want.Pix) {
		t.Fatalf("layers=%d, want 2; flattened pixels match=%v", len(layers), bytes.Equal(got.Pix, want.Pix))
	}
}

// All callbacks registered through the visible-rectangle field stay
// position-dependent, since both their output and side effects may use it.
func TestScrollLayerScanViewportPainters(t *testing.T) {
	packages, err := parser.ParseDir(token.NewFileSet(), ".", func(f fs.FileInfo) bool {
		return !strings.HasSuffix(f.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	var sites []string
	for filename, file := range packages["ui"].Files {
		ast.Inspect(file, func(node ast.Node) bool {
			switch expr := node.(type) {
			case *ast.AssignStmt:
				for _, lhs := range expr.Lhs {
					if sel, ok := lhs.(*ast.SelectorExpr); ok && sel.Sel.Name == "paintClipped" {
						sites = append(sites, filename)
					}
				}
			case *ast.KeyValueExpr:
				if key, ok := expr.Key.(*ast.Ident); ok && key.Name == "paintClipped" {
					sites = append(sites, filename)
				}
			}
			return true
		})
	}
	slices.Sort(sites)
	if !slices.Equal(sites, []string{"viewer_text.go"}) {
		t.Fatalf("viewport-dependent built-in callbacks need an audit: %v", sites)
	}
}

func TestScrollLayerBoxPainterTranslation(t *testing.T) {
	box := Box{n: &node{radii: geom.Rad(5)}, bg: color.NRGBA{R: 150, A: 255},
		border: color.NRGBA{G: 110, A: 255}, bw: 2, dashed: true,
		shadows: []paint.Shadow{{X: 1, Y: 2, Blur: 3, Color: color.NRGBA{A: 170}}},
	}
	if !appendOnlyPainter(box.paintBox, boxPaintCode) {
		t.Fatal("audited box painter is missing from the registration")
	}
	r := geom.R(14.25, 15.25, 42, 27)
	for _, k := range []geom.Point{geom.Pt(0, -37), geom.Pt(8, 45), geom.Pt(-123, 0)} {
		original, moved := paint.List{RoundShapeBounds: true}, paint.List{RoundShapeBounds: true}
		box.paintBox(&original, r)
		box.paintBox(&moved, r.Offset(k.X, k.Y))
		if len(original.Ops) != len(moved.Ops) {
			t.Fatalf("offset %v changed command count", k)
		}
		for i, op := range original.Ops {
			if !paintstate.EqualOp(paintstate.TranslateOp(op, k.X, k.Y), moved.Ops[i]) {
				t.Fatalf("offset %v changed command %d (%T)", k, i, op)
			}
		}
	}
}

func TestScrollLayerAppendAndRTLMatchLegacy(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		run := func(disabled bool) (*image.RGBA, []scrollLayerInfo) {
			rows := NewSignal(10)
			var box *ScrollBox
			r := NewRunner(func(c *Context) {
				body := func() {
					for row := range rows.Get(c) {
						Div(c, layout.Size(20, 20), layout.Shrink(0)).
							Bg(color.NRGBA{G: uint8(15 * row), B: 155, A: 150})
					}
				}
				if rtl {
					ConfigProvider(c).Direction(RTL).Body(func() {
						box = ScrollH(c, body, layout.Size(80, 40))
						box.Bg(color.NRGBA{A: 255})
					})
				} else {
					box = Scroll(c, body, layout.Size(40, 80))
					box.Bg(color.NRGBA{A: 255})
				}
			}, RunnerOptions{NoAnimations: true, Renderer: &flattenedTestLayerRenderer{cpu: paint.NewCPU()}})
			defer r.Close()
			r.noScrollLayers = disabled
			r.Attach(&damageWin{size: geom.Size{W: 100, H: 110}, scale: 1})
			if err := r.Frame(); err != nil {
				t.Fatal(err)
			}
			if rtl {
				box.ScrollTo(37, 0)
			} else {
				rows.Set(11)
				box.ScrollTo(0, 1000)
			}
			if err := r.Frame(); err != nil {
				t.Fatal(err)
			}
			return r.renderer.(*flattenedTestLayerRenderer).cpu.Image(), r.layers()
		}
		got, active := run(false)
		want, _ := run(true)
		if len(active) != 1 || !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("RTL=%v: layers=%d, want 1; matched legacy=%v", rtl, len(active), bytes.Equal(got.Pix, want.Pix))
		}
	}
}

func TestScrollLayerStickyMatchesLegacy(t *testing.T) {
	run := func(disabled bool) (*image.RGBA, []scrollLayerInfo) {
		r, at, _ := makeStickyScrollRunner(t, true)
		r.noScrollLayers = disabled
		device := &flattenedTestLayerRenderer{cpu: paint.NewCPU()}
		r.renderer = device
		r.HandleEvent(input.Scroll{Pos: at, DY: 120})
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
		return device.cpu.Image(), r.layers()
	}
	got, active := run(false)
	want, _ := run(true)
	if len(active) == 0 || !bytes.Equal(got.Pix, want.Pix) {
		t.Fatalf("layers=%d; TableSticky matched legacy=%v", len(active), bytes.Equal(got.Pix, want.Pix))
	}
}

type switchableScrollLayerRenderer struct {
	flattenedTestLayerRenderer
	enabled bool
}

func (r *switchableScrollLayerRenderer) SupportsLayers() bool { return r.enabled }

func TestScrollLayerSkipsInkWhenNotPublished(t *testing.T) {
	renderer := &switchableScrollLayerRenderer{
		flattenedTestLayerRenderer: flattenedTestLayerRenderer{cpu: paint.NewCPU()},
	}
	r := layerWorkRunner(t, 400, renderer)
	t.Cleanup(r.Close)
	layers := r.layers()
	if len(layers) != 1 {
		t.Fatalf("expected an eligible layer, got %d", len(layers))
	}
	id := layers[0].ID
	if got := len(r.scrollPaint.previous[id].ink); got != 0 {
		t.Errorf("unpublished layer hashed %d nodes", got)
	}
	renderer.enabled = true
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	layers = r.layers()
	if len(layers) != 1 || len(layers[0].Damage) == 0 {
		t.Fatal("first published frame requires full layer damage")
	}
	view := layers[0].Viewport.Offset(-layers[0].Offset.X, -layers[0].Offset.Y)
	if got := layers[0].Damage[0]; got != view {
		t.Fatalf("first published frame damaged %+v, want %+v", got, view)
	}
}

func TestScrollLayerUsesFlatOutputWhileWindowRebases(t *testing.T) {
	renderer := &flattenedTestLayerRenderer{cpu: paint.NewCPU()}
	r := layerWorkRunner(t, 400, renderer)
	t.Cleanup(r.Close)
	layers := r.layers()
	if len(layers) != 1 || !r.scrollPaint.previous[layers[0].ID].output {
		t.Fatal("stationary window did not publish its layer")
	}
	id := layers[0].ID
	scroll := r.c.prevScroll[0].s
	scroll.base.Y = 40
	scroll.off.Y = 40
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	if layer := r.scrollPaint.previous[id]; layer.output || len(layer.ink) != 0 {
		t.Fatalf("repositioned window published=%v, hashed nodes=%d", layer.output, len(layer.ink))
	}
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	if layer := r.scrollPaint.previous[id]; !layer.output || len(layer.Damage) == 0 {
		t.Fatal("stationary window did not publish a fresh layer")
	}
}

type rebasedTestLayerRenderer struct{ flattenedTestLayerRenderer }

func (*rebasedTestLayerRenderer) SupportsRebasedScrollLayers() bool { return true }

func TestScrollLayerPublishesRebasedWindowForReplanningRenderer(t *testing.T) {
	renderer := &rebasedTestLayerRenderer{flattenedTestLayerRenderer{cpu: paint.NewCPU()}}
	r := layerWorkRunner(t, 400, renderer)
	defer r.Close()
	if len(r.layers()) != 1 {
		t.Fatal("missing scroll layer")
	}
	id := r.layers()[0].ID
	for _, base := range []float64{40, 80, 40, 0} {
		scroll := r.c.prevScroll[0].s
		scroll.base.Y, scroll.off.Y = base, base+5
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
		layer := r.scrollPaint.previous[id]
		if !layer.output || len(layer.Damage) == 0 || layer.Damage[0] != layer.Viewport.Offset(-layer.Offset.X, -layer.Offset.Y) {
			t.Fatalf("rebased window must publish with full local damage: %+v", layer.scrollLayerInfo)
		}
		ref := paint.NewCPU()
		if err := ref.Render(&r.list, r.renderSize, r.renderScale); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(renderer.cpu.Image().Pix, ref.Image().Pix) {
			t.Fatal("rebased window differs from absolute drawing")
		}
	}
}
