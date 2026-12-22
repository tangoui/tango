package theme

import "testing"

func TestArcoBasicControlTokens(t *testing.T) {
	for _, th := range []*Theme{Arco(), Arco(Dark())} {
		t.Run(themeLabel(th), func(t *testing.T) {
			k := th.Components
			button := k.Button
			// Button/style/token.less: btn-font-weight, btn-size-*-padding-horizontal.
			if button.FontWeight != 400 || button.PaddingInlineSM != 15 || button.PaddingInline != 15 || button.PaddingInlineLG != 19 ||
				button.DefaultBg.A != 0 || button.DefaultColor != th.Primary.Base || button.DefaultBorderColor != th.Primary.Base ||
				button.DefaultHoverBg.A != 0 || button.DefaultHoverColor != th.Primary.Hover || button.SecondaryBg != th.SecondaryBg {
				t.Errorf("button %+v", button)
			}
			input := k.Input
			// Input/style/token.less: input-size-*-font-size, input-border-radius,
			// input-padding-horizontal, input-color-bg(_hover/_focus).
			if input.PaddingInlineSM != 12 || input.PaddingInline != 12 || input.PaddingInlineLG != 16 ||
				input.InputFontSizeSM != 14 || input.InputFontSize != 14 || input.InputFontSizeLG != 14 ||
				input.ControlRadius != 2 || input.Bg != th.FillTertiary || input.HoverBg != th.FillSecondary || input.ActiveBg != th.BgContainer ||
				input.ActiveBorderColor != th.Primary.Base || input.HoverBorderColor.A != 0 || input.PlaceholderColor != th.TextTertiary ||
				input.ActiveShadowWidth != 0 || input.TextAreaMinHeight != 32 {
				t.Errorf("input %+v", input)
			}
			selectToken := k.Select
			// Select/style/token.less: select-popup-option-height, select-popup-option-font-weight_selected,
			// select-signal-popup-option-padding-horizontal, select-popup-border-radius and select-popup-color-border.
			if selectToken.ControlRadius != 2 || selectToken.OptionHeight != 36 || selectToken.OptionFontSize != 14 ||
				selectToken.OptionPadding != 12 || selectToken.OptionSelectedFontWeight != 500 ||
				selectToken.PopupRadius != 4 || selectToken.PopupBorderColor != th.FillSecondary ||
				selectToken.OptionSelectedBg != th.BgElevated || selectToken.OptionSelectedColor != th.Text ||
				selectToken.SelectorBg != th.FillTertiary || selectToken.ActiveBorderColor != th.Primary.Base || selectToken.HoverBorderColor.A != 0 {
				t.Errorf("select %+v", selectToken)
			}
			checkbox := k.Checkbox
			// Checkbox/style/token.less: checkbox-mask-height, checkbox-mask-border-radius,
			// checkbox-mask-color-bg_checked, checkbox-mask-color-border.
			if checkbox.ControlInteractiveSize != 14 || checkbox.Radius != 2 || checkbox.BorderColor != th.FillSecondary ||
				checkbox.Bg != th.BgContainer || checkbox.CheckedBg != th.Primary.Base || checkbox.CheckColor != th.TextOnPrimary {
				t.Errorf("checkbox %+v", checkbox)
			}
			radio := k.Radio
			// Radio/style/token.less and index.less: radio-layout-height,
			// radio-color-border, radio-mask::after (14 - 2*2) * 0.4.
			if radio.RadioSize != 14 || radio.DotSize != 4 || radio.DotColor != th.Primary.Base ||
				radio.DotInnerColor != th.TextOnPrimary || radio.BorderColor != th.Border {
				t.Errorf("radio %+v", radio)
			}
			toggle := k.Switch
			// Switch/style/token.less: switch-size-default/small, switch-circle-default/small-width,
			// switch-size-dot-default/small and switch-color-bg_on/off.
			if toggle.TrackHeight != 24 || toggle.TrackHeightSM != 16 || toggle.TrackMinWidth != 40 || toggle.TrackMinWidthSM != 28 ||
				toggle.HandleSize != 16 || toggle.HandleSizeSM != 12 || toggle.TrackPadding != 4 || toggle.OnBg != th.Primary.Base ||
				toggle.OffBg != th.Fill || toggle.HandleBg != th.SwitchHandle || len(toggle.HandleShadow) != 0 {
				t.Errorf("switch %+v", toggle)
			}
			tag := k.Tag
			// Tag/style/token.less: tag-size-default/small/large, tag-padding-horizontal,
			// tag-default-color-bg/text/icon and tag-border-radius.
			if tag.Height != 24 || tag.HeightSM != 20 || tag.HeightLG != 32 || tag.Radius != 2 ||
				tag.PaddingInline != 8 || tag.DefaultBg != th.FillTertiary ||
				tag.DefaultColor != th.Text || tag.CloseIconColor != th.TextSecondary || tag.Outlined {
				t.Errorf("tag %+v", tag)
			}
			badge := k.Badge
			// Badge/style/token.less: badge-size-count-height, badge-padding-count-horizontal,
			// badge-font-count-size/weight, badge-size-dot-width and badge-color-dot-bg_default.
			if badge.IndicatorHeight != 20 || badge.IndicatorPaddingInline != 6 || badge.TextFontSize != 12 ||
				badge.TextFontWeight != 500 || badge.DotSize != 6 || badge.CountBg != th.Error.Base ||
				badge.TextColor != th.TextOnSolid || badge.StatusDefaultColor != th.Fill {
				t.Errorf("badge %+v", badge)
			}
		})
	}
}
