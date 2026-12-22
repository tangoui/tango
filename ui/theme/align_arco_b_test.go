package theme

import "testing"

func TestArcoDataDisplayTokens(t *testing.T) {
	for _, th := range []*Theme{Arco(), Arco(Dark())} {
		t.Run(themeLabel(th), func(t *testing.T) {
			k := th.Components
			// Table/style/token.less: table-size-default/middle/small-padding-vertical,
			// table-size-*-padding-horizontal, table-font-weight-header-text.
			table := k.Table
			if table.CellPaddingBlock != 9 || table.CellPaddingBlockMD != 7 || table.CellPaddingBlockSM != 5 ||
				table.CellPaddingInline != 16 || table.CellPaddingInlineMD != 16 || table.CellPaddingInlineSM != 16 ||
				table.HeaderFontWeight != 500 || table.HeaderBorderRadius != 4 ||
				table.SelectionColumnWidth != 40 || table.ExpandColumnWidth != 40 ||
				table.BorderColor != th.Border || table.RowHoverBg != th.FillQuaternary {
				t.Errorf("Table tokens %+v", table)
			}
			// List/style/token.less: list-border-radius, list-size-*-padding-*-item,
			// list-action-gap and list-meta-color-title.
			list := k.List
			if list.ItemPaddingBlock != 13 || list.ItemPaddingBlockSM != 9 || list.ItemPaddingBlockLG != 17 ||
				list.ItemPaddingInline != 20 || list.ItemPaddingInlineSM != 20 || list.ItemPaddingInlineLG != 20 ||
				list.Radius != 4 || list.ActionsGap != 20 || list.TitleColor != th.Text ||
				list.DescriptionColor != th.TextSecondary {
				t.Errorf("List tokens %+v", list)
			}
			// Tree/style/token.less: tree-size-default-line-height, tree-size-default-icon-size,
			// tree-color-title-text_active and tree-showline-color-line-bg.
			tree := k.Tree
			if tree.TitleHeight != 32 || tree.SwitcherIconSize != 12 || tree.NodeBorderRadius != 2 ||
				tree.NodeSelectedColor != th.Primary.Base || tree.SwitcherColor != th.TextSecondary || tree.LineColor != th.Border {
				t.Errorf("Tree tokens %+v", tree)
			}
			// Descriptions/style/token.less: descriptions-border-item-size-*-padding-*,
			// descriptions-color-text-label and descriptions-font-size-title.
			desc := k.Descriptions
			if desc.CellPaddingBlockMD != 7 || desc.CellPaddingBlockSM != 3 || desc.CellPaddingBlock != 9 ||
				desc.CellPaddingInline != 20 || desc.CellPaddingInlineMD != 20 || desc.CellPaddingInlineSM != 20 ||
				desc.TitleFontSize != 16 || !desc.DefaultMiddle || desc.LabelBg != th.FillQuaternary ||
				desc.LabelColor != th.TextTertiary || desc.BorderedLabelColor != th.TextTertiary {
				t.Errorf("Descriptions tokens %+v", desc)
			}
			// Card/style/token.less: card-size-default-height-title, card-size-small-height-title,
			// card-size-*-padding-vertical-body and card-border-radius.
			card := k.Card
			if card.HeaderHeight != 46 || card.HeaderHeightSM != 40 || card.HeaderFontWeight != 500 ||
				card.HeaderFontSize != 16 || card.HeaderFontSizeSM != 16 || card.BodyPadding != 16 ||
				card.BodyPaddingSM != 12 || card.Radius != 2 || card.BorderColor != th.Border {
				t.Errorf("Card tokens %+v", card)
			}
			// Collapse/style/token.less: collapse-title-padding-*, collapse-expand-icon-size,
			// collapse-content-color-bg and collapse-border-radius.
			collapse := k.Collapse
			if collapse.HeaderPaddingBlock != 8 || collapse.HeaderPaddingInline != 13 || collapse.ArrowSize != 14 ||
				collapse.HeaderGap != 5 || collapse.Radius != 4 || collapse.ContentPaddingBlock != 8 ||
				collapse.HeaderBg != th.BgContainer || collapse.ContentBg != th.FillQuaternary {
				t.Errorf("Collapse tokens %+v", collapse)
			}
			// Tabs/style/token.less and Tabs/tabs.js: default "line"; tabs-line-margin-title-horizontal,
			// tabs-line-size-header-border and tabs-capsule-color-header-bg.
			tabs := k.Tabs
			if tabs.SegmentedList || tabs.HorizontalItemGutter != 32 || tabs.ItemColor != th.TextSecondary ||
				tabs.ItemSelectedColor != th.Primary.Base || tabs.LineBorderWidth != 1 ||
				tabs.CardHeight != 32 || tabs.CardHeightSM != 28 || tabs.CardHeightLG != 36 {
				t.Errorf("Tabs tokens %+v", tabs)
			}
			// Timeline/style/token.less: timeline-dot-size-width, timeline-size-line-width,
			// timeline-vertical-margin-content-left and timeline-font-label-size.
			timeline := k.Timeline
			if timeline.DotSize != 6 || timeline.TailWidth != 1 || timeline.TailColor != th.Border ||
				timeline.ContentGap != 16 || timeline.TimeFontSize != 12 || timeline.DotOutlined {
				t.Errorf("Timeline tokens %+v", timeline)
			}
			// Statistic/style/token.less: statistic-font-int-size, statistic-font-value-weight,
			// statistic-margin-title-bottom and statistic-color-title-text.
			stat := k.Statistic
			if stat.ContentFontSize != 26 || stat.ContentFontWeight != 500 || stat.TitleMarginBottom != 8 ||
				stat.AffixFontSize != 14 || stat.TitleColor != th.TextSecondary {
				t.Errorf("Statistic tokens %+v", stat)
			}
			// Avatar/style/token.less: avatar-size-default, avatar-font-size-text,
			// avatar-square-border-radius and avatar-group-item-margin-left.
			avatar := k.Avatar
			if avatar.ContainerSize != 40 || avatar.TextFontSize != 20 || avatar.Radius != 4 ||
				avatar.GroupOverlapping != -10 || avatar.Bg != th.Fill || avatar.Color != th.TextOnPrimary {
				t.Errorf("Avatar tokens %+v", avatar)
			}
			// Image/style/token.less: image-preview-color-toolbar-bg and image-preview-font-size-action.
			image := k.Image
			wantImageAction, wantImagePlaceholder := Hex("#4e5969"), Hex("#f7f8fa")
			if th.Dark {
				wantImageAction, wantImagePlaceholder = Hex("#c5c5c5"), Hex("#17171a")
			}
			if image.PreviewOperationIconSize != 14 || image.PreviewToolbarBg != th.BgContainer ||
				image.PreviewOperationColor != wantImageAction || image.PlaceholderBg != wantImagePlaceholder {
				t.Errorf("Image tokens %+v", image)
			}
			// Empty/style/token.less: empty-font-size-image, empty-spacing-padding,
			// empty-spacing-image-margin-bottom and empty-color-text.
			empty := k.Empty
			wantEmptyColor := Hex("#a9aeb8")
			if th.Dark {
				wantEmptyColor = Hex("#78787a")
			}
			if empty.ImageHeight != 48 || empty.PaddingBlock != 10 || empty.DescriptionMarginTop != 4 ||
				empty.DescriptionColor != wantEmptyColor {
				t.Errorf("Empty tokens %+v", empty)
			}
		})
	}
}
