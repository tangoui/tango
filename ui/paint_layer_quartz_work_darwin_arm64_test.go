//go:build darwin && !ios && arm64

package ui

import (
	"bytes"
	"reflect"
	"runtime"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/tangoui/tango/internal/render/quartz"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/paint"
)

func TestQuartzUnchangedFrameRetainsNativePlan(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lib, err := purego.Dlopen("/System/Library/Frameworks/QuartzCore.framework/QuartzCore", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(lib)
	root := objc.ID(objc.GetClass("CALayer")).Send(objc.RegisterName("new"))
	defer root.Send(objc.RegisterName("release"))
	renderer, _, err := quartz.NewPresenter(uintptr(root))
	if err != nil {
		t.Fatal(err)
	}
	value := NewSignal("before")
	r := NewRunner(func(c *Context) { Text(c, value.Get(c)) }, RunnerOptions{Renderer: renderer, NoAnimations: true})
	defer r.Close()
	size := geom.Size{W: 200, H: 100}
	r.Attach(&damageWin{size: size, scale: 1})
	frame := func() []byte {
		t.Helper()
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
		cpu := paint.NewCPU()
		if err := cpu.Render(r.List(), size, 1); err != nil {
			t.Fatal(err)
		}
		return cpu.Image().Pix
	}
	native := reflect.ValueOf(renderer).Elem()
	serial := native.FieldByName("scene").Elem().FieldByName("serial")
	before := frame()
	old := serial.Uint()
	if !bytes.Equal(before, frame()) || serial.Uint() != old {
		t.Fatalf("unchanged frame planned again: %d -> %d", old, serial.Uint())
	}
	value.Set("after")
	if bytes.Equal(before, frame()) || serial.Uint() == old {
		t.Fatal("changed frame was incorrectly retained")
	}
}

func TestQuartzScrollLayerSkipsSmallDeviceViewport(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lib, err := purego.Dlopen("/System/Library/Frameworks/QuartzCore.framework/QuartzCore", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(lib)
	root := objc.ID(objc.GetClass("CALayer")).Send(objc.RegisterName("new"))
	defer root.Send(objc.RegisterName("release"))
	renderer, _, err := quartz.NewPresenter(uintptr(root))
	if err != nil {
		t.Fatal(err)
	}
	defer renderer.(interface{ Close() error }).Close()
	r := layerWorkRunner(t, 100_000, renderer)
	defer r.Close()

	if r.List() != &r.list {
		t.Fatal("small viewport published a retained quartz layer")
	}
	// The 120x120 logical viewport reaches the measured threshold at 4x.
	r.win.(*damageWin).scale = 4
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	if r.List() == &r.list {
		t.Fatal("viewport at the device-pixel threshold did not retain its layer")
	}
}

func TestQuartzScrollLayerWorkIsIndependentOfContent(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	t.Setenv("TANGO_PAINT_SHADOW", "0")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lib, err := purego.Dlopen("/System/Library/Frameworks/QuartzCore.framework/QuartzCore", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(lib)
	var expected [32]int64
	for index, height := range []int{10000, 100000, 1000000} {
		root := objc.ID(objc.GetClass("CALayer")).Send(objc.RegisterName("new"))
		renderer, _, err := quartz.NewPresenter(uintptr(root))
		if err != nil {
			t.Fatal(err)
		}
		r := layerWorkRunnerSized(t, height, 480, renderer)
		if r.List() == &r.list {
			t.Fatal("workload must publish a quartz container")
		}
		total := int64(0)
		for frame := range expected {
			r.HandleEvent(input.Scroll{Pos: geom.Pt(60, 60), DY: 40})
			if err := r.Frame(); err != nil {
				t.Fatal(err)
			}
			value := reflect.ValueOf(renderer).Elem()
			got := value.FieldByName("layerWrites").Int()
			if got == 0 {
				t.Fatal("no CALayer property writes on scroll frame")
			}
			if index == 0 {
				expected[frame] = got
			}
			if got != expected[frame] {
				nodes := value.FieldByName("nodes")
				for i := 0; i < nodes.Len(); i++ {
					n := nodes.Index(i).Elem()
					t.Logf("node %d kind=%d frame=%v parent=%q", i, n.FieldByName("kind").Uint(), n.FieldByName("frame"), n.FieldByName("parent").String())
				}
				t.Fatalf("height %d frame %d writes=%d want %d", height, frame, got, expected[frame])
			}
			total += got
		}
		t.Logf("height=%d CALayer properties=%d frame0=%d", height, total, expected[0])
		r.Close()
		root.Send(objc.RegisterName("release"))
	}
}

// Recorded per-frame update setters at 2f291bb1, including its two
// redundant root geometry setters. The wheel trace repeats every 16 frames.
func TestQuartzStickyScrollKeepsBaselineWork(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	t.Setenv("TANGO_PAINT_SHADOW", "0")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lib, err := purego.Dlopen("/System/Library/Frameworks/QuartzCore.framework/QuartzCore", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(lib)
	root := objc.ID(objc.GetClass("CALayer")).Send(objc.RegisterName("new"))
	defer root.Send(objc.RegisterName("release"))
	renderer, _, err := quartz.NewPresenter(uintptr(root))
	if err != nil {
		t.Fatal(err)
	}
	r, pos, _ := makeStickyScrollRunner(t, true)
	r.renderer = renderer
	r.dmg.started = false
	if err := r.Frame(); err != nil {
		t.Fatal(err)
	}
	scroll := func(i int) {
		dy := float32(120)
		if i%16 >= 8 {
			dy = -dy
		}
		r.HandleEvent(input.Scroll{Pos: pos, DY: dy})
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 16 {
		scroll(i)
	}
	scroll(0)
	scroll(8)
	baseline := [16]int64{50, 32, 38, 35, 37, 31, 35, 32, 35, 32, 37, 37, 35, 35, 32, 38}
	for i := range 64 {
		scroll(i)
		if r.List() != &r.list {
			t.Fatal("published redundant nested scroll layers")
		}
		got := reflect.ValueOf(renderer).Elem().FieldByName("layerWrites").Int()
		if got > baseline[i%16] {
			t.Fatalf("frame %d setters=%d exceed baseline %d", i, got, baseline[i%16])
		}
	}
}
