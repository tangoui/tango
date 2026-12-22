package theme

import "testing"

func TestArcoDateFormUploadTokens(t *testing.T) {
	for _, th := range []*Theme{Arco(), Arco(Dark())} {
		t.Run(themeLabel(th), func(t *testing.T) {
			k := th.Components
			// DatePicker/style/token.less: picker-container-border-radius,
			// picker-color-bg-circle_selected, picker-color-bg-cell-in-range.
			d := k.DatePicker
			if d.CellActiveBg != th.Primary.Base || d.CellActiveColor != th.TextOnPrimary ||
				d.CellRangeBg != th.Primary.Bg || d.CellOutColor != th.TextQuaternary ||
				d.CellDisabledBg != th.FillQuaternary || d.PanelRadius != 4 ||
				d.TimeColumnWidth != 64 || d.TimeCellHeight != 24 || d.TimeCellActiveBg != th.FillTertiary {
				t.Errorf("DatePicker %+v", d)
			}
			// Form/style/token.less: form-size-default-margin-item-bottom,
			// form-color-text-label, form-font-error-text-size.
			f := k.Form
			if f.ItemMarginBottom != 20 || f.LabelColor != th.TextSecondary ||
				f.LabelFontSize != 14 || f.MessageFontSize != 12 {
				t.Errorf("Form %+v", f)
			}
			// Upload/style/token.less: upload-picture-item-width,
			// upload-picture-border-radius, upload-picture-color-bg.
			u := k.Upload
			if u.PictureCardSize != 80 || u.CardRadius != 2 || u.PictureCardBg != th.FillTertiary ||
				u.PictureCardBorder != th.Border || u.TipColor != th.TextTertiary {
				t.Errorf("Upload %+v", u)
			}
		})
	}
}
