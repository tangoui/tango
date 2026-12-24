package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon/lucide"
)

func TestMeasureKeyEqualKeepsClean(t *testing.T)            { testMeasureKey(t, 1, 1, false) }
func TestMeasureKeyChangeMarksDirty(t *testing.T)           { testMeasureKey(t, 1, 2, true) }
func TestMeasureWithoutKeyMarksDirtyOnRebuild(t *testing.T) { testMeasureKey(t, nil, nil, true) }

func testMeasureKey(t *testing.T, oldKey, newKey any, wantDirty bool) {
	t.Helper()
	key := oldKey
	var n *node
	d := NewDriver(func(c *Context) {
		n = Div(c).n
		n.measureKey = key
		n.ln.Measure = func(_, _ float32) geom.Size { return geom.Size{W: 17, H: 11} }
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	key = newKey
	r.build()
	r.c.linkTouched()
	if dirty, _ := n.ln.Dirty(); dirty != wantDirty {
		t.Fatalf("measure dirty=%v, want %v for keys %v and %v", dirty, wantDirty, oldKey, newKey)
	}
}

func TestMeasureSignalDependency(t *testing.T) {
	s := NewSignal(float32(12))
	show := NewSignal(true)
	var leaf, peer *node
	builds := 0
	d := NewDriver(func(c *Context) {
		builds++
		if show.Get(c) {
			leaf = Div(c).n
			leaf.ln.Measure = func(_, _ float32) geom.Size { return geom.Size{W: 20, H: s.Get(c)} }
		}
		peer = Div(c).n
		peer.ln.Measure = func(_, _ float32) geom.Size { return geom.Size{W: 20, H: 10} }
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	if got := r.c.graph.ObserverCount(); got != 2 {
		t.Errorf("observers = %d, want construction and measurement", got)
	}
	done := make(chan struct{})
	go func() {
		s.Set(28)
		close(done)
	}()
	<-done
	r.walkRound()
	if self, _ := leaf.ln.Dirty(); !self {
		t.Error("background write did not dirty measuring leaf")
	}
	if self, _ := peer.ln.Dirty(); self {
		t.Error("unrelated measuring peer marked dirty")
	}
	d.Frame()
	if builds != 1 || leaf.ln.Rect.H != 28 {
		t.Errorf("builds=%d height=%v, want 1 and 28", builds, leaf.ln.Rect.H)
	}
	for _, n := range []*node{leaf, peer} {
		if rect, ok := r.c.RectOf(n.id); !ok || rect != n.ln.Rect {
			t.Errorf("painted rectangle %v, present %v, want solved rectangle %v", rect, ok, n.ln.Rect)
		}
	}
	show.Set(false)
	d.Frame()
	if got := r.c.graph.ObserverCount(); got != 1 {
		t.Errorf("unmounted leaf still has an observer, observers=%d", got)
	}
	s.Set(31)
	r.walkRound()
	if self, _ := leaf.ln.Dirty(); self {
		t.Error("unmounted leaf was dirtied")
	}
}

func TestWrapMeasureDoesNotStack(t *testing.T) {
	var n *node
	calls := 0
	s := NewSignal(float32(18))
	d := NewDriver(func(c *Context) {
		n = Div(c).n
		n.ln.Measure = func(_, _ float32) geom.Size {
			calls++
			return geom.Size{W: s.Get(c)}
		}
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	for range 10 {
		wrapMeasure(n)
	}
	calls = 0
	if measured := n.ln.Measure(100, 100); calls != 1 || measured.W != 18 {
		t.Fatalf("wrapped measure returned %v in %d invocations", measured, calls)
	}
	if !n.measureWrapped || r.c.graph.ObserverCount() != 2 {
		t.Fatal("root measure wrapper did not retain one layout dependency observer")
	}
}

func TestWidgetMeasureKeys(t *testing.T) {
	value := NewSignal("value")
	for _, tc := range []struct {
		name   string
		widget func(*Context) *node
	}{
		{"text", func(c *Context) *node { return Text(c, "some wrapping text").Lines(2).n }},
		{"title", func(c *Context) *node { return Title(c, "heading", 3).n }},
		{"link", func(c *Context) *node { return Link(c, "a link").n }},
		{"rich text", func(c *Context) *node { return RichText(c, Span{Text: "heading", Bold: true}).n }},
		{"icon", func(c *Context) *node { return Icon(c, lucide.Plus).Size(17).n }},
		{"button", func(c *Context) *node { return Button(c, "Open").Icon(lucide.Plus).n }},
		{"input", func(c *Context) *node { return Input(c, value).ed }},
		{"badge", func(c *Context) *node { return Badge(c).Count(42).n }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var n *node
			d := NewDriver(func(c *Context) { n = tc.widget(c) }, DriverOptions{})
			r := d.Runner()
			t.Cleanup(r.Close)
			d.Frame()
			first, key := n, n.measureKey
			if key == nil {
				t.Fatal("measuring widget has no key")
			}
			widths := []float32{7, 25, 100, geom.Inf}
			want := make([]geom.Size, len(widths))
			for i, width := range widths {
				want[i] = n.ln.MeasureContent(width, 33)
			}
			r.build()
			r.c.linkTouched()
			if n != first || n.measureKey != key {
				t.Fatalf("equal rebuild changed node or key: reused=%v old=%v new=%v", n == first, key, n.measureKey)
			}
			for i, width := range widths {
				if got := n.ln.MeasureContent(width, 33); got != want[i] {
					t.Errorf("width %v: equal keys gave %v and %v", width, want[i], got)
				}
			}
		})
	}
}
