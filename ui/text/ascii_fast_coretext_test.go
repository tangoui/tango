//go:build darwin && !ios && !tango_gotext

package text

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestASCIIFastMatchesGeneral(t *testing.T) {
	needCT(t)
	for _, st := range []Style{
		{Size: 13},
		{Size: 13, Weight: Bold},
		{Size: 13, Italic: true},
		{Size: 13, Mono: true},
		{Size: 13, FontFamily: "SF Pro"},
		{Size: 14, FontFamily: "Inter"},
		{Size: 19, FontFamily: "SF Mono", Mono: true},
	} {
		for _, s := range []string{
			"Row 123",
			"12 ms",
			"hello world",
			"  leading and trailing  ",
			"Button 123456789",
		} {
			opt := Options{MaxWidth: 400}
			Shape(s, st, opt)
			fast := asciiTextLayout(regVersion(), s, st, opt)
			general := shapeRunsUncached(s, []Run{{0, len(s), st}}, opt)
			if fast == nil {
				t.Fatalf("ASCII fast path rejected %q with %+v", s, st)
			}
			sameLayout(t, s, fast, general)
			if math.Abs(float64(fast.Width-general.Width)) > 1e-3 {
				t.Fatalf("%q width = %v, general %v", s, fast.Width, general.Width)
			}
		}
	}
}

func TestASCIIFastPreservesContextualSubstitution(t *testing.T) {
	needCT(t)
	for _, s := range []string{"fi", "fl", "ffi", "->", "!="} {
		st := Style{Size: 13}
		Shape(s, st, Options{NoWrap: true})
		fast := asciiTextLayout(regVersion(), s, st, Options{NoWrap: true})
		if fast != nil {
			general := shapeRunsUncached(s, []Run{{0, len(s), Style{Size: 13}}}, Options{NoWrap: true})
			sameLayout(t, s, fast, general)
		}
	}
}

func TestASCIILearnsFromGeneralResult(t *testing.T) {
	needCT(t)
	st := Style{Size: 23}
	opt := Options{MaxWidth: 400}
	line := "Learning Row 731"
	if got := asciiTextLayout(regVersion(), line, st, opt); got != nil {
		t.Fatal("unseen ASCII line took the fast path")
	}
	want := Shape(line, st, opt)
	got := asciiTextLayout(regVersion(), line, st, opt)
	if got == nil {
		t.Fatal("learned ASCII line did not take the fast path")
	}
	sameLayout(t, line, got, want)

	for _, s := range []string{"1:2", "1/2", "1-2", "3x4", "--", "..."} {
		Shape(s, st, Options{NoWrap: true})
		if got := asciiTextLayout(regVersion(), s, st, Options{NoWrap: true}); got != nil {
			general := shapeRunsUncached(s, []Run{{0, len(s), st}}, Options{NoWrap: true})
			sameLayout(t, s, got, general)
		}
	}
}

func TestASCIIFastRandomMatchesGeneral(t *testing.T) {
	needCT(t)
	rng := rand.New(rand.NewPCG(0x6173636969, 0x74657874))
	const alphabet = " !\"#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`abcdefghijklmnopqrstuvwxyz{|}~"
	styles := []Style{
		{Size: 11}, {Size: 13, Weight: Bold}, {Size: 17, Italic: true},
		{Size: 13, Mono: true}, {Size: 15, FontFamily: "SF Pro"}, {Size: 19, FontFamily: "SF Mono", Mono: true},
		{Size: 14, FontFamily: "Inter"},
	}
	for n := 0; n < 120; n++ {
		length := 1 + rng.IntN(32)
		buf := make([]byte, length)
		for i := range buf {
			buf[i] = alphabet[rng.IntN(len(alphabet))]
		}
		for _, st := range styles {
			Shape(string(buf), st, Options{NoWrap: true})
			fast := asciiTextLayout(regVersion(), string(buf), st, Options{NoWrap: true})
			if fast == nil {
				continue
			}
			general := shapeRunsUncached(string(buf), []Run{{0, length, st}}, Options{NoWrap: true})
			sameLayout(t, string(buf), fast, general)
		}
	}
}

func TestASCIIFastRejectsUnsupportedShape(t *testing.T) {
	needCT(t)
	for _, s := range []string{"hello\nworld", "你好", "a\u0301"} {
		if got := asciiTextLayout(regVersion(), s, Style{Size: 13}, Options{NoWrap: true}); got != nil {
			t.Fatalf("ASCII fast path accepted %q", s)
		}
	}
	if got := asciiTextLayout(regVersion(), "Row 123", Style{Size: 13}, Options{MaxWidth: 20}); got != nil {
		t.Fatal("ASCII fast path accepted a line that does not fit MaxWidth")
	}
	if got := asciiTextLayout(regVersion(), "Row 123", Style{Size: 13}, Options{MaxWidth: 400, Ellipsis: true}); got != nil {
		t.Fatal("ASCII fast path accepted ellipsis")
	}
}

func BenchmarkASCIIFastRows(b *testing.B) {
	if !ctLoaded() {
		b.Skip("CoreText unavailable")
	}
	rows := []string{
		"Row 1024", "Row 2048", "Row 4096", "Row 8192", "Row 16384",
		"12345", "2048 ms", "Row 65536", "N 99 ms",
	}
	st := Style{Size: 13}
	for _, row := range rows {
		Shape(row, st, Options{NoWrap: true})
		if asciiTextLayout(regVersion(), row, st, Options{NoWrap: true}) == nil {
			b.Fatalf("ASCII fast path rejected %q", row)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		asciiTextLayout(regVersion(), rows[i%len(rows)], st, Options{NoWrap: true})
	}
}
