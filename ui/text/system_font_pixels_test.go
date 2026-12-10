package text

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"image"
	"image/color"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

var systemFontPixelGolden = flag.String("system-font-pixel-golden", "", "expected system font pixel SHA-256 on this host")
var measureFirstFontPaint = flag.Bool("font-first-paint", false, "measure the first mixed-script render in a fresh process")

// The system font files vary by host, so a matched baseline run supplies
// its own hash. Use the same 96 rows as the DirectWrite reference test.
func TestSystemFontPixels(t *testing.T) {
	if *systemFontPixelGolden == "" && !testing.Verbose() {
		t.Skip("pass -system-font-pixel-golden or use -v to record the host baseline")
	}
	img := fontPixels(t, Shape)
	got := fmt.Sprintf("%x", sha256.Sum256(img.Pix))
	t.Logf("engine=%s pixels_sha256=%s", Engine(), got)
	if want := *systemFontPixelGolden; want != "" && got != want {
		t.Fatalf("pixels differ from host baseline %s", want)
	}
}

func fontPixels(t *testing.T, shape func(string, Style, Options) *Layout) *image.RGBA {
	t.Helper()
	var list paint.List
	y := float32(4)
	for _, family := range fontMemoryFamilies {
		for _, weight := range fontMemoryWeights {
			for _, size := range fontMemorySizes {
				for _, italic := range []bool{false, true} {
					l := shape("GoOffice 中文表格样式 ✓ → © 😀 \U0010FFFF", Style{FontFamily: family.stack, Weight: weight, Size: size, Italic: italic}, Options{NoWrap: true})
					list.Glyphs(geom.Point{X: 5.25, Y: y}, l.Glyphs, color.NRGBA{A: 255})
					y += l.Height + 4
				}
			}
		}
	}
	cpu := paint.NewCPU()
	if err := cpu.Render(&list, geom.Size{W: 400, H: y}, 1); err != nil {
		t.Fatal(err)
	}
	img := cpu.Image()
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 {
			return img
		}
	}
	t.Fatal("rendered no glyph pixels")
	return nil
}

// fontRowFaces lists, for every row fontPixels draws, each glyph's face
// family, weight, style and glyph ID. Call it on a cleared cache so each
// shaping path resolves its own faces.
func fontRowFaces(shape func(string, Style, Options) *Layout) []string {
	var rows []string
	for _, family := range fontMemoryFamilies {
		for _, weight := range fontMemoryWeights {
			for _, size := range fontMemorySizes {
				for _, italic := range []bool{false, true} {
					l := shape("GoOffice 中文表格样式 ✓ → © 😀 \U0010FFFF", Style{FontFamily: family.stack, Weight: weight, Size: size, Italic: italic}, Options{NoWrap: true})
					row := fmt.Sprintf("%s w%d %.0fpx italic=%v:", family.name, weight, size, italic)
					for _, g := range l.Glyphs {
						if f, ok := g.Src.(*Face); ok {
							f.mu.Lock()
							failed := len(f.noRaster)
							f.mu.Unlock()
							var outline [32]byte
							if gp := f.GlyphPath(g.ID, g.Size); gp != nil {
								outline = sha256.Sum256([]byte(fmt.Sprintf("%+v", *gp)))
							}
							row += fmt.Sprintf(" %s/%d/%v#%d[ras=%v fail=%d path=%x]", f.Family, f.Weight, f.Italic, g.ID, f.ras != nil, failed, outline[:4])
						} else {
							row += fmt.Sprintf(" %T#%d", g.Src, g.ID)
						}
					}
					rows = append(rows, row)
				}
			}
		}
	}
	return rows
}

func TestFontFirstPaint(t *testing.T) {
	if !*measureFirstFontPaint {
		t.Skip("set -font-first-paint")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), binary, "-test.run=^TestFontFirstPaintChild$", "-test.v")
	cmd.Env = append(os.Environ(), "TANGO_TEST_FONT_FIRST_PAINT=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("first paint child: %v\n%s", err, out)
	}
	t.Logf("%s", out)
}

func TestFontFirstPaintChild(t *testing.T) {
	if os.Getenv("TANGO_TEST_FONT_FIRST_PAINT") != "1" {
		t.Skip("first paint child process")
	}
	var list paint.List
	cpu := paint.NewCPU()
	start := time.Now()
	l := Shape("GoOffice 中文表格样式 ✓ → ©", Style{FontFamily: fontMemoryFamilies[3].stack, Weight: Regular, Size: 12}, Options{NoWrap: true})
	afterShape := time.Now()
	list.Glyphs(geom.Point{X: 5.25, Y: 4}, l.Glyphs, color.NRGBA{A: 255})
	if err := cpu.Render(&list, geom.Size{W: 400, H: l.Height + 8}, 1); err != nil {
		t.Fatal(err)
	}
	end := time.Now()
	if len(l.Glyphs) == 0 {
		t.Fatal("no glyphs in the first layout")
	}
	t.Logf("first_shape_ms=%.3f first_paint_ms=%.3f", float64(afterShape.Sub(start))/float64(time.Millisecond), float64(end.Sub(start))/float64(time.Millisecond))
}
