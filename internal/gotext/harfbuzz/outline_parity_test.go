//go:build !darwin || ios || tango_gotext

package harfbuzz_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	upfont "github.com/go-text/typesetting/font"
	upstream "github.com/go-text/typesetting/harfbuzz"
	"github.com/tangoui/tango/internal/gotext/font"
	"github.com/tangoui/tango/internal/gotext/harfbuzz"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLongShapingMatchesUpstream(t *testing.T) {
	noto, err := os.ReadFile("../../../site/tools/playground/fonts/NotoSansSC-demo.ttf")
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		name, line string
		data       []byte
	}{
		{"latin", "AV office fi e\u0301 a\u0308 s\u0323\u0307 0123456789. ", goregular.TTF},
		{"cjk", "中文表格样式，字体測試。✓ → © 😀 ", noto},
		{"rtl", "العَرَبِيَّة שָׁלוֹם (123) ", goregular.TTF},
	} {
		t.Run(sample.name, func(t *testing.T) {
			gotFace, err := font.ParseTTF(bytes.NewReader(sample.data))
			if err != nil {
				t.Fatal(err)
			}
			wantFace, err := upfont.ParseTTF(bytes.NewReader(sample.data))
			if err != nil {
				t.Fatal(err)
			}
			runes := []rune(strings.Repeat(sample.line, 384))
			got, want := harfbuzz.NewBuffer(), upstream.NewBuffer()
			got.AddRunes(runes, 0, -1)
			want.AddRunes(runes, 0, -1)
			got.GuessSegmentProperties()
			want.GuessSegmentProperties()
			got.Shape(harfbuzz.NewFont(gotFace), nil)
			want.Shape(upstream.NewFont(wantFace), nil)
			if len(got.Info) != len(want.Info) || len(got.Pos) != len(want.Pos) {
				t.Fatalf("glyph count %d, want %d", len(got.Info), len(want.Info))
			}
			for i, info := range got.Info {
				other := want.Info[i]
				p, q := got.Pos[i], want.Pos[i]
				if info.Glyph != other.Glyph || info.Cluster != other.Cluster || p.XAdvance != q.XAdvance || p.YAdvance != q.YAdvance || p.XOffset != q.XOffset || p.YOffset != q.YOffset {
					t.Fatalf("glyph %d: ID, cluster, advance or offset differs from upstream", i)
				}
			}
		})
	}
}
