package theme

import "github.com/tangoui/tango/ui/paint"

// InputToken styles Input and the input-like controls (InputNumber,
// TextArea, pickers' fields).
type InputToken struct {
	Alias
	PaddingInline   float32
	PaddingInlineSM float32
	PaddingInlineLG float32
	InputFontSize   float32
	InputFontSizeSM float32
	InputFontSizeLG float32

	Bg                Color // resting field fill
	ActiveBg          Color // focused field fill
	HoverBg           Color
	ActiveBorderColor Color `contrast:"nontext:ActiveBg"` // focused field border (the focus indicator)
	HoverBorderColor  Color
	PlaceholderColor  Color `contrast:"text:ActiveBg"`
	ContentColor      Color
	ControlRadius     float32 // positive: radius used at every size
	AddonBg           Color
	AddonColor        Color `contrast:"text:AddonBg"`

	// Focus halo (Ant activeShadow): color, width and gap; zero color: none.
	ActiveShadowColor        Color
	ActiveShadowWidth        float32
	ActiveShadowOffset       float32
	ErrorActiveShadowColor   Color
	WarningActiveShadowColor Color

	Shadow []paint.Shadow // resting field shadow (shadcn shadow-xs)

	// TextAreaMinHeight is the smallest TextArea frame (shadcn min-h-16);
	// zero: the rows decide.
	TextAreaMinHeight float32
}

func deriveInput(t *Theme) InputToken {
	k := InputToken{
		// Ant's text inset (11px, 7px when small); Element widens the large
		// one below.
		PaddingInline: 11, PaddingInlineSM: 7, PaddingInlineLG: 11,
		InputFontSize: t.FontSize, InputFontSizeSM: t.FontSize, InputFontSizeLG: t.FontSizeLG,
		Bg: t.ControlBg, ActiveBg: t.ControlBg, HoverBg: t.ControlBg,
		ActiveBorderColor: t.ControlFocusBorder, HoverBorderColor: t.BorderHover,
		PlaceholderColor: t.TextQuaternary,
		ContentColor:     t.Text,
		AddonBg:          t.AddonBg, AddonColor: t.AddonText,
		ActiveShadowColor: t.ControlOutline, ActiveShadowWidth: t.ControlOutlineWidth, ActiveShadowOffset: t.ControlOutlineOffset,
		ErrorActiveShadowColor: t.ControlOutlineError, WarningActiveShadowColor: t.ControlOutlineWarning,
		Shadow: t.InputShadow,
	}
	switch t.Flavor {
	case Element:
		// el-input ($input-font-size, $input-padding-horizontal in
		// theme-chalk var.scss): 12 / 14 / 14 px text, 8 / 12 / 16 px
		// padding including the 1px border.
		k.InputFontSizeSM, k.InputFontSizeLG = 12, t.FontSize
		k.PaddingInlineLG = 15
		if t.elementControls {
			// common/var.scss $input and input.scss wrapper.
			k.ContentColor, k.ActiveBorderColor, k.ControlRadius = t.TextSecondary, t.Primary.Base, t.Radius
		}
	case StyleShadcn:
		// new-york: text-sm at every size, no hover border.
		k.InputFontSizeLG = t.FontSize
		k.HoverBorderColor = t.Border
		// new-york-v4 textarea.tsx: min-h-16.
		k.TextAreaMinHeight = 64
	case StyleArco:
		// input-color-bg, input-color-bg_hover and input-color-bg_focus.
		k.Bg, k.HoverBg, k.ActiveBg = t.FillTertiary, t.FillSecondary, t.BgContainer
		k.HoverBorderColor = Transparent                                   // input-color-border_hover
		k.PlaceholderColor = t.TextTertiary                                // input-color-placeholder-text
		k.PaddingInline, k.PaddingInlineSM, k.PaddingInlineLG = 12, 12, 16 // input-size-*-padding-horizontal
		k.InputFontSizeLG = t.FontSize                                     // input-size-large-font-size
		k.ControlRadius, k.TextAreaMinHeight = t.RadiusSM, 32              // input-border-radius, textarea-size-min-height
	}
	return k
}
