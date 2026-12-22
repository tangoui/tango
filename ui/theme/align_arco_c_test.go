package theme

import "testing"

func TestArcoFeedbackNavigationTokens(t *testing.T) {
	for _, th := range []*Theme{Arco(), Arco(Dark())} {
		t.Run(themeLabel(th), func(t *testing.T) {
			tk := th.Components
			// Modal/style/token.less: modal-default-size-width, modal-default-padding-horizontal,
			// modal-border-radius, modal-box-shadow, and modal-font-header-size.
			modal := tk.Modal
			if modal.Width != 520 || modal.Padding != 20 || modal.Radius != 4 ||
				len(modal.Shadow) != 0 || modal.TitleFontSize != 16 || modal.TitleFontWeight != 500 {
				t.Errorf("Modal tokens %+v", modal)
			}
			// Drawer/style/token.less: drawer-padding-horizontal, drawer-padding-content-vertical,
			// drawer-padding-footer-vertical and drawer-font-header-size.
			drawer := tk.Drawer
			if drawer.HeaderPaddingInline != 16 || drawer.BodyPaddingTop != 12 || drawer.FooterPaddingBlock != 16 ||
				drawer.TitleFontSize != 16 || drawer.TitleFontWeight != 500 || drawer.TitleColor != th.Text {
				t.Errorf("Drawer tokens %+v", drawer)
			}
			// Message/style/token.less: message-padding-*, message-border-radius and message-box-shadow.
			message := tk.Message
			if message.PaddingBlock != 10 || message.PaddingInline != 16 || message.Radius != 2 ||
				message.ContentBg != th.BgElevated || message.Color != th.Text || message.BorderColor != th.Border {
				t.Errorf("Message tokens %+v", message)
			}
			// Notification/style/index.less: outer width is notification-width
			// plus both horizontal notification paddings (300 + 20 + 20).
			notice := tk.Notification
			if notice.Width != 340 || notice.Padding != 20 || notice.PaddingInlineStart != 20 || notice.PaddingBlock != 20 ||
				notice.Radius != 4 || notice.DescriptionColor != th.Text || notice.BorderColor != th.Border {
				t.Errorf("Notification tokens %+v", notice)
			}
			// Popover/style/token.less: popup-color-content-text, popup-padding-vertical and popup-border-radius.
			popover := tk.Popover
			if popover.InnerPadding != 12 || popover.TitleFontSize != 16 || popover.Radius != 4 ||
				popover.BorderColor != th.Border || popover.Color != th.TextSecondary {
				t.Errorf("Popover tokens %+v", popover)
			}
			// Popconfirm uses popup colors and popconfirm-color-title-text.
			if popover.TitleColor != th.Text || popover.Bg != th.BgElevated {
				t.Errorf("Popconfirm tokens %+v", popover)
			}
			// Tooltip/style/token.less: tooltip-padding-horizontal, tooltip-padding-vertical,
			// tooltip-border-radius and tooltip-color-text.
			tooltip := tk.Tooltip
			if tooltip.PaddingInline != 12 || tooltip.PaddingBlock != 8 || tooltip.Radius != 2 ||
				tooltip.Color != Hex("#fff") || tooltip.Bg != th.BgSpotlight {
				t.Errorf("Tooltip tokens %+v", tooltip)
			}
			// Alert/style/token.less: alert-padding-horizontal, alert-padding-vertical and status light-1.
			alert := tk.Alert
			if alert.DefaultPaddingBlock != 9 || alert.SuccessBg != th.Success.Bg ||
				alert.InfoBg != th.Primary.Bg || alert.ErrorBg != th.Error.Bg || alert.WarningBg != th.Warning.Bg ||
				alert.SuccessBorderColor.A != 0 || alert.ErrorBorderColor.A != 0 {
				t.Errorf("Alert tokens %+v", alert)
			}
			// Progress/style/token.less and the default widths in line-progess.js and circle-progress.js.
			if tk.Progress.RemainingColor != th.FillSecondary || tk.Progress.TextColor != th.TextSecondary ||
				tk.Progress.LineHeight != 4 || tk.Progress.LineHeightSM != 3 || tk.Progress.CircleSize != 64 ||
				tk.Progress.CircleSizeSM != 48 || tk.Progress.CircleStrokeWidth != 4 {
				t.Errorf("Progress tokens %+v", tk.Progress)
			}
			// Spin/style/token.less: spin-font-size-icon, spin-font-size-text, spin-color-text.
			if tk.Spin.DotSize != 20 || tk.Spin.DescriptionFontSize != 14 || tk.Spin.Color != th.Primary.Base ||
				tk.Spin.Indicator != SpinCircular {
				t.Errorf("Spin tokens %+v", tk.Spin)
			}
			// Skeleton/style/token.less: skeleton-size-row-height and skeleton-color-bg-base.
			if tk.Skeleton.TitleHeight != 16 || tk.Skeleton.ParagraphLiHeight != 16 ||
				tk.Skeleton.GradientFromColor != th.FillTertiary {
				t.Errorf("Skeleton tokens %+v", tk.Skeleton)
			}
			// Menu/style/token.less: menu-vertical-item-height, menu-border-radius and menu-light-color-item_default.
			menu := tk.Menu
			if menu.ItemHeight != 40 || menu.ItemBorderRadius != 2 || menu.ItemColor != th.TextSecondary ||
				menu.ItemSelectedBg != th.FillTertiary {
				t.Errorf("Menu tokens %+v", menu)
			}
			// Dropdown/style/token.less: dropdown-option-height, dropdown-padding-vertical, dropdown-border-radius.
			drop := tk.Dropdown
			if drop.ItemHeight != 36 || drop.ItemPaddingInline != 12 || drop.PaddingBlock != 4 ||
				drop.PopupRadius != 4 || drop.ItemHoverBg != th.FillTertiary {
				t.Errorf("Dropdown tokens %+v", drop)
			}
			// Pagination/style/token.less: pagination-size-*, pagination-color-bg-item_active,
			// pagination-color-item-text, and patination-jumper-input-width.
			pages := tk.Pagination
			if pages.ItemSize != 32 || pages.ItemSizeSM != 28 || pages.ItemSizeLG != 36 || pages.QuickJumperInputWidth != 40 ||
				pages.ItemColor != th.TextSecondary || pages.ItemActiveBg != th.Primary.Bg {
				t.Errorf("Pagination tokens %+v", pages)
			}
			// Breadcrumb/style/token.less: breadcrumb-size-text-height, breadcrumb-color-*, and breadcrumb-border-text-radius_hover.
			crumb := tk.Breadcrumb
			if crumb.ItemHeight != 24 || crumb.Radius != 2 || crumb.SeparatorColor != th.TextQuaternary ||
				crumb.ItemColor != th.TextSecondary || crumb.LastItemColor != th.Text {
				t.Errorf("Breadcrumb tokens %+v", crumb)
			}
			// Steps/style/token.less: steps-circle-size-item-tail, steps-dot-size-item-icon(-active),
			// and steps-size-default-font-size-title.
			steps := tk.Steps
			if steps.TailWidth != 1 || steps.DotTailWidth != 1 || steps.DotSize != 8 ||
				steps.DotCurrentSize != 10 || steps.TitleFontSize != 16 || steps.DescriptionFontSize != 12 {
				t.Errorf("Steps tokens %+v", steps)
			}
		})
	}
}
