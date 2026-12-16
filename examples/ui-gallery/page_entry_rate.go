package main

import (
	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/theme"
)

var rateDemo = struct {
	a    *ui.Signal[float64]
	b    *ui.Signal[float64]
	c    *ui.Signal[float64]
	d    *ui.Signal[float64]
	e    *ui.Signal[float64]
	f    *ui.Signal[float64]
	seg1 *ui.Signal[string]
	seg2 *ui.Signal[string]
	seg3 *ui.Signal[string]
	seg4 *ui.Signal[string]
	seg5 *ui.Signal[string]
	seg6 *ui.Signal[string]
}{a: ui.NewSignal[float64](3), b: ui.NewSignal[float64](2.5), c: ui.NewSignal[float64](4), d: ui.NewSignal[float64](3), e: ui.NewSignal[float64](2), f: ui.NewSignal[float64](3.5), seg1: ui.NewSignal[string]("每周"), seg2: ui.NewSignal[string]("列表"), seg3: ui.NewSignal[string]("中"), seg4: ui.NewSignal[string]("Kanban"), seg5: ui.NewSignal[string]("每月"), seg6: ui.NewSignal[string]("看板")}

func init() {
	entryPage(gallery.Page{Name: "Rate", Title: "Rate 评分", Order: 20, Render: func(c *ui.Context) {
		d := &rateDemo
		gallery.Demo(c, "基本用法", "点击评分，再次点击当前分值可清除。", func() {
			ui.Rate(c, d.a)
		})
		gallery.Demo(c, "半星与文字", "AllowHalf 支持半星；Texts 显示辅助文字，ShowScore 显示分数。", func() {
			entryCol(c, func() {
				ui.Rate(c, d.b).AllowHalf().ShowScore()
				ui.Rate(c, d.c).Texts("极差", "失望", "一般", "满意", "惊喜")
			})
		})
		gallery.Demo(c, "自定义字符、颜色与尺寸", "", func() {
			entryCol(c, func() {
				ui.Rate(c, d.d).Character("好").Size(18)
				ui.Rate(c, d.f).AllowHalf().Character("A").Size(24)
				ui.Rate(c, d.e).Count(10).Color(theme.Hex("#ff4d4f")).Size(16)
			})
		})
		gallery.Demo(c, "只读 / 禁用", "", func() {
			ui.Rate(c, d.b).AllowHalf().Disabled(true)
		})
	}})

	entryPage(gallery.Page{Name: "Segmented", Title: "Segmented 分段控制器", Order: 21, Render: func(c *ui.Context) {
		d := &rateDemo
		gallery.Demo(c, "基本用法", "", func() {
			ui.Segmented(c, d.seg1, ui.Opts("每日", "每周", "每月", "每季度", "每年"))
		})
		gallery.Demo(c, "Block 与禁用项", "Block 撑满容器，选项可单独禁用。", func() {
			entryCol(c, func() {
				ui.Segmented(c, d.seg5, ui.Opts("每日", "每周", "每月")).Block()
				ui.Segmented(c, d.seg4, []ui.Option{{Label: "Map", Value: "Map"}, {Label: "Transit", Value: "Transit", Disabled: true}, {Label: "Kanban", Value: "Kanban"}})
				ui.Segmented(c, d.seg1, ui.Opts("每日", "每周", "每月")).Disabled(true)
			})
		})
		gallery.Demo(c, "尺寸与图标", "", func() {
			entryCol(c, func() {
				ui.Segmented(c, d.seg3, ui.Opts("小", "中", "大")).Size(ui.Small)
				ui.Segmented(c, d.seg3, ui.Opts("小", "中", "大"))
				ui.Segmented(c, d.seg3, ui.Opts("小", "中", "大")).Size(ui.Large)
				ui.Segmented(c, d.seg2, ui.Opts("列表", "看板")).Icons(icon.Table, icon.Appstore)
				ui.Segmented(c, d.seg2, []ui.Option{{Value: "列表"}, {Value: "看板"}}).Icons(icon.Table, icon.Appstore)
			}, layout.AlignItems(layout.AlignStart))
		})
		gallery.Demo(c, "竖向与胶囊形", "Vertical() 竖向排列（上下键切换）；Shape(SegmentedShapeRound) 胶囊形。", func() {
			ui.Row(c, func() {
				ui.Segmented(c, d.seg6, ui.Opts("列表", "看板", "日历视图")).Vertical()
				ui.Segmented(c, d.seg6, ui.Opts("列表", "看板", "日历视图")).Icons(icon.Table, icon.Appstore, icon.Calendar).Vertical().Shape(ui.SegmentedShapeRound)
				entryCol(c, func() {
					ui.Segmented(c, d.seg5, ui.Opts("每日", "每周", "每月")).Shape(ui.SegmentedShapeRound)
					ui.Segmented(c, d.seg3, ui.Opts("小", "中", "大")).Shape(ui.SegmentedShapeRound).Size(ui.Small)
					ui.Segmented(c, d.seg3, ui.Opts("小", "中", "大")).Shape(ui.SegmentedShapeRound).Size(ui.Large)
				}, layout.AlignItems(layout.AlignStart))
			}, layout.Gap(24), layout.AlignItems(layout.AlignStart))
		})
	}})
}
