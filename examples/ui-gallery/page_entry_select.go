package main

import (
	"strings"

	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/layout"
)

var (
	selAC1   = ui.NewSignal[string]("")
	selAC2   = ui.NewSignal[string]("杭")
	selAC3   = ui.NewSignal[string]("")
	selAC4   = ui.NewSignal[string]("无效地址")
	selMT1   = ui.NewSignal[string]("你好 @")
	selMT2   = ui.NewSignal[string]("请 @李雷 审阅一下")
	selMT3   = ui.NewSignal[string]("")
	selAC5   = ui.NewSignal[string]("西")
	selMT4   = ui.NewSignal[string]("抄送 @韩")
	selTags1 = ui.NewSignal[[]string]([]string{"Go", "Rust", "TypeScript"})
	selTags2 = ui.NewSignal[[]string]([]string{"前端", "后端", "测试", "运维", "产品"})
	selTags3 = ui.NewSignal[[]string](nil)
	selTags4 = ui.NewSignal[[]string]([]string{"北京", "上海"})
	selTags5 = ui.NewSignal[[]string]([]string{"第一", "第二", "第三"})
	selMS1   = ui.NewSignal[[]string]([]string{"bj", "sh"})
	selMS2   = ui.NewSignal[[]string]([]string{"bj", "sh", "gz", "sz", "hz"})
	selMS3   = ui.NewSignal[[]string]([]string{"bj"})
	selMS4   = ui.NewSignal[[]string](nil)
	selCas1  = ui.NewSignal[[]string]([]string{"zj", "hz", "xh"})
	selCas2  = ui.NewSignal[[]string](nil)
	selCas3  = ui.NewSignal[[]string](nil)
	selCasM  = ui.NewSignal[[][]string]([][]string{{"zj", "hz", "xh"}, {"zj", "hz", "gs"}, {"zj", "nb", "hs"}})
	selCasS  = ui.NewSignal[[]string](nil)
	selCasP  = ui.NewSignal[[]string]([]string{"js", "nj", "gl"})
	selCasPM = ui.NewSignal[[][]string]([][]string{{"zj", "nb", "hs"}})
	selAC6   = ui.NewSignal[string]("")
	selAC7   = ui.NewSignal[string]("Wall Street")
	selMT5   = ui.NewSignal[string]("请 @李雷 和 @Lucy 看看 ")
	selMT6   = ui.NewSignal[string]("变体示例")
	selMS5   = ui.NewSignal[[]string]([]string{"bj", "sh"})
	selCas4  = ui.NewSignal[[]string]([]string{"zj", "hz", "xh"})
	selCas5  = ui.NewSignal[[]string](nil)
)

var selCities = []ui.Option{
	{Label: "北京", Value: "bj"}, {Label: "上海", Value: "sh"}, {Label: "广州", Value: "gz"},
	{Label: "深圳", Value: "sz"}, {Label: "杭州", Value: "hz"}, {Label: "成都", Value: "cd", Disabled: true},
	{Label: "南京", Value: "nj"}, {Label: "武汉", Value: "wh"},
}

var selUsers = []ui.Option{
	{Label: "李雷", Value: "李雷"}, {Label: "韩梅梅", Value: "韩梅梅"}, {Label: "Lucy", Value: "Lucy"}, {Label: "Lily", Value: "Lily"},
}

var selRegions = []ui.CascaderOption{
	{Label: "浙江", Value: "zj", Children: []ui.CascaderOption{
		{Label: "杭州", Value: "hz", Children: []ui.CascaderOption{{Label: "西湖区", Value: "xh"}, {Label: "拱墅区", Value: "gs"}, {Label: "滨江区", Value: "bj"}}},
		{Label: "宁波", Value: "nb", Children: []ui.CascaderOption{{Label: "海曙区", Value: "hs"}, {Label: "江北区", Value: "jb"}}},
		{Label: "温州", Value: "wz", Disabled: true},
	}},
	{Label: "江苏", Value: "js", Children: []ui.CascaderOption{
		{Label: "南京", Value: "nj", Children: []ui.CascaderOption{{Label: "玄武区", Value: "xw"}, {Label: "鼓楼区", Value: "gl"}}},
		{Label: "苏州", Value: "su", Children: []ui.CascaderOption{{Label: "姑苏区", Value: "gsu"}}},
	}},
	{Label: "北京", Value: "bjs"},
}

func selDemo(c *ui.Context, label string, fn func()) {
	ui.Column(c, func() {
		ui.Text(c, label).Tertiary()
		fn()
	}, layout.Gap(8), layout.W(260))
}

func init() {
	entryPage(gallery.Page{Name: "AutoComplete", Title: "AutoComplete 自动完成", Order: 60, Height: 600,
		Render: func(c *ui.Context) {
			entryRow(c, func() {
				selDemo(c, "基本（输入以过滤）", func() {
					ui.AutoComplete(c, selAC1, ui.Opts("Downing Street", "Wall Street", "Baker Street")).Placeholder("请输入地址").AllowClear()
				})
				selDemo(c, "带前缀 / 错误状态", func() {
					ui.AutoComplete(c, selAC4, nil).Prefix(icon.Search).Status("error").A11yLabel("搜索")
				})
				selDemo(c, "禁用", func() {
					ui.AutoComplete(c, selAC3, nil).Placeholder("禁用状态").Disabled(true)
				})
			})
			ui.Gap(c, 24)
			entryRow(c, func() {
				selDemo(c, "展开：高亮匹配", func() {
					ui.AutoComplete(c, selAC2, ui.Opts("杭州西湖", "杭州滨江", "余杭未来科技城", "上海浦东")).Highlight().Open().A11yLabel("地点")
				})
				selDemo(c, "动态建议（邮箱后缀）", func() {
					ui.AutoComplete(c, selAC3, nil).Placeholder("输入用户名").Source(func(q string) []ui.Option {
						if q == "" {
							return nil
						}
						return ui.Opts(q+"@qq.com", q+"@163.com", q+"@gmail.com")
					})
				})
				selDemo(c, "远程搜索（防抖 + 加载中）", func() {
					// Remote runs after the debounce; fetch in the background,
					// then pass the results and Loading(false).
					ui.AutoComplete(c, selAC5, nil).Remote(func(string) {}).Loading(true).Open().A11yLabel("远程地点")
				})
			})
			ui.Gap(c, 150)
			entryRow(c, func() {
				selDemo(c, "聚焦即弹出（TriggerOnFocus）", func() {
					ui.AutoComplete(c, selAC6, ui.Opts("Downing Street", "Wall Street", "Baker Street")).TriggerOnFocus().Placeholder("点击输入框即显示建议")
				})
				selDemo(c, "变体：filled / underlined", func() {
					ui.AutoComplete(c, selAC7, nil).Variant(ui.FieldFilled).A11yLabel("地址（filled）")
					ui.AutoComplete(c, selAC7, nil).Variant(ui.FieldUnderlined).A11yLabel("地址（underlined）")
				})
			})
		}})
	entryPage(gallery.Page{Name: "Mentions", Title: "Mentions 提及", Order: 61, Height: 640,
		Render: func(c *ui.Context) {
			entryRow(c, func() {
				selDemo(c, "输入 @ 弹出候选", func() {
					ui.Mentions(c, selMT1, selUsers).Open().A11yLabel("评论")
				})
				selDemo(c, "多行 / # 话题", func() {
					ui.Mentions(c, selMT2, selUsers).Prefix("@", "#").Rows(3).A11yLabel("多行评论")
				})
				selDemo(c, "错误 / 禁用", func() {
					ui.Mentions(c, selMT3, selUsers).Placeholder("请输入评论").Status("error")
					ui.Mentions(c, selMT3, selUsers).Placeholder("禁用状态").Disabled(true)
				})
			})
			ui.Gap(c, 150)
			entryRow(c, func() {
				selDemo(c, "远程联想（Remote + 加载中）", func() {
					// Remote receives the trigger prefix and the typed query.
					ui.Mentions(c, selMT4, nil).Remote(func(prefix, query string) {}).Loading(true).Open().A11yLabel("远程评论")
				})
				selDemo(c, "可清空、整体删除提及", func() {
					// Backspace right after "@Lucy " removes the whole mention.
					ui.Mentions(c, selMT5, selUsers).AllowClear().Whole().Rows(2).A11yLabel("可清空评论")
				})
				selDemo(c, "变体：filled / borderless / underlined", func() {
					ui.Mentions(c, selMT6, selUsers).Variant(ui.FieldFilled).A11yLabel("评论（filled）")
					ui.Mentions(c, selMT6, selUsers).Variant(ui.FieldBorderless).A11yLabel("评论（borderless）")
					ui.Mentions(c, selMT6, selUsers).Variant(ui.FieldUnderlined).A11yLabel("评论（underlined）")
				})
			})
		}})
	entryPage(gallery.Page{Name: "InputTag", Title: "InputTag 标签输入", Order: 62,
		Render: func(c *ui.Context) {
			entryRow(c, func() {
				selDemo(c, "回车或逗号添加，可关闭", func() {
					ui.InputTag(c, selTags1).Placeholder("请输入标签").AllowClear()
				})
				selDemo(c, "最多显示 2 个", func() {
					ui.InputTag(c, selTags2).MaxTagCount(2).A11yLabel("标签")
				})
				selDemo(c, "空 / 错误 / 禁用", func() {
					ui.InputTag(c, selTags3).Placeholder("最多 3 个标签").MaxTags(3)
					ui.InputTag(c, selTags3).Placeholder("错误状态").Status("error")
					ui.InputTag(c, selTags1).Disabled(true).A11yLabel("标签（禁用）")
				})
			})
			ui.Gap(c, 16)
			entryRow(c, func() {
				selDemo(c, "尺寸：小 / 大", func() {
					ui.InputTag(c, selTags1).Size(ui.Small).A11yLabel("标签（小）")
					ui.InputTag(c, selTags1).Size(ui.Large).A11yLabel("标签（大）")
				})
				selDemo(c, "自定义分隔符（分号或空格）", func() {
					ui.InputTag(c, selTags4).Separators(";", " ").Placeholder("输入后按分号或空格")
				})
				selDemo(c, "拖动标签排序 / 失焦保存", func() {
					ui.InputTag(c, selTags5).Draggable().SaveOnBlur().A11yLabel("可排序标签")
				})
			})
		}})
	entryPage(gallery.Page{Name: "MultiSelect", Title: "Select 多选（标签折叠）", Order: 63, Height: 560,
		Render: func(c *ui.Context) {
			entryRow(c, func() {
				selDemo(c, "多选（可清空）", func() {
					ui.MultiSelect(c, selMS1, selCities).Placeholder("请选择城市").AllowClear()
				})
				selDemo(c, "maxTagCount = 2", func() {
					ui.MultiSelect(c, selMS2, selCities).MaxTagCount(2).A11yLabel("城市")
				})
				selDemo(c, "错误 / 禁用", func() {
					ui.MultiSelect(c, selMS4, selCities).Placeholder("请至少选择一项").Status("error")
					ui.MultiSelect(c, selMS3, selCities).Disabled(true).A11yLabel("城市（禁用）")
				})
			})
			ui.Gap(c, 24)
			entryRow(c, func() {
				selDemo(c, "展开：可搜索，选中项右侧打勾", func() {
					ui.MultiSelect(c, selMS3, selCities).Searchable().Open().A11yLabel("搜索城市")
				})
				selDemo(c, "小尺寸 / 大尺寸", func() {
					ui.MultiSelect(c, selMS1, selCities).Size(ui.Small).A11yLabel("城市（小）")
					ui.MultiSelect(c, selMS1, selCities).Size(ui.Large).A11yLabel("城市（大）")
				})
				selDemo(c, "变体 / 前缀 / 后缀图标", func() {
					ui.MultiSelect(c, selMS5, selCities).Variant(ui.FieldFilled).A11yLabel("城市（filled）")
					ui.MultiSelect(c, selMS5, selCities).Variant(ui.FieldUnderlined).A11yLabel("城市（underlined）")
					ui.MultiSelect(c, selMS5, selCities).PrefixText("城市").SuffixIcon(icon.Search).A11yLabel("城市（前缀）")
				})
			})
		}})
	entryPage(gallery.Page{Name: "Cascader", Title: "Cascader 级联选择", Order: 64, Width: 1480, Height: 1760,
		Render: func(c *ui.Context) {
			entryRow(c, func() {
				selDemo(c, "基本（显示完整路径）", func() {
					ui.Cascader(c, selCas1, selRegions).AllowClear().A11yLabel("地区")
				})
				selDemo(c, "可搜索", func() {
					ui.Cascader(c, selCasS, selRegions).Placeholder("搜索地区").Searchable()
				})
				selDemo(c, "错误 / 禁用", func() {
					ui.Cascader(c, selCas3, selRegions).Placeholder("请选择地区").Status("error")
					ui.Cascader(c, selCas1, selRegions).Disabled(true).A11yLabel("地区（禁用）")
				})
			})
			ui.Gap(c, 24)
			entryRow(c, func() {
				selDemo(c, "展开：单选", func() {
					ui.Cascader(c, selCas2, selRegions).Placeholder("请选择").Open().Expand("zj", "hz")
				})
				ui.Gap(c, 330)
				selDemo(c, "多选：复选框与半选", func() {
					ui.Cascader(c, selCas3, selRegions).A11yLabel("多选地区").Multiple(selCasM).MaxTagCount(2).Open().Expand("zj", "hz")
				})
			})
			ui.Gap(c, 200)
			selDemo(c, "搜索：输入“区”过滤完整路径", func() {
				ui.Cascader(c, selCasS, selRegions).Placeholder("输入关键字搜索").Searchable()
			})
			ui.Gap(c, 220)
			entryRow(c, func() {
				selDemo(c, "CascaderPanel 内嵌面板（单选，可选任意级）", func() {
					ui.CascaderPanel(c, selCasP, selRegions).ChangeOnSelect().A11yLabel("内嵌地区")
					ui.Text(c, "已选："+strings.Join(selCasP.Get(c), " / ")).Secondary()
				})
				selDemo(c, "CascaderPanel 多选", func() {
					ui.CascaderPanel(c, nil, selRegions).Multiple(selCasPM).A11yLabel("内嵌多选地区")
				})
			})
			ui.Gap(c, 24)
			entryRow(c, func() {
				selDemo(c, "DisplayRender：只显示最后一级", func() {
					ui.Cascader(c, selCas4, selRegions).DisplayRender(func(ls []string, _ []ui.CascaderOption) string {
						return ls[len(ls)-1]
					}).A11yLabel("地区（末级）")
				})
				selDemo(c, "变体：filled / borderless / underlined", func() {
					ui.Cascader(c, selCas4, selRegions).Variant(ui.FieldFilled).A11yLabel("地区（filled）")
					ui.Cascader(c, selCas4, selRegions).Variant(ui.FieldBorderless).A11yLabel("地区（borderless）")
					ui.Cascader(c, selCas4, selRegions).Variant(ui.FieldUnderlined).A11yLabel("地区（underlined）")
				})
				selDemo(c, "FilterMethod：按末级编码前缀搜索（输入 x）", func() {
					ui.Cascader(c, selCas5, selRegions).Placeholder("按编码搜索").FilterMethod(func(q string, p []ui.CascaderOption) bool {
						return strings.HasPrefix(p[len(p)-1].Value, q)
					})
				})
			})
			ui.Gap(c, 120)
		},
		Setup: func(d *ui.Driver) {
			d.ClickLabel("输入关键字搜索")
			d.Type("区")
		}})
}
