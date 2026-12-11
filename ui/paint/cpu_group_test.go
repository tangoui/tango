package paint

import (
	"image/color"
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func opacityScene() *List {
	l := &List{Background: color.NRGBA{R: 33, G: 113, B: 90, A: 175}}
	l.Clip(geom.R(4, 6, 98, 90), geom.Rad(14))
	l.Opacity(0.65)
	l.Fill(geom.R(5, 8, 29, 21), geom.Rad(4), color.NRGBA{G: 180, A: 255})
	l.Clip(geom.R(8, 9, 53, 39), geom.Rad(8))
	l.Transform(geom.Translate(19, 10).Mul(geom.Rotate(0.21)).Mul(geom.Scale(1.5, 1.5)))
	l.Opacity(0.42)
	l.Fill(geom.R(0.25, 3.125, 42, 23), geom.Rad(7), color.NRGBA{R: 210, A: 191})
	l.Path(NewPath().MoveTo(-6, -2).LineTo(39, 7).LineTo(1, 19).Close(), color.NRGBA{B: 255, A: 243})
	l.Pop()
	l.Pop()
	l.Pop()
	l.Shadows(geom.R(20, 22, 25, 14), geom.Rad(6), []Shadow{{X: 5, Y: 4, Blur: 8, Spread: 3, Color: color.NRGBA{R: 225, A: 205}}})
	l.Pop()
	l.Pop()
	return l
}

func TestCPUOpacityGroupMatchesParentClip(t *testing.T) {
	const scale = 1.25
	size := geom.Size{W: 160, H: 132}
	l := opacityScene()
	ref := NewCPU()
	if err := ref.Render(&List{Background: l.Background}, size, scale); err != nil {
		t.Fatal(err)
	}
	for _, op := range l.Ops {
		if o, ok := op.(PushOpacity); ok {
			ref.pushGroup(ref.clip, o.Alpha, ref.cmask, ref.cmaskAt)
			continue
		}
		ref.exec(op)
	}
	r := NewCPU()
	for i := 0; i < 3; i++ {
		if err := r.Render(l, size, scale); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(r.Image().Pix, ref.Image().Pix) {
			t.Fatalf("frame %d differs from compositing parent-sized groups", i)
		}
	}
}

func smallOpacityGroups() *List {
	l := &List{}
	for i := range 24 {
		l.Opacity(0.5)
		l.Fill(geom.R(float32(i*40), 165, 32, 18), geom.Radii{}, color.NRGBA{G: 200, A: 255})
		l.Pop()
	}
	return l
}

func TestCPUSmallOpacityGroupsReuseStorage(t *testing.T) {
	l := smallOpacityGroups()
	r := NewCPU()
	size := geom.Size{W: 1000, H: 600}
	if err := r.Render(l, size, 1); err != nil {
		t.Fatal(err)
	}
	if n := testing.AllocsPerRun(5, func() { _ = r.Render(l, size, 1) }); n > 2 {
		t.Fatalf("steady-state allocations = %g, want at most 2", n)
	}
}

func BenchmarkCPUOpacityGroups(b *testing.B) {
	l := smallOpacityGroups()
	r := NewCPU()
	size := geom.Size{W: 1000, H: 600}
	if err := r.Render(l, size, 1); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = r.Render(l, size, 1)
	}
}
