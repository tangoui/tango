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
