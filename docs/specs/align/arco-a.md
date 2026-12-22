# Arco 对齐 · 基础控件

参考 React 2.66.20 的 `es/<组件>/style/token.less` 及包内编译 CSS。亮暗均由无头 Chromium 截取 React 组件，再与当前分支的 Tango gallery CPU 截图并排显示。包版本及校验和见 [Arco 参考包](arco-reference.md)。

| 组件 | 已对齐 | 差异 |
| --- | --- | --- |
| Button | 默认 secondary 灰底，primary／outline／text／dashed 的填充和边框，小圆角，默认高度与水平间距 | Tango 的 Link、Ghost 和颜色组合保留原 API。连组、仅图标、加载动画沿用 Tango 的绘制。 |
| Input | 浅色填充、悬停填充、聚焦容器色及主色边框，禁用填充和字号。失焦错误使用 danger-light-1，聚焦错误使用 danger-6 边框。 | 输入附加项及计数器沿用 Tango 的布局和图标。 |
| Select | 与 Input 一致的闭合态填充、聚焦底色和边框，菜单选项高度、选项字重、弹层阴影及小圆角 | 多选标签、箭头、虚拟滚动实现沿用 Tango。弹层按 Tango 的锚点位置打开，React 的截图库使用闭合示例。 |
| Checkbox | 14 px 方框、2 px 圆角、浅灰边框和选中蓝底 | Tango 的共用绘制使用 1 px 边框和原有禁用标记，React 用 2 px 边框，禁用且已选择用淡主色填充。 |
| Radio | 14 px 外圆、4 px 内点和默认主色 | Tango 的共用绘制使用 1 px 环及灰色禁用态，React 用 2 px 环，禁用且选中用淡主色。 |
| Switch | 默认 40×24 px 和 16 px 滑块，小号 28×16 px 和 12 px 滑块，关闭色及无滑块阴影 | Tango 的 Large 复用同一默认尺寸。共用绘制的加载、禁用态和附加文字保持现有行为。 |
| Tag | 默认／小／大高度及圆角，默认底色、内距和关闭符号颜色 | Arco 的 medium 独立档对应 28 px，Tango 保留三档。彩色预设继续通过 Tango 标签的配色 API。 |
| Badge | 20 px 计数、6 px 内距和点、12 px 半粗字、默认计数与状态色 | Demo 的徽标锚点及附加头像为 Tango 示例内容。Ribbon 保留 Tango 结构，React 参考包无对应变体。 |

并排图的左右两栏使用各自的示例内容、周边留白和系统字体。Tango 控件图标在批 D 接入 Arco 图标之前沿用现有图标。截图命令见 [对照脚本](../../../site/tools/arco-shots/basic.mjs)。逐像素断言覆盖 Input 状态及 Button 变体。
