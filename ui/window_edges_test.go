package ui

import (
	"image"
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
)

// edgeWindow is a headless frameless window: a WindowFrame whose page
// resizes it from its edges (WindowResizer).
type edgeWindow struct {
	info    WindowFrameInfo
	resizes []string
	moves   int
	cursor  input.Cursor
}

func (w *edgeWindow) Size() geom.Size               { return geom.Size{W: 400, H: 300} }
func (w *edgeWindow) Scale() float32                { return 1 }
func (w *edgeWindow) Invalidate()                   {}
func (w *edgeWindow) InvalidateAt(time.Time)        {}
func (w *edgeWindow) SetCursor(c input.Cursor)      { w.cursor = c }
func (w *edgeWindow) ReadClipboard() string         { return "" }
func (w *edgeWindow) WriteClipboard(string)         {}
func (w *edgeWindow) SetTextInput(bool, geom.Rect)  {}
func (w *edgeWindow) Present(*image.RGBA) error     { return nil }
func (w *edgeWindow) FrameInfo() WindowFrameInfo    { return w.info }
func (w *edgeWindow) SetWindowState(s WindowState)  { w.info.State = s }
func (w *edgeWindow) CloseWindow()                  {}
func (w *edgeWindow) StartWindowMove()              { w.moves++ }
func (w *edgeWindow) StartWindowResize(edge string) { w.resizes = append(w.resizes, edge) }

// frameOnly is a WindowFrame that cannot resize from the page.
type frameOnly struct{ edgeWindow }

func (frameOnly) StartWindowResize() {} // not WindowResizer's method

// edgePage fills the window with a button under a self-drawn title bar.
func edgePage(clicks *int) func(c *Context) {
	return func(c *Context) {
		Column(c, func() {
			TitleBar(c).Title("App")
			if Button(c, "fill").Layout(layout.Fill(), layout.Stretch()).Clicked() {
				*clicks++
			}
		}, layout.Fill())
	}
}

type edgeRunner struct {
	t *testing.T
	r *Runner
}

func newEdgeRunner(t *testing.T, w Window, page func(c *Context)) edgeRunner {
	t.Helper()
	r := NewRunner(page, RunnerOptions{})
	r.Attach(w)
	e := edgeRunner{t, r}
	e.frame()
	return e
}

func (e edgeRunner) frame() {
	e.t.Helper()
	if err := e.r.Frame(); err != nil {
		e.t.Fatal(err)
	}
}

func (e edgeRunner) send(kind input.PointerKind, x, y float32) {
	e.t.Helper()
	e.r.HandleEvent(input.Pointer{Kind: kind, Pos: geom.Pt(x, y)})
	e.frame()
}

func (e edgeRunner) click(x, y float32) {
	e.t.Helper()
	e.send(input.Move, x, y)
	e.send(input.Press, x, y)
	e.send(input.Release, x, y)
}

func TestFramelessEdgesResizeWindow(t *testing.T) {
	w := &edgeWindow{info: WindowFrameInfo{ResizeEdges: true}}
	clicks := 0
	e := newEdgeRunner(t, w, edgePage(&clicks))

	for _, tc := range []struct {
		x, y   float32
		edge   string
		cursor input.Cursor
	}{
		{0, 150, "w", input.CursorResizeEW},
		{399, 150, "e", input.CursorResizeEW},
		{200, 1, "n", input.CursorResizeNS}, // above the title bar's drag area
		{200, 296, "s", input.CursorResizeNS},
		{1, 1, "nw", input.CursorResizeNWSE},
		{398, 298, "se", input.CursorResizeNWSE},
		{398, 2, "ne", input.CursorResizeNESW},
		{2, 297, "sw", input.CursorResizeNESW},
	} {
		w.resizes = nil
		e.send(input.Move, tc.x, tc.y)
		if w.cursor != tc.cursor {
			t.Errorf("(%v,%v): cursor %v, want %v", tc.x, tc.y, w.cursor, tc.cursor)
		}
		e.send(input.Press, tc.x, tc.y)
		e.send(input.Release, tc.x, tc.y)
		if !slices.Equal(w.resizes, []string{tc.edge}) {
			t.Errorf("(%v,%v): resizes %v, want %s", tc.x, tc.y, w.resizes, tc.edge)
		}
	}
	if clicks != 0 || w.moves != 0 {
		t.Fatalf("an edge press reached the page: %d clicks, %d moves", clicks, w.moves)
	}

	// Inside the band the page keeps its presses and cursors.
	w.resizes = nil
	e.click(200, 150)
	if clicks != 1 || len(w.resizes) != 0 || w.cursor == input.CursorResizeEW {
		t.Fatalf("inner press: %d clicks, resizes %v, cursor %v", clicks, w.resizes, w.cursor)
	}
	e.click(200, 20)
	if w.moves != 1 || len(w.resizes) != 0 {
		t.Fatalf("title bar press: %d moves, resizes %v", w.moves, w.resizes)
	}

	// The host's drag areas leave the band to the edges.
	regions := e.r.DragRegions()
	inside := func(p geom.Point) bool {
		return slices.ContainsFunc(regions, func(r geom.Rect) bool { return r.Contains(p) })
	}
	if !inside(geom.Pt(200, 20)) || inside(geom.Pt(200, 1)) || inside(geom.Pt(1, 20)) || inside(geom.Pt(398, 20)) {
		t.Fatalf("drag regions %v", regions)
	}
}

func TestFramelessEdgesOnlyWhenTheWindowCanResize(t *testing.T) {
	for _, tc := range []struct {
		name string
		w    Window
	}{
		{"maximized", &edgeWindow{info: WindowFrameInfo{ResizeEdges: true, State: WindowMaximized}}},
		{"full screen", &edgeWindow{info: WindowFrameInfo{ResizeEdges: true, State: WindowFullscreen}}},
		{"native edges", &edgeWindow{}},
		{"no resizer", &frameOnly{edgeWindow{info: WindowFrameInfo{ResizeEdges: true}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clicks := 0
			e := newEdgeRunner(t, tc.w, edgePage(&clicks))
			e.click(0, 150)
			var w *edgeWindow
			switch v := tc.w.(type) {
			case *edgeWindow:
				w = v
			case *frameOnly:
				w = &v.edgeWindow
			}
			if clicks != 1 || len(w.resizes) != 0 || w.cursor == input.CursorResizeEW {
				t.Fatalf("%d clicks, resizes %v, cursor %v", clicks, w.resizes, w.cursor)
			}
		})
	}
}

// A drag that started inside the window keeps its cursor and owner when it
// crosses the edge band.
func TestFramelessEdgesLeaveDragsAlone(t *testing.T) {
	w := &edgeWindow{info: WindowFrameInfo{ResizeEdges: true}}
	clicks := 0
	e := newEdgeRunner(t, w, edgePage(&clicks))
	e.send(input.Move, 200, 150)
	e.send(input.Press, 200, 150)
	e.send(input.Move, 1, 150)
	if w.cursor == input.CursorResizeEW {
		t.Fatal("edge cursor while a press is held")
	}
	e.send(input.Release, 1, 150)
	if len(w.resizes) != 0 {
		t.Fatalf("resizes %v", w.resizes)
	}
}
