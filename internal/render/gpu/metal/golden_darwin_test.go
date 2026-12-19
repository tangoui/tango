//go:build darwin

package metal

import (
	"fmt"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/internal/render/gpu"
	"github.com/tangoui/tango/internal/render/gpu/internal/gputest"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

// goldenThemes are the themes of ui's golden test (ui/golden_test.go
// TestGolden), with the names of their images in ui/testdata.
var goldenThemes = []struct {
	name string
	th   func() *theme.Theme
}{
	{"basic_antd", func() *theme.Theme { return theme.AntDesign() }},
	{"basic_element", func() *theme.Theme { return theme.ElementPlus() }},
	{"basic_dark", func() *theme.Theme { return theme.AntDesign(theme.Dark()) }},
}

// goldenSize is the logical size of ui's golden page.
var goldenSize = geom.Size{W: 640, H: 300}

// goldenThr is the per-channel threshold of the golden pages: they draw
// text, so the text threshold of spec 6.8 applies to the whole page.
const goldenThr = 4

// TestGoldenPagesGPU renders ui's golden page (rebuilt as galleryPage) in
// the three golden themes at scale 1 and 2 with paint.CPU and with Metal
// and compares them (≤ goldenThr per channel on ≥ 99.5% of the pixels).
// The geometry threshold (2) is logged alongside for the record. On
// failure the CPU image, the Metal image and a diff image are written to
// t.TempDir() (or $TANGO_GPU_DIFF_DIR, which survives the test) and their
// paths logged.
func TestGoldenPagesGPU(t *testing.T) {
	d := newDevice(t)
	r := gpu.NewRenderer(d)
	for _, tc := range goldenThemes {
		for _, scale := range []float32{1, 2} {
			t.Run(fmt.Sprintf("%s@%v", tc.name, scale), func(t *testing.T) {
				drv := ui.NewDriver(galleryPage, ui.DriverOptions{Width: goldenSize.W, Height: goldenSize.H, Scale: scale, Theme: tc.th()})
				drv.Settle()
				l := drv.Runner().List()
				gputest.CheckListEngine(t, l)
				ref := paint.NewCPU()
				if err := ref.Render(l, goldenSize, scale); err != nil {
					t.Fatal(err)
				}
				if err := r.Render(l, goldenSize, scale); err != nil {
					t.Fatal(err)
				}
				want, got := ref.Image(), readPixels(t, d)
				geo := gputest.Compare(got, want, 2)
				t.Logf("%s scale %v: at thr 2: over %d (%.3f%%)", tc.name, scale, geo.Over, geo.Frac*100)
				res := gputest.Check(t, tc.name, l, scale, want, got, goldenThr)
				if scale == 1 {
					// The link to ui's golden images: the Metal frame
					// itself against ui/testdata (TestGolden's tolerance).
					if golden, ok := goldenImage(t, tc.name); ok {
						gr := gputest.Compare(got, golden, goldenFileThr)
						t.Logf("%s metal vs ui/testdata/%s.png: max diff %d, over %d: %d (%.3f%%)", tc.name, tc.name, gr.MaxDiff, goldenFileThr, gr.Over, gr.Frac*100)
						if gr.Frac > gputest.MaxFrac {
							t.Errorf("%s: Metal frame differs from ui's golden image (%.3f%% pixels over %d)", tc.name, gr.Frac*100, goldenFileThr)
						}
					}
				}
				if res.Frac > gputest.MaxFrac {
					dir := diffDir(t)
					base := fmt.Sprintf("%s@%vx", tc.name, scale)
					for _, f := range []struct {
						suffix string
						img    image.Image
					}{{"cpu", want}, {"metal", got}, {"diff", diffImage(want, got, goldenThr)}} {
						p := filepath.Join(dir, base+"-"+f.suffix+".png")
						if err := writePNG(p, f.img); err != nil {
							t.Errorf("writing %s: %v", p, err)
							continue
						}
						t.Logf("%s image: %s", f.suffix, p)
					}
				}
			})
		}
	}
}

func TestGoldenTextStrokeGPU(t *testing.T) {
	d := newDevice(t)
	renderer := gpu.NewRenderer(d)
	const width, height = 145, 78
	size := geom.Size{W: width, H: height}
	page := func(c *ui.Context) {
		ui.Text(c, "Tango").Size(26).Color(color.NRGBA{R: 255, A: 255}).
			Stroke(3, color.NRGBA{B: 255, A: 255}).Layout(layout.Margin(geom.All(12)))
	}
	for _, scale := range []float32{1, 1.5, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			drv := ui.NewDriver(page, ui.DriverOptions{Width: width, Height: height, Scale: scale})
			drv.Settle()
			list := drv.Runner().List()
			ref := paint.NewCPU()
			if err := ref.Render(list, size, scale); err != nil {
				t.Fatal(err)
			}
			if err := renderer.Render(list, size, scale); err != nil {
				t.Fatal(err)
			}
			got := readPixels(t, d)
			var strokePixels int
			for y := range got.Bounds().Dy() {
				for x := range got.Bounds().Dx() {
					p := got.RGBAAt(x, y)
					if p.B > 200 && p.R < 50 && p.G < 50 {
						strokePixels++
					}
				}
			}
			if strokePixels < 100 {
				t.Fatalf("only %d solid stroke pixels", strokePixels)
			}
			gputest.Check(t, "text-stroke", list, scale, ref.Image(), got, goldenThr)
		})
	}
}

// textStyleChildEnv marks the child process that runs TestGoldenTextStyleGPU.
const textStyleChildEnv = "TANGO_METAL_TEXT_STYLE_CHILD"

// TestGoldenTextStyleGPU registers fonts, and registered fonts take priority
// over system fonts for the rest of the process with no way to unregister
// them. It runs in a child process so later tests in this binary (notably
// TestGoldenPagesGPUSystemText) still shape with the system fonts.
func TestGoldenTextStyleGPU(t *testing.T) {
	if os.Getenv(textStyleChildEnv) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestGoldenTextStyleGPU$", "-test.v")
		cmd.Env = append(os.Environ(), textStyleChildEnv+"=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("child process: %v\n%s", err, out)
		}
		if !strings.Contains(string(out), "--- PASS: TestGoldenTextStyleGPU") {
			t.Fatalf("child process did not run the test:\n%s", out)
		}
		return
	}
	for name, data := range map[string][]byte{"Style Test Sans": goregular.TTF, "Style Test Mono": gomono.TTF} {
		if err := text.RegisterFont(name, data); err != nil {
			t.Fatal(err)
		}
	}
	device := newDevice(t)
	renderer := gpu.NewRenderer(device)
	size := geom.Size{W: 200, H: 60}
	for _, option := range []struct {
		name  string
		apply func(*ui.Label)
	}{
		{"font-family", func(label *ui.Label) { label.FontFamily("Style Test Mono") }},
		{"letter-spacing", func(label *ui.Label) { label.LetterSpacing(4) }},
		{"shadows", func(label *ui.Label) {
			label.Shadows(
				ui.TextShadow{X: 4, Y: 3, Blur: 5, Color: color.NRGBA{R: 255, A: 255}},
				ui.TextShadow{X: -5, Y: 2, Color: color.NRGBA{B: 255, A: 255}},
			)
		}},
	} {
		t.Run(option.name, func(t *testing.T) {
			enabled := ui.NewSignal(false)
			driver := ui.NewDriver(func(c *ui.Context) {
				label := ui.Text(c, "Tango 视觉").Size(26).FontFamily("Style Test Sans").
					NoWrap().Layout(layout.Margin(geom.All(10)))
				if enabled.Get(c) {
					option.apply(label)
				}
			}, ui.DriverOptions{Width: size.W, Height: size.H, Scale: 2})
			render := func() *image.RGBA {
				driver.Frame()
				list := driver.Runner().List()
				ref := paint.NewCPU()
				if err := ref.Render(list, size, 2); err != nil {
					t.Fatal(err)
				}
				if err := renderer.Render(list, size, 2); err != nil {
					t.Fatal(err)
				}
				got := readPixels(t, device)
				gputest.Check(t, option.name, list, 2, ref.Image(), got, goldenThr)
				return got
			}
			before := render()
			enabled.Set(true)
			after := render()
			if string(before.Pix) == string(after.Pix) {
				t.Fatal("option must affect Metal pixels")
			}
		})
	}
}

func TestGoldenSliderRailGPU(t *testing.T) {
	device := newDevice(t)
	renderer := gpu.NewRenderer(device)
	size := geom.Size{W: 180, H: 46}
	border := color.NRGBA{R: 230, A: 255}
	th := theme.AntDesign().Override(theme.Components{Slider: theme.SliderToken{
		RailSize: 8, RailOverhang: 5, RailBorderWidth: 1, RailBorderColor: border,
	}})
	value := ui.NewSignal[float64](50.0)
	driver := ui.NewDriver(func(c *ui.Context) {
		ui.Column(c, func() {
			ui.Slider(c, value, 0, 100).Layout(layout.W(140))
		}, layout.Pad(12))
	}, ui.DriverOptions{Theme: th, Width: size.W, Height: size.H, Scale: 2})
	driver.Frame()
	list := driver.Runner().List()
	cpu := paint.NewCPU()
	if err := cpu.Render(list, size, 2); err != nil {
		t.Fatal(err)
	}
	if err := renderer.Render(list, size, 2); err != nil {
		t.Fatal(err)
	}
	got := readPixels(t, device)
	if pixel := got.RGBAAt(300, 46); pixel.R < 170 {
		t.Fatalf("rail end lacks the stroke color: %v", pixel)
	}
	gputest.Check(t, "slider rail style", list, 2, cpu.Image(), got, goldenThr)
}

func TestGoldenRoundShapeBoundsGPU(t *testing.T) {
	device := newDevice(t)
	renderer := gpu.NewRenderer(device)
	size := geom.Size{W: 100, H: 80}
	ink := color.NRGBA{R: 255, G: 122, B: 61, A: 255}
	rect := geom.R(16.25, 16.25, 65.5, 38.5)
	for _, aligned := range []bool{false, true} {
		list := &paint.List{RoundShapeBounds: aligned}
		list.Shadows(rect, geom.Rad(9), []paint.Shadow{{Y: 6, Blur: 18, Color: ink}})
		list.Fill(rect, geom.Rad(9), ink)
		cpu := paint.NewCPU()
		if err := cpu.Render(list, size, 2); err != nil {
			t.Fatal(err)
		}
		if err := renderer.Render(list, size, 2); err != nil {
			t.Fatal(err)
		}
		got := readPixels(t, device)
		if actual := got.RGBAAt(100, 32); aligned && actual.R != 255 || !aligned && actual.R == 255 {
			t.Fatalf("aligned=%v: wrong top-edge pixels: %v", aligned, actual)
		}
		gputest.Check(t, "rounded shape bounds", list, 2, cpu.Image(), got, goldenThr)
	}
}

// goldenFileThr is TestGolden's per-channel tolerance against the
// recorded images.
const goldenFileThr = 24

// goldenFonts reports whether ui's golden images were recorded with the
// fonts this machine has, as ui's TestGolden decides (it skips otherwise).
// The images are recorded with the pure-Go text engine, which TestMain
// pins (gputest.Main); with another engine the comparison would only
// measure the engines' difference, so that is a failure, not a skip.
func goldenFonts(t *testing.T) bool {
	t.Helper()
	if !gputest.PureGoText() {
		t.Logf("text engine %q only (macOS default build): ui's golden images need -tags tango_gotext", text.Engine())
		return false
	}
	if e := text.Engine(); e != "go" {
		t.Fatalf("text engine %q: the golden comparisons need the pure-Go engine (gputest.Main in TestMain)", e)
	}
	fonts, err := os.ReadFile(filepath.Join(goldenDir, "golden_fonts.txt"))
	return err == nil && string(fonts) == strings.Join(text.Families(), "\n")
}

var goldenDir = filepath.Join("..", "..", "testdata")

// goldenImage returns ui/testdata/<name>.png, or false (logged) when the
// goldens were recorded with other fonts.
func goldenImage(t *testing.T, name string) (*image.RGBA, bool) {
	t.Helper()
	if !goldenFonts(t) {
		t.Logf("ui/testdata goldens were recorded with different fonts: not compared")
		return nil, false
	}
	img, err := readPNG(filepath.Join(goldenDir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	return img, true
}

// diffDir is where failing comparisons write their images.
func diffDir(t *testing.T) string {
	if d := os.Getenv("TANGO_GPU_DIFF_DIR"); d != "" {
		if err := os.MkdirAll(d, 0o755); err == nil {
			return d
		}
	}
	return t.TempDir()
}

// diffImage shows a faded copy of want with the pixels differing by more
// than thr in red and the smaller differences in amplified blue.
func diffImage(want, got *image.RGBA, thr int) *image.RGBA {
	out := image.NewRGBA(want.Rect)
	for i := 0; i < len(want.Pix); i += 4 {
		d := 0
		for c := 0; c < 4; c++ {
			v := int(want.Pix[i+c]) - int(got.Pix[i+c])
			d = max(d, v, -v)
		}
		var px color.RGBA
		switch {
		case d > thr:
			px = color.RGBA{255, 0, 0, 255}
		case d > 0:
			px = color.RGBA{0, 0, uint8(min(255, 128+d*32)), 255}
		default:
			g := uint8(192 + (int(want.Pix[i])+int(want.Pix[i+1])+int(want.Pix[i+2]))/12)
			px = color.RGBA{g, g, g, 255}
		}
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = px.R, px.G, px.B, px.A
	}
	return out
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// readPNG decodes path into RGBA (premultiplied, as paint.CPU's images).
func readPNG(path string) (*image.RGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	if rgba, ok := src.(*image.RGBA); ok {
		return rgba, nil
	}
	b := src.Bounds()
	out := image.NewRGBA(image.Rectangle{Max: b.Size()})
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			out.Set(x, y, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out, nil
}

// TestGoldenPagesGPUSystemText is TestGoldenPagesGPU with the system text
// engine (CoreText): the golden pages in the three themes at scale 1 and
// 2, Metal against paint.CPU with the text threshold. There is no link to
// ui/testdata here (the goldens are recorded with the pure-Go engine).
func TestGoldenPagesGPUSystemText(t *testing.T) {
	gputest.SystemText(t)
	d := newDevice(t)
	r := gpu.NewRenderer(d)
	for _, tc := range goldenThemes {
		for _, scale := range []float32{1, 2} {
			t.Run(fmt.Sprintf("%s@%v", tc.name, scale), func(t *testing.T) {
				drv := ui.NewDriver(galleryPage, ui.DriverOptions{Width: goldenSize.W, Height: goldenSize.H, Scale: scale, Theme: tc.th()})
				drv.Settle()
				l := drv.Runner().List()
				gputest.CheckListEngine(t, l)
				ref := paint.NewCPU()
				if err := ref.Render(l, goldenSize, scale); err != nil {
					t.Fatal(err)
				}
				if err := r.Render(l, goldenSize, scale); err != nil {
					t.Fatal(err)
				}
				want, got := ref.Image(), readPixels(t, d)
				geo := gputest.Compare(got, want, 2)
				t.Logf("%s scale %v (system text): at thr 2: over %d (%.3f%%)", tc.name, scale, geo.Over, geo.Frac*100)
				gputest.Check(t, tc.name, l, scale, want, got, goldenThr)
				if dir := os.Getenv("TANGO_GPU_DIFF_DIR"); dir != "" {
					base := fmt.Sprintf("%s@%vx-system", tc.name, scale)
					for suffix, img := range map[string]image.Image{"cpu": want, "metal": got, "diff": diffImage(want, got, goldenThr)} {
						if err := writePNG(filepath.Join(dir, base+"-"+suffix+".png"), img); err != nil {
							t.Error(err)
						}
					}
				}
			})
		}
	}
}
