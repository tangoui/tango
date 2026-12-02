package tango

import (
	"slices"
	"testing"

	"github.com/tangoui/tango/internal/corehook"
)

// Self-drawn pages (uihost) resize a frameless window from its edges
// through corehook, like the WebView frame shim does through messages.
func TestCanvasEdgeResize(t *testing.T) {
	a, fb := newTestApp(t)
	edges := func(s *Surface) bool { return Await(a, func() bool { return corehook.ResizeEdges(s) }) }
	resize := func(s *Surface, edge string) { a.awaitVoid(func() { corehook.StartWindowResize(s, edge) }) }

	normal, _ := a.NewSurface(SurfaceOptions{Resizable: true})
	if edges(normal) {
		t.Fatal("a window with a system title bar resizes from the page")
	}
	resize(normal, "e")
	if r := fb.Surface(normal.ID()).Resizes(); len(r) != 0 {
		t.Fatalf("resizes %v", r)
	}

	fixed, _ := a.NewSurface(SurfaceOptions{Appearance: Appearance{TitleBar: TitleBarNone}})
	if edges(fixed) {
		t.Fatal("a window that is not resizable resizes from the page")
	}

	// TitleBarHidden is frameless outside macOS (the fake platform keeps
	// no native resize border), so its page resizes the window as well.
	for _, bar := range []TitleBar{TitleBarNone, TitleBarHidden} {
		s, _ := a.NewSurface(SurfaceOptions{Resizable: true, Appearance: Appearance{TitleBar: bar}})
		if !edges(s) {
			t.Fatalf("title bar %v: edges off", bar)
		}
		resize(s, "nw")
		resize(s, "bogus")
		if r := fb.Surface(s.ID()).Resizes(); !slices.Equal(r, []string{"nw"}) {
			t.Fatalf("title bar %v: resizes %v", bar, r)
		}
		_ = s.SetAppearance(Appearance{})
		if edges(s) {
			t.Fatalf("title bar %v: edges stay on with the system title bar back", bar)
		}
		resize(s, "nw")
		if r := fb.Surface(s.ID()).Resizes(); len(r) != 1 {
			t.Fatalf("title bar %v: resize after edges were turned off: %v", bar, r)
		}
	}
}
