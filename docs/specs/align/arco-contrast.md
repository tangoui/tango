# Arco 渲染文字对比度复核

参考包为 `@arco-design/web-react@2.66.20`，2026-12-23 核对。版本和校验和见 [Arco 参考包](arco-reference.md)。

Task 9 的渲染检查按原有 1.6:1 门槛测得 654 个低对比度片段。用诊断 overlay 记录每条绘制来源、组件令牌、可访问性节点和像素背景，再以仅修改颜色的主题重绘确认实际令牌。原始失败中有 560 条属于保留的官方用途，其余 94 条已修正。

## DesignDefault 例外

每行的键由主题、Tango 令牌、用途组成，测试须确认原始令牌为官方原值，测量后使用同一页面的颜色标记重绘确认该文字实际读取该令牌。共享全局令牌限制于逐条核对的页面，头像还需匹配背景，暗色自定义黄色头像需匹配图片语义节点。对照使用 `es/` 下的源码路径。

| 主题 | Tango 令牌 | 用途 | 官方出处 | 原始/修正后数量 |
|---|---|---|---|---:|
| arco | TextDisabled | 禁用控件及文字 | `style/theme/global.less` 的 `color-text-4`。详见下节 | 150 + 1 / 151（全量增 1） |
| arco | Calendar.ItemOutColor | 非本月日期 | `calendar/style/token.less`: `calendar-color-cell-text-not-in-view` | 78 / 78 |
| arco | DatePicker.CellOutColor | 非当前视图日期 | `datepicker/style/token.less`: `picker-color-cell-text-not-in-view` | 125 / 125 |
| arco | DatePicker.CellDisabledColor | 禁用日期 | 同上，`datepicker/style/index.less` 的 `cell-disabled` 使用该文字令牌 | 86 / 86 |
| arco | DatePicker.TimeCellDisabledColor | 禁用时间选项 | `timepicker/style/token.less`: `timepicker-color-text-cell_disabled` | 11 / 11 |
| arco | Breadcrumb.SeparatorColor | 面包屑分隔符 | `breadcrumb/style/token.less`: `breadcrumb-color-separator` | 32 / 32 |
| arco | Tag.DisabledColor | 禁用标签文字（Tango 扩展） | `typography/style/token.less`: `typography-text-color-text_disabled`。Arco Tag 无禁用属性，沿用官方禁用文字语义 | 3 / 3 |
| arco | Avatar.Color | 默认头像文字白字叠在 `#c9cdd4` | `avatar/style/token.less`: `avatar-color-text`/`avatar-color-bg` 对应 `color-white`/`color-fill-4` | 72 / 72 |
| arco-dark | TextOnSolid | 自定义黄色 `#ffbf00` 上的头像文字 | `avatar/style/token.less`: `avatar-color-text`，`style/theme/global.less` 中暗色 `color-white` 为白字 90% | 2 / 2 |

共 9 个例外键，初始 560 个片段。全量 gallery 会先执行 FormList 交互，联系人达到上限后添加按钮禁用，额外 1 条使用 `btn-dashed-color-text_disabled`；同一键计入 152 条。白字灰底的 Badge、List、ProList 等页面来自 Avatar，逐条绘制栈已核对。两条暗色黄色背景的 Badge、List 也来自 Avatar。无头 Chromium 使用默认及显式 `style.backgroundColor` 的官方 Avatar 实测，颜色值一致。

### 禁用控件及文字的用途

- Button、Checkbox、Radio、Select、Input、InputTag、Cascader、Collapse、Tree、Tabs、Menu、Pagination、Transfer、Upload 的禁用文本，对应各自 `style/token.less` 的 `*-color-text_disabled` 或等效 `*_disabled` 项。
- Calendar 的禁止选择日期对应 `calendar/style/index.less` 中 `cell-disabled > date-value` 使用 `calendar-color-cell-text-not-in-view`。禁用日期、时间输入框使用 `input-color-text_disabled`，禁用的 Select 占位符使用 `select-color-placeholder_disabled`。
- Typography 禁用文字使用 `typography-text-color-text_disabled`。无对应件的 Tango 禁用控件（Segmented、Hotkey、OTP 等相应扩展）及 Pro 中明确禁用的文本沿用官方禁用语义，具体核对页见测试中 `TextDisabled` 规则。

## 修正的映射

| 用途 | 数量 | 映射 |
|---|---:|---|
| 普通占位符（选择器、日期、时间）和 ColorPicker 无值提示 | 71 | `select-color-placeholder_default/focused`、`input-color-placeholder-text` 为 `color-text-3`。禁用占位符原值继续使用 `color-text-4`。ColorPicker 的无值提示沿用输入占位符语义 |
| 日期周数 | 18 | `datepicker/style/token.less` 的 `picker-color-text-week-list-item` 为 `color-text-2`，Tango 周数列沿用该文本级别 |
| HotkeyInput 占位 | 1 | Tango 特有输入控件，沿用 `input-color-placeholder-text` |
| Steps 等待状态 outlined 序号 | 1 | `steps-circle-color-item-icon-text_wait` 为 `color-text-2`，圆点仍使用 `steps-dot-color-item-bg_wait` |
| Button 黄色预设文字 | 3 | 官方 Button `interface.d.ts` 仅有 default/warning/danger/success 状态。Tango 的 Ant 预设色扩展复用 `PresetTextContrast`，官方语义状态的令牌值照旧 |

原始 654 条中保留官方用途 560 条，修正 94 条。测试 `TestArcoContrastDefaultsRequireToken` 用相同的原始 RGB 分别渲染禁用文字、普通文字和显式色值，只有经颜色标记确认的禁用令牌计入例外。
