package theme

import (
	"reflect"
	"testing"

	"github.com/tangoui/tango/ui/paint"
)

func TestArcoGlobalTokens(t *testing.T) {
	for _, tc := range []struct {
		name               string
		opts               []Option
		text, fill, border [4]string
		bg                 [5]string
	}{
		{
			name:   "light",
			text:   [4]string{"#1d2129", "#4e5969", "#86909c", "#c9cdd4"},
			fill:   [4]string{"#f7f8fa", "#f2f3f5", "#e5e6eb", "#c9cdd4"},
			border: [4]string{"#f2f3f5", "#e5e6eb", "#c9cdd4", "#86909c"},
			bg:     [5]string{"#fff", "#fff", "#fff", "#fff", "#fff"},
		},
		{
			name:   "dark",
			opts:   []Option{Dark()},
			text:   [4]string{"#ffffffe6", "#ffffffb3", "#ffffff80", "#ffffff4d"},
			fill:   [4]string{"#ffffff0a", "#ffffff14", "#ffffff1f", "#ffffff29"},
			border: [4]string{"#2e2e30", "#484849", "#5f5f60", "#929293"},
			bg:     [5]string{"#17171a", "#232324", "#2a2a2b", "#313132", "#373739"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			th := Arco(tc.opts...)
			for _, test := range []struct {
				group string
				got   []Color
				want  []string
			}{
				{"color-text", []Color{th.Text, th.TextSecondary, th.TextTertiary, th.TextQuaternary}, tc.text[:]},
				{"color-fill", []Color{th.FillQuaternary, th.FillTertiary, th.FillSecondary, th.Fill}, tc.fill[:]},
				{"color-border", []Color{th.BorderSecondary, th.Border, th.BorderHover, th.Split}, tc.border[:]},
				{"color-bg", []Color{th.BgLayout, th.BgContainer, arcoSurfaces(th.Dark)[2], arcoSurfaces(th.Dark)[3], th.BgElevated}, tc.bg[:]},
			} {
				for i, want := range test.want {
					if test.got[i] != Hex(want) {
						t.Errorf("%s-%d = %s, want %s", test.group, i+1, HexString(test.got[i]), want)
					}
				}
			}
			// font-size-body-1/body-3/title-1/title-2 and line-height-base.
			if got := [5]float32{th.FontSizeSM, th.FontSize, th.FontSizeLG, th.FontSizeXL, th.LineHeight}; got != [5]float32{12, 14, 16, 20, 1.5715} {
				t.Errorf("typography = %v", got)
			}
			// The renderer rounds the line-height-base multiples to logical pixels.
			if got := [4]float32{th.LineHeightFor(12), th.LineHeightFor(14), th.LineHeightFor(16), th.LineHeightFor(20)}; got != [4]float32{19, 22, 25, 31} {
				t.Errorf("line heights = %v", got)
			}
			// border-radius-small/medium/large.
			if got := [3]float32{th.RadiusSM, th.Radius, th.RadiusLG}; got != [3]float32{2, 4, 8} {
				t.Errorf("radii = %v", got)
			}
			// spacing-2/4/6/7/8/9/10.
			if got := [7]float32{th.PaddingXXS, th.PaddingXS, th.PaddingSM, th.Padding, th.PaddingMD, th.PaddingLG, th.PaddingXL}; got != [7]float32{4, 8, 12, 16, 20, 24, 32} {
				t.Errorf("spacing = %v", got)
			}
			// shadow1-down (popup-box-shadow-base).
			if want := []paint.Shadow{{Y: 2, Blur: 5, Color: Hex("#0000001a")}}; !reflect.DeepEqual(th.Shadow, want) {
				t.Errorf("shadow = %v, want %v", th.Shadow, want)
			}
			// size-small/default/large. Compact uses size-mini/small/default.
			if got := [3]float32{th.ControlHeightSM, th.ControlHeight, th.ControlHeightLG}; got != [3]float32{28, 32, 36} {
				t.Errorf("normal heights = %v", got)
			}
			compact := Arco(append(tc.opts, Compact())...)
			if got := [3]float32{compact.ControlHeightSM, compact.ControlHeight, compact.ControlHeightLG}; got != [3]float32{24, 28, 32} {
				t.Errorf("compact heights = %v", got)
			}
		})
	}
}

func TestFlavorString(t *testing.T) {
	for flavor, want := range map[Flavor]string{Ant: "antd", Element: "element-plus", StyleShadcn: "shadcn", StyleArco: "arco"} {
		if got := flavor.String(); got != want {
			t.Errorf("Flavor(%d).String() = %q, want %q", flavor, got, want)
		}
	}
	if StyleArco != StyleShadcn+1 {
		t.Error("StyleArco must be appended to Flavor")
	}
}

func TestBuiltinThemes(t *testing.T) {
	modes := make(map[bool]bool, 2)
	for _, th := range BuiltinThemes() {
		if th.Flavor == StyleArco {
			modes[th.Dark] = true
		}
	}
	if !modes[false] || !modes[true] {
		t.Fatalf("built-in Arco modes = %v", modes)
	}
}

func TestArcoContrastRegistered(t *testing.T) {
	for _, th := range []*Theme{Arco(), Arco(Dark())} {
		registered := 0
		for _, check := range CheckContrast(th) {
			if check.Kind == ContrastExempt || check.Pass() {
				continue
			}
			if check.Status != ContrastStatusDesignDefault || check.Spec == "" {
				t.Errorf("unregistered Arco contrast: %s", check)
			} else {
				registered++
			}
		}
		if registered == 0 {
			t.Errorf("%s has no design defaults recorded", themeLabel(th))
		}
	}
}

func TestArcoPrimary(t *testing.T) {
	p := Hex("#722ed1")
	for _, dark := range []bool{false, true} {
		opts := []Option{WithPrimary(p)}
		if dark {
			opts = append(opts, Dark())
		}
		th := Arco(opts...)
		if got, want := th.Primary.Shades, arcoPalette(p, dark).Shades; got != want {
			t.Errorf("dark=%v: custom primary shades = %v, want %v", dark, got, want)
		}
	}
	if got := Arco(Dark()).Primary.Shades[4]; got != Hex("#306eff") {
		t.Errorf("stock dark arcoblue-5 = %s, want #306eff", HexString(got))
	}
	if got := Arco(Dark()).Warning.Shades[4]; got != Hex("#ff8b1f") {
		t.Errorf("stock dark orange-5 = %s, want #ff8b1f", HexString(got))
	}
}
