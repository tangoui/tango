package paint

import (
	"image/color"
	"math"
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func TestEqualPaintOpPathGeometry(t *testing.T) {
	record := func(x float32) Op {
		var list List
		list.Path(NewPath().MoveTo(1, 1).LineTo(x, 3).Close(), color.NRGBA{A: 255})
		return list.Ops[0]
	}
	if !equalOp(record(2), record(2)) {
		t.Fatal("independent paths with equal geometry differ")
	}
	if equalOp(record(2), record(4)) {
		t.Fatal("changed path point compares equal")
	}
}

func TestEqualPaintOpFloatBits(t *testing.T) {
	for _, test := range []struct {
		name string
		a, b uint32
		want bool
	}{
		{"signed zero", 0, 0x80000000, false},
		{"same NaN", 0x7f800001, 0x7f800001, true},
		{"quiet NaN", 0x7f800001, 0x7fc00001, false},
		{"distinct NaN", 0x7fc00001, 0x7fc00002, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			makeOp := func(bits uint32) Op {
				return Text{Glyphs: []Glyph{{X: math.Float32frombits(bits)}}}
			}
			if got := equalOp(makeOp(test.a), makeOp(test.b)); got != test.want {
				t.Errorf("text command float equality = %v, want %v", got, test.want)
			}
			makeOp = func(bits uint32) Op {
				return FillRect{Rect: geom.Rect{X: math.Float32frombits(bits)}}
			}
			if got := equalOp(makeOp(test.a), makeOp(test.b)); got != test.want {
				t.Errorf("fill command float equality = %v, want %v", got, test.want)
			}
		})
	}
}

func TestEqualPaintOpGeometryAllocations(t *testing.T) {
	makePath := func() *Path {
		path := NewPath().MoveTo(1, 2)
		for i := range 512 {
			x := float32(i)
			path.CubeTo(x, 1, x+1, 2, x+2, 3)
		}
		return path
	}
	makeText := func() Text {
		glyphs := make([]Glyph, 512)
		for i := range glyphs {
			glyphs[i] = Glyph{ID: uint32(i), Size: 14, X: float32(i) * 8, Y: 1, Skew: .2}
		}
		return Text{Glyphs: glyphs, Shadows: []TextShadow{{X: 1, Y: 2, Blur: 3}}}
	}
	for _, tc := range []struct {
		name string
		a, b Op
	}{
		{"path", FillPath{Path: makePath()}, FillPath{Path: makePath()}},
		{"gradient path", Gradient{Path: makePath()}, Gradient{Path: makePath()}},
		{"text", makeText(), makeText()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if allocs := testing.AllocsPerRun(20, func() {
				if !equalOp(tc.a, tc.b) {
					t.Fatal("independently recorded equal ops differ")
				}
			}); allocs > 2 {
				t.Fatalf("comparing 512 segments or glyphs allocated %.0f times, want at most 2", allocs)
			}
		})
	}
}
