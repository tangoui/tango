package main

import (
	"fmt"
	"time"

	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/layout"
)

type formDemo struct {
	a         *ui.Signal[string]
	b         *ui.Signal[string]
	c         *ui.Signal[string]
	d         *ui.Signal[string]
	e         *ui.Signal[string]
	pwd       *ui.Signal[string]
	area      *ui.Signal[string]
	sel       *ui.Signal[string]
	sel2      *ui.Signal[string]
	num       *ui.Signal[float64]
	ck1       *ui.Signal[bool]
	ck2       *ui.Signal[bool]
	ck3       *ui.Signal[bool]
	group     *ui.Signal[[]string]
	radio     *ui.Signal[string]
	radio2    *ui.Signal[string]
	sw1       *ui.Signal[bool]
	sw2       *ui.Signal[bool]
	slider    *ui.Signal[float64]
	date      time.Time
	user      *ui.Signal[string]
	email     *ui.Signal[string]
	intro     *ui.Signal[string]
	validated bool
}

// choiceFill holds the demo state of the Checkbox / Radio / Switch
// additions (border, buttons, min/max, any-value switch...).
type choiceFillDemo struct {
	bord1     *ui.Signal[bool]
	bord2     *ui.Signal[bool]
	bord3     *ui.Signal[bool]
	btnCities *ui.Signal[[]string]
	minMax    *ui.Signal[[]string]
	locked    *ui.Signal[[]string]
	radioBord *ui.Signal[string]
	radioDis  *ui.Signal[string]
	mode      *ui.Signal[string]
	level     *ui.Signal[int]
	large     *ui.Signal[bool]
	wide      *ui.Signal[bool]
	ic        *ui.Signal[bool]
	outer     *ui.Signal[bool]
	guard     *ui.Signal[bool]
	async     *ui.Signal[bool]
}

func newChoiceFillDemo() choiceFillDemo {
	return choiceFillDemo{bord1: ui.NewSignal[bool](true), btnCities: ui.NewSignal[[]string]([]string{"上海"}), minMax: ui.NewSignal[[]string]([]string{"Go", "Rust"}), locked: ui.NewSignal[[]string]([]string{"Go"}),
		radioBord: ui.NewSignal[string]("B"), radioDis: ui.NewSignal[string]("A"), mode: ui.NewSignal[string]("auto"), large: ui.NewSignal[bool](true), wide: ui.NewSignal[bool](true), outer: ui.NewSignal[bool](true), async: ui.NewSignal[bool](false), bord2: ui.NewSignal[bool](false), bord3: ui.NewSignal[bool](false), level: ui.NewSignal[int](0), ic: ui.NewSignal[bool](false), guard: ui.NewSignal[bool](false)}
}

func newFormDemo() *formDemo {
	return &formDemo{a: ui.NewSignal[string]("Tango"), d: ui.NewSignal[string]("无效输入"), pwd: ui.NewSignal[string]("secret123"), num: ui.NewSignal[float64](3), ck2: ui.NewSignal[bool](true), group: ui.NewSignal[[]string]([]string{"Go"}), radio: ui.NewSignal[string]("B"), radio2: ui.NewSignal[string]("上海"), sw1: ui.NewSignal[bool](true), slider: ui.NewSignal[float64](40), sel2: ui.NewSignal[string]("杭州"),
		date: time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC), intro: ui.NewSignal[string](""), b: ui.NewSignal[string](""), c: ui.NewSignal[string](""), e: ui.NewSignal[string](""), area: ui.NewSignal[string](""), sel: ui.NewSignal[string](""), ck1: ui.NewSignal[bool](false), ck3: ui.NewSignal[bool](false), sw2: ui.NewSignal[bool](false), user: ui.NewSignal[string](""), email: ui.NewSignal[string]("")}
}

var choiceFill = newChoiceFillDemo()
var fd = newFormDemo()

var (
	selLong     = ui.NewSignal[string]("")
	selLongOpen bool
)

var selLongOpts = func() []ui.Option {
	out := make([]ui.Option, 40)
	for i := range out {
		out[i] = ui.Option{Value: fmt.Sprint(i + 1), Label: fmt.Sprintf("选项 %d", i+1)}
	}
	return out
}()

func init() {
	gallery.Register(gallery.Page{Name: "Input", Title: "Input 输入框", Group: gallery.Form, Order: 1, Render: func(c *ui.Context) {
		ui.Column(c, func() {
			ui.Input(c, fd.a).Placeholder("基本输入框")
			ui.Input(c, fd.b).Placeholder("带前缀图标").Prefix(icon.User).AllowClear()
			ui.Input(c, fd.c).Placeholder("请输入金额").PrefixText("¥").SuffixText("RMB")
			ui.Input(c, fd.pwd).Password().A11yLabel("密码")
			ui.Input(c, fd.d).Status("error").A11yLabel("错误状态")
			ui.Input(c, fd.e).Placeholder("警告状态").Status("warning")
			ui.Input(c, fd.e).Placeholder("禁用状态").Disabled(true)
			ui.TextArea(c, fd.area).Placeholder("多行文本输入").Rows(2).ShowCount().MaxLength(100)
		}, layout.Gap(12))
	}})
	gallery.Register(gallery.Page{Name: "InputNumber", Title: "InputNumber 数字输入框", Group: gallery.Form, Order: 2, Render: func(c *ui.Context) {
		ui.Row(c, func() {
			ui.InputNumber(c, fd.num).Min(1).Max(10).A11yLabel("数量")
			ui.InputNumber(c, fd.slider).Width(120).Precision(1).Step(0.5).A11yLabel("比例")
			ui.InputNumber(c, fd.num).Disabled(true).A11yLabel("数量（禁用）")
		}, layout.Gap(12), layout.Middle())
	}})
	gallery.Register(gallery.Page{Name: "Select", Title: "Select 选择器", Group: gallery.Form, Order: 3, Render: func(c *ui.Context) {
		ui.Row(c, func() {
			// Variant: the four frame looks; Prefix / SuffixIcon decorate
			// the frame.
			ui.Select(c, fd.sel2, ui.Opts("北京", "上海", "杭州")).Prefix(icon.Global).PrefixText("城市").SuffixIcon(icon.Search).Width(200).A11yLabel("城市（前缀）")
			ui.Select(c, fd.sel2, ui.Opts("北京", "上海", "杭州")).Variant(ui.FieldOutlined).Width(130).A11yLabel("outlined")
			ui.Select(c, fd.sel2, ui.Opts("北京", "上海", "杭州")).Variant(ui.FieldFilled).Width(130).A11yLabel("filled")
			ui.Select(c, fd.sel2, ui.Opts("北京", "上海", "杭州")).Variant(ui.FieldBorderless).Width(130).A11yLabel("borderless")
			ui.Select(c, fd.sel2, ui.Opts("北京", "上海", "杭州")).Variant(ui.FieldUnderlined).Width(130).A11yLabel("underlined")
		}, layout.Gap(12), layout.WrapItems())
		ui.Gap(c, 12)
		ui.Row(c, func() {
			ui.Select(c, fd.sel, ui.Opts("北京", "上海", "杭州", "深圳")).Placeholder("请选择城市").Width(180)
			ui.Select(c, fd.sel2, ui.Opts("北京", "上海", "杭州", "深圳")).Searchable().AllowClear().Width(180).A11yLabel("城市（可搜索）")
			ui.Select(c, fd.sel, ui.Opts("A")).Placeholder("禁用").Disabled(true).Width(140)
			long := ui.Select(c, selLong, selLongOpts).Placeholder("长列表（40 项）").Width(180)
			if selLongOpen {
				long.Open()
			}
		}, layout.Gap(12), layout.WrapItems())
	}, Height: 480, Setup: func(d *ui.Driver) {
		// Open the long list with a value far down: the list scrolls inside
		// its 256px height to show the selected option.
		selLong.Set("16")
		selLongOpen = true
		d.Settle()
	}})
	gallery.Register(gallery.Page{Name: "Checkbox", Title: "Checkbox 多选框 / Radio 单选框", Group: gallery.Form, Order: 4, Render: func(c *ui.Context) {
		row(c, func() {
			ui.Checkbox(c, "未选中", fd.ck1)
			ui.Checkbox(c, "已选中", fd.ck2)
			ui.Checkbox(c, "半选", fd.ck3).Indeterminate(true)
			ui.Checkbox(c, "禁用", fd.ck2).Disabled(true)
		})
		ui.CheckboxGroup(c, fd.group, ui.Opts("Go", "Rust", "TypeScript", "Swift"))
		ui.Column(c, func() {}, layout.H(12))
		cf := &choiceFill
		row(c, func() {
			ui.Checkbox(c, "带边框", cf.bord1).Border()
			ui.Checkbox(c, "带边框未选", cf.bord2).Border()
			ui.Checkbox(c, "小号边框", cf.bord3).Border().Size(ui.Small)
			ui.Checkbox(c, "禁用边框", cf.bord1).Border().Disabled(true)
		})
		row(c, func() {
			ui.CheckboxGroup(c, cf.btnCities, ui.Opts("北京", "上海", "广州", "深圳")).Buttons().A11yLabel("城市（按钮样式）")
			ui.CheckboxGroup(c, cf.btnCities, ui.Opts("北京", "上海", "广州")).Buttons().Size(ui.Small).A11yLabel("城市（小号按钮）")
		})
		row(c, func() {
			ui.Text(c, "至少 1 项、至多 2 项：").Secondary()
			ui.CheckboxGroup(c, cf.minMax, ui.Opts("Go", "Rust", "Zig", "C")).Min(1).Max(2).A11yLabel("语言（1–2 项）")
		})
		row(c, func() {
			ui.Text(c, "整组禁用：").Secondary()
			ui.CheckboxGroup(c, cf.locked, ui.Opts("Go", "Rust")).Disabled(true).A11yLabel("语言（禁用）")
		})
		ui.RadioGroup(c, fd.radio, []ui.Option{{Label: "选项 A", Value: "A"}, {Label: "选项 B", Value: "B"}, {Label: "选项 C", Value: "C"}, {Label: "禁用", Value: "D", Disabled: true}})
		ui.Column(c, func() {}, layout.H(12))
		row(c, func() {
			ui.RadioGroup(c, fd.radio2, ui.Opts("北京", "上海", "广州", "深圳")).Buttons()
			ui.RadioGroup(c, fd.radio2, ui.Opts("北京", "上海", "广州")).Solid()
		})
		row(c, func() {
			ui.RadioGroup(c, cf.radioBord, []ui.Option{{Label: "选项 A", Value: "A"}, {Label: "选项 B", Value: "B"}, {Label: "禁用", Value: "C", Disabled: true}}).Border().A11yLabel("带边框单选")
			ui.RadioGroup(c, cf.radioDis, ui.Opts("A", "B")).Disabled(true).A11yLabel("整组禁用")
			ui.RadioGroup(c, cf.radioDis, ui.Opts("A", "B")).Buttons().Disabled(true).A11yLabel("整组禁用（按钮）")
		})
	}})
	gallery.Register(gallery.Page{Name: "Switch", Title: "Switch 开关 / Slider 滑动输入条", Group: gallery.Form, Order: 5, Render: func(c *ui.Context) {
		row(c, func() {
			ui.Switch(c, fd.sw1).A11yLabel("通知")
			ui.Switch(c, fd.sw2).A11yLabel("自动更新")
			ui.Switch(c, fd.sw1).Texts("开", "关").A11yLabel("通知（带文字）")
			ui.Switch(c, fd.sw1).Small().A11yLabel("通知（小号）")
			ui.Switch(c, fd.sw1).Loading(true).A11yLabel("同步")
			ui.Switch(c, fd.sw2).Disabled(true).A11yLabel("自动更新（禁用）")
		})
		cf := &choiceFill
		row(c, func() {
			ui.Switch(c, cf.large).Large().A11yLabel("通知（大号）")
			ui.Switch(c, cf.large).Large().Texts("开启", "关闭").A11yLabel("通知（大号带文字）")
			ui.Switch(c, cf.wide).Width(72).A11yLabel("通知（宽 72）")
			ui.Switch(c, cf.ic).Icons(icon.Check, icon.Close).A11yLabel("通知（图标）")
			ui.Switch(c, cf.outer).OuterTexts("按年付费", "按月付费").A11yLabel("付费周期")
		})
		row(c, func() {
			ui.SwitchValue(c, cf.mode, "manual", "auto").A11yLabel("模式")
			ui.TextOf(c, func() string { return "值：" + cf.mode.Get(c) }).Secondary()
			ui.SwitchValue(c, cf.level, 100, 0).A11yLabel("级别")
			ui.Textf(c, "值：%d", cf.level).Secondary()
			ui.Switch(c, cf.guard).BeforeChange(func(next bool) bool { return !next }).A11yLabel("只能关闭")
			// The async check runs elsewhere; the switch shows loading until done.
			ui.Switch(c, cf.async).BeforeChangeAsync(func(next bool, done func(bool)) {
				go func() { time.Sleep(time.Second); done(true) }()
			}).A11yLabel("确认后切换")
		})
		ui.Slider(c, fd.slider, 0, 100).Layout(layout.MaxW(360)).A11yLabel("音量")
	}})
	gallery.Register(gallery.Page{Name: "Form", Title: "Form 表单", Group: gallery.Form, Order: 7, Render: func(c *ui.Context) {
		f := ui.Form(c).LabelWidth(90)
		f.Body(func() {
			f.Item("用户名").Rules(fd.user, ui.Required("请输入用户名"), ui.MinLen(3, "用户名至少 3 个字符")).Body(func() {
				ui.Input(c, fd.user).Placeholder("请输入用户名")
			})
			f.Item("邮箱").Rules(fd.email, ui.Required("请输入邮箱"), ui.Email("邮箱格式不正确")).Body(func() {
				ui.Input(c, fd.email).Placeholder("name@example.com")
			})
			f.Item("城市").Body(func() { ui.Select(c, fd.sel2, ui.Opts("北京", "上海", "杭州")) })
			f.Item("简介").Help("不超过 100 字").Body(func() { ui.TextArea(c, fd.intro).Rows(2) })
			f.Item("").NoLabel().Body(func() {
				ui.Row(c, func() {
					if ui.Button(c, "提交").Primary().Clicked() {
						f.Validate()
					}
					if ui.Button(c, "重置").Clicked() {
						f.ResetValidation()
					}
				}, layout.Gap(8))
			})
			if !fd.validated {
				fd.validated = true
				f.Validate()
			}
		})
	}})
}
