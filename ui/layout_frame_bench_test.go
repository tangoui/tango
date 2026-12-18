package ui

import (
	"fmt"
	"testing"
	"time"
	"unsafe"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/internal/flexbox"
	"github.com/tangoui/tango/ui/layout"
)

type layoutFrameInput struct {
	text, height, insert *Signal[bool]
	measures             *int
}

func layoutFrameBlock(c *Context, inputs layoutFrameInput) {
	sb := Scroll(c, nil, layout.H(2000))
	sb.inline(func() {
		insert := inputs.insert != nil && inputs.insert.Get(c)
		makeRow := func(key int) {
			Key(c, key, func() {
				h := float32(20)
				if key == 0 && inputs.height != nil && inputs.height.Get(c) {
					h++
				}
				row := c.box("layout-frame-row", layout.Row, []layout.Option{layout.H(h)})
				row.inline(func() {
					w := float32(40)
					if key == 0 && inputs.text != nil && inputs.text.Get(c) {
						w++
					}
					leaf := c.add("layout-frame-cell", "")
					leaf.measureKey = w
					leaf.ln.Measure = func(maxW, _ float32) geom.Size {
						*inputs.measures++
						return geom.Size{W: min(w, maxW), H: 16}
					}
				})
			})
		}
		for i := range 100 {
			if insert && i == 50 {
				makeRow(-1)
			}
			makeRow(i)
		}
	})
}

func makeLayoutFrame(t testing.TB, size int) (*Runner, *damageWin, layoutFrameInput) {
	t.Helper()
	var measures int
	inputs := layoutFrameInput{NewSignal(false), NewSignal(false), NewSignal(false), &measures}
	stable := layoutFrameInput{measures: &measures}
	r := NewRunner(func(c *Context) {
		Comp(c, layoutFrameBlock, inputs)
		for range max(0, (size-1)/201-1) {
			Comp(c, layoutFrameBlock, stable)
		}
	}, RunnerOptions{NoAnimations: true, Renderer: nopRenderer{}, Clock: func() time.Time { return time.Unix(1000, 0) }})
	win := &damageWin{size: geom.Size{W: 640, H: 480}, scale: 1}
	r.Attach(win)
	t.Cleanup(r.Close)
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	return r, win, inputs
}

var layoutFrameCases = []string{"EditText", "EditRowHeight", "InsertRow", "ResizeWidth"}

func changeLayoutFrame(win *damageWin, inputs layoutFrameInput, op string, on bool) {
	switch op {
	case "EditText":
		inputs.text.Set(on)
	case "EditRowHeight":
		inputs.height.Set(on)
	case "InsertRow":
		inputs.insert.Set(on)
	case "ResizeWidth":
		win.size.W = 640
		if on {
			win.size.W++
		}
	}
}

func countLayoutFrame(t testing.TB, r *Runner, inputs layoutFrameInput) [2]int {
	t.Helper()
	*inputs.measures = 0
	stopCounting := flexbox.StartFlexCallCount()
	err := r.Frame()
	flexes := stopCounting()
	if err != nil {
		t.Fatal(err)
	}
	return [2]int{flexes, *inputs.measures}
}

func TestLayoutFrameWorkIsLocal(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	for _, op := range layoutFrameCases[:3] {
		t.Run(op, func(t *testing.T) {
			var want [2]int
			for i, size := range []int{1000, 10000, 100000} {
				r, win, inputs := makeLayoutFrame(t, size)
				changeLayoutFrame(win, inputs, op, true)
				got := countLayoutFrame(t, r, inputs)
				if i == 0 {
					want = got
				}
				t.Logf("size=%d flex=%d measure=%d", size, got[0], got[1])
				if got != want || got[0] == 0 {
					t.Fatalf("size %d gave %v, want %v with actual layout work", size, got, want)
				}
				r.Close()
			}
		})
	}
}

func BenchmarkLayoutFrame(b *testing.B) {
	b.Setenv("TANGO_LAYOUT_SHADOW", "0")
	for _, op := range layoutFrameCases {
		for _, size := range []int{1000, 10000, 100000} {
			b.Run(fmt.Sprintf("%s/%d", op, size), func(b *testing.B) {
				r, win, inputs := makeLayoutFrame(b, size)
				changeLayoutFrame(win, inputs, op, true)
				work := countLayoutFrame(b, r, inputs)
				changeLayoutFrame(win, inputs, op, false)
				if err := r.Frame(); err != nil {
					b.Fatal(err)
				}
				var layoutNS int64
				r.measureLayout = &layoutNS
				on := true
				for b.Loop() {
					changeLayoutFrame(win, inputs, op, on)
					if err := r.Frame(); err != nil {
						b.Fatal(err)
					}
					if op == "InsertRow" {
						b.StopTimer()
						measured := layoutNS
						changeLayoutFrame(win, inputs, op, false)
						if err := r.Frame(); err != nil {
							b.Fatal(err)
						}
						layoutNS = measured
						b.StartTimer()
					} else {
						on = !on
					}
				}
				b.ReportMetric(float64(layoutNS)/float64(b.N), "layout-ns/op")
				b.ReportMetric(float64(work[0]), "flex/op")
				b.ReportMetric(float64(work[1]), "measure/op")
			})
		}
	}
}

func TestLayoutFrameNodeBytes(t *testing.T) {
	t.Logf("node=%d flexbox.Node=%d layoutTouch=%d", unsafe.Sizeof(node{}), unsafe.Sizeof(flexbox.Node{}), unsafe.Sizeof(layoutTouch{}))
}
