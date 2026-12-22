package theme

import "testing"

func TestArcoRemainingComponentTokens(t *testing.T) {
	for _, th := range []*Theme{Arco(), Arco(Dark())} {
		t.Run(themeLabel(th), func(t *testing.T) {
			k := th.Components
			// Slider/style/token.less: slider-size-road-width and slider-size-button-width(_active).
			if k.Slider.RailSize != 2 || k.Slider.HandleSize != 12 || k.Slider.HandleSizeHover != 14 ||
				k.Slider.HandleLineWidth != 2 || k.Slider.RailBg != th.FillSecondary {
				t.Errorf("Slider %+v", k.Slider)
			}
			// Rate/style/token.less: rate-font-size, rate-gap-size and rate-scale_active.
			if k.Rate.StarSize != 24 || k.Rate.StarGap != 8 || k.Rate.Height != 32 || k.Rate.StarHoverScale != 1.2 {
				t.Errorf("Rate %+v", k.Rate)
			}
			// InputNumber/style/token.less: input-number-size-*-step-button-width.
			if k.InputNumber.SideHandleWidth != 32 || k.InputNumber.SideHandleWidthSM != 28 ||
				k.InputNumber.SideHandleWidthLG != 36 || k.InputNumber.SideHandleColor != th.TextSecondary {
				t.Errorf("InputNumber %+v", k.InputNumber)
			}
			// Cascader/style/token.less: cascader-size-item-height / width and cascader-padding-item-left.
			if k.Cascader.OptionHeight != 36 || k.Cascader.OptionPadding != 12 ||
				k.Cascader.ColumnWidth != 120 || k.Cascader.ExpandIconColor != th.TextSecondary {
				t.Errorf("Cascader %+v", k.Cascader)
			}
			// TreeSelect uses Select's trigger geometry and TreeSelect/style/token.less popup spacing.
			if k.Select.SelectorBg != th.FillTertiary || k.Select.PopupRadius != 4 || k.Tree.DropdownNodeHeight != 32 {
				t.Errorf("TreeSelect trigger %+v, row %+v", k.Select, k.Tree)
			}
			// Transfer/style/token.less: transfer-width, transfer-height-title and transfer-item-height.
			if k.Transfer.ListWidth != 200 || k.Transfer.HeaderHeight != 40 ||
				k.Transfer.ItemHeight != 36 || k.Transfer.ListBorderRadius != 2 || k.Transfer.HeaderBg != th.FillQuaternary {
				t.Errorf("Transfer %+v", k.Transfer)
			}
			// Calendar/style/token.less: calendar-color-border and calendar-panel-color-bg-cell_selected.
			if k.Calendar.MiniBorderColor != th.Border || k.Calendar.DayActiveBg != th.Primary.Base ||
				k.Calendar.DayActiveColor != th.TextOnPrimary || k.Calendar.DayHoverBg != th.Primary.Bg {
				t.Errorf("Calendar %+v", k.Calendar)
			}
			// ColorPicker/style/token.less: color-panel-width / padding and color-palette-height.
			if k.ColorPicker.PanelWidth != 260 || k.ColorPicker.PanelPadding != 12 ||
				k.ColorPicker.PaletteHeight != 178 || k.ColorPicker.HandleSize != 16 {
				t.Errorf("ColorPicker %+v", k.ColorPicker)
			}
			// Anchor/style/token.less: anchor-line-width, anchor-title-padding-*, anchor-color-title.
			if k.Anchor.RailWidth != 2 || k.Anchor.LinkPaddingBlock != 4 || k.Anchor.LinkPaddingInlineStart != 8 ||
				k.Anchor.LinkColor != th.TextSecondary {
				t.Errorf("Anchor %+v", k.Anchor)
			}
			// Carousel/style/token.less: carousel-arrow-size and carousel-indicator-dot-size.
			if k.Carousel.ArrowSize != 24 || k.Carousel.DotWidth != 6 || k.Carousel.DotHeight != 6 || k.Carousel.Radius != 0 {
				t.Errorf("Carousel %+v", k.Carousel)
			}
			// BackTop/style/token.less: backtop-button-size-width and backtop-button-size-icon.
			if k.FloatButton.Size != 40 || k.FloatButton.IconSize != 14 ||
				k.FloatButton.Bg != th.Primary.Base || k.FloatButton.Color != th.TextOnPrimary {
				t.Errorf("BackTop %+v", k.FloatButton)
			}
			// Divider/style/token.less, PageHeader/style/token.less and Result/style/token.less.
			if k.Divider.TextFontSize != 14 || k.Divider.Color != th.Border {
				t.Errorf("Divider %+v", k.Divider)
			}
			if k.PageHeader.PaddingBlock != 16 || k.PageHeader.BackIconSize != 14 || k.PageHeader.BackColor != th.TextSecondary {
				t.Errorf("PageHeader %+v", k.PageHeader)
			}
			if k.Result.TitleFontSize != 14 || k.Result.SubtitleFontSize != 14 || k.Result.SubtitleColor != th.TextSecondary {
				t.Errorf("Result %+v", k.Result)
			}
		})
	}
}
