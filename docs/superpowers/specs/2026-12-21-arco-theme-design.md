# Tango Arco Design 主题 设计

> 用户 2026-12-21 提出把 Arco Design 加为内置主题，并**定为 Tango 的默认主题**；同意「先写设计，等 Signals 5c 合入 `next` 后再开工」。本文在长期分支 `next` 上写，实现也在 `next` 系列分支上做（Signals v1.0 一起发布）。

## 1. 意图

Tango 现有三套内置主题：Ant Design（默认、参考实现）、Element Plus、shadcn，各有亮暗两种。Arco Design（字节跳动开源，MIT）是国内另一套主流中后台设计系统，视觉比 antd 更轻：主色 arcoblue、默认按钮是灰底、输入框是无边框的灰色填充、圆角更小。加入后，国内中后台用户多一个常用选择，且和 antd 组件体系接近，接入成本可控。

## 2. 目标

- 新增 `theme.Arco(opts ...Option)`，支持 `theme.Dark()`，亮暗两种，加入 `theme.BuiltinThemes()`。
- **Arco 成为默认主题**（§6.5）：应用不指定主题时用 Arco；`tan init` 模板、gallery、站点默认 Arco。
- 全部组件在 Arco 主题下按 Arco 的令牌和组件外观绘制；Arco 有对应组件的，外观与 Arco 一致；Arco 没有的组件（Tango 按 antd 提供的），用 antd 的结构套 Arco 令牌。
- Arco 图标集：`@arco-design/web-react/icon` 全集，接入现有图标风格映射（与 antd、Element、lucide 并列），Arco 主题默认用它。
- gallery、站点主题切换、组件文档的主题示例都能选 Arco。
- `docs/design-baseline.md` 增加 Arco 一行，并有对照记录 `docs/specs/align/arco-*.md`。

## 3. 非目标

- Arco Design Pro 的页面模板（ProLayout 等 Pro 组件在 Arco 主题下沿用 Ant Design Pro v6 的结构，只换 Arco 令牌）。
- Arco 的「主题商店」、设计实验室（Design Lab）自定义主题；只做官方默认亮暗两套，外加 `theme.WithPrimary` 等已有的主色定制选项照常生效。
- 改动 Ant 主题的任何行为（基线规则 4）。Ant Design 仍是组件 API 语义（组件名、属性、交互）的参考实现，Arco 只决定外观。
- 新增只在 Arco 主题下存在的组件或组件 API。

## 4. 反目标

- Arco 主题下出现 antd 外观的「漏网」组件（如输入框仍是 antd 白底描边）而没有登记为偏离。
- 为了 Arco 在组件里大量写 `if Flavor == Arco` 分支：能用令牌表达的差异一律走令牌，只有结构性差异才分支（与 shadcn 的规则一致）。
- 主题切换、首帧、交互帧比 Ant 主题明显变慢（>3%），或 Ant 主题因此变慢。

## 5. 约束

- **基线**：`@arco-design/web-react@2.66.20`（2026-12-21 npm latest；Vue 版 `@arco-design/web-vue@2.59.0` 只作交叉参考），色板算法 `@arco-design/color`（取 web-react 依赖的版本）。令牌取值从包源码读（`npm pack` 解到临时目录；`es/style/theme/*.less` 全局令牌、`es/<组件>/style/token.less` 组件令牌），在 `ui/theme` 注释写对应的 Arco 令牌名。不凭印象估值；未核对的标「依据知识，未核对」。
- **Flavor**：`Flavor` 是只追加的枚举，新增 `StyleArco` 追加在 `StyleShadcn` 之后，`String()` 返回 `"arco"`。零值仍是 `Ant`（兼容）；默认主题的切换改的是「未指定主题时构造哪套」，不改枚举。
- 新公开 API 只有 `theme.Arco`、`theme.StyleArco`、`theme.ArcoIcons()`；API 金样同步。
- 图标：Arco 图标 MIT。npm 包只有编译后的 React 组件（outline、fill、color 三类，共 284 个），从中提取路径；只收 outline 与 fill，不收多色 color 类。Arco 描边是平头尖角，而 `icon.Part.Stroke` 只支持圆头圆角：**生成时把描边转为填充轮廓**，不改 `ui/icon` 公开 API 与绘制路径；代价是 Arco 图标不随主题 `StrokeWidth` 调整，登记为偏离。许可证文本随仓库附上。
- 实现等 Signals 5c 合入后开始（5c 大量改组件文件，避免冲突）。
- 同一时刻只跑一个测试或基准进程。

## 6. 方案

### 6.1 结构（沿用 Element Plus / shadcn 的做法）

- `ui/theme/arco.go`：`Arco(opts ...Option) *Theme`、`arcoCore`，全局令牌（色板、中性色、字号、行高、圆角 `border-radius-small/medium/large`、阴影、间距）。控件高度：Tango 三档 `Small/Middle/Large` 对应 Arco `small 28 / default 32 / large 36`；`Compact()` 在 Arco 下整体降一档（`mini 24 / small 28 / default 32`）。不为 mini 新增尺寸档。
- `ui/theme/arco_palette.go`：移植 `@arco-design/color` 的色板生成（亮色 10 阶、暗色 10 阶的独立算法），用对照测试锁定与 JS 结果逐值一致。
- 组件令牌：在现有 `ui/theme/comp_*.go` 的组件令牌结构里，为 Arco 填值（按组件逐个对照 Arco 的 `token.less`）。
- 组件层分支：只有令牌表达不了的结构差异才在 `ui/*.go` 里按 `StyleArco` 分支，每处注释说明原因。已知候选（实现时核对）：输入类组件的填充式外观（无边框、灰底、聚焦变白底加主色边框）、默认按钮 `secondary` 灰底、Tabs 的 Arco 默认线型/胶囊型差异、Message/Notification 的结构。
- `ui/icon/arco`：图标集生成；`ui/theme/icons.go` 增加 `ArcoIcons()` 与映射。

### 6.2 分批

| 批 | 内容 |
|---|---|
| A | 全局令牌、色板移植（含对照测试）、`theme.Arco` 构造、`BuiltinThemes`、gallery/站点切换入口；基础控件：Button、Input 系、Select 系、Checkbox、Radio、Switch、Tag、Badge |
| B | 数据展示：Table、List、Tree、Descriptions、Card、Collapse、Tabs、Timeline、Statistic、Avatar、Image、Empty |
| C | 反馈与导航：Modal、Drawer、Message、Notification、Popover、Tooltip、Popconfirm、Alert、Progress、Spin、Skeleton、Menu、Dropdown、Pagination、Breadcrumb、Steps |
| B2 | 其余 Arco 有对应件的组件：Slider、Rate、InputNumber、Cascader、TreeSelect、Transfer、Calendar、ColorPicker、Anchor、Carousel、Mention、Affix、BackTop 等（以 web-react 2.66.20 组件清单与 Tango 组件清单求交集为准） |
| D | 日期时间、表单（Form 布局与校验外观）、上传、Pro 组件换令牌、图标集、Tango 特有组件（编辑器、终端、图表、Markdown 等）只换令牌并登记「无对应」 |
| D2 | 文档：中英组件页主题示例、`site/guide/theme`、`docs/design-baseline.md`、`docs/specs/align/arco-*.md`；**在 Signals 5e 合入之后做**（5e 改同一批文档） |
| E | 验收 |

### 6.3 核对方法

- **令牌**：每个令牌值有单元测试对照 Arco 源码数值（同 `ui/theme/align_*_test.go` 的做法）。
- **外观**：为每批组件，用 Arco 官方组件（web-react 2.66.20，本地起一个最小页面，Playwright 无头截图，不占前台）与 Tango gallery 同组件的 Arco 主题渲染并排比对，差异逐项登记在 `docs/specs/align/arco-*.md`；必须偏离的写入 `docs/design-baseline.md` §4。
- **对比度**：沿用现有主题的对比度检查。Arco 源码默认值本身不达标的（如 `color-text-3 #86909C` 白底约 3.2:1、灰底输入框占位字），**保留源码原值**，用现有的 `ContrastStatusDesignDefault` 登记（与 antd 默认值的处理一致）；令牌测试仍逐值对照源码。
- **外观对照范围**：Arco 有对应件的组件全部截图对照；Tango 特有组件只登记一行「无对应，只换令牌」。

### 6.4 验收（批 E）

| 项 | 门槛 |
|---|---|
| 令牌对照测试 | 全部通过 |
| 外观对照 | 每个组件有登记；未登记差异为 0 |
| gallery 全部页面 Arco 亮/暗 | 影子校验、像素自检、对比度全部通过 |
| 性能 | Arco 主题的首帧、主题切换、gallery 交互帧对 Ant 主题 ≤ +3%；Ant 主题自身对起点（批 A 开工前的 `next`）≤ +3%；三端（macOS、win-209、WSL）都测 |
| 默认切换 | 批 E 通过后才把默认主题切到 Arco（单独提交）；切换后 gallery、`tan init` 生成的项目、站点示例全部通过 |
| 四项全量、API 金样、三端 vet | 通过 |

## 7. 已定的决定（主会话）

1. 基线取 React 版 `@arco-design/web-react@2.66.20`（Vue 版只作参考），与 antd 以 React 版为准一致。
2. ProLayout 等 Pro 组件沿用 Ant Design Pro v6 结构，只换令牌；不引入 Arco Pro 页面模板。
3. 包含 Arco 图标集。
4. 结构差异才分支，其余走令牌（同 shadcn 规则）。
5. 实现排在 Signals 5c 合入之后；可与 5a/5b/5d 并行（不碰绘制路径与新 API）；文档批 D2 排在 5e 之后。
6. **Arco 为默认主题**（用户 2026-12-21 决定）。随 Signals v1.0 发布，v1.0 等 Arco 完成。
7. 图标描边在生成时转填充，不改 `ui/icon` API；只收 outline、fill。
8. 尺寸映射：Small/Middle/Large = Arco small/default/large；`Compact()` 降一档。
9. Arco 源码默认值对比度不达标的保留原值并登记，不提亮。

### 6.5 默认主题切换

- 「未指定主题」的入口（`ui` 包取默认主题处、`tan init` 各模板、gallery 默认、站点 playground 默认）统一改为 `theme.Arco()`；暗色默认对应 `theme.Arco(theme.Dark())`。
- 原来依赖默认外观的应用会从 antd 外观变为 Arco：v1.0 更新日志与迁移指南（Signals 5e 的 `site/guide/migrate-v1.md`）写明「要保留原外观，显式使用 `theme.AntDesign()`」。
- 第 6 步迁移五个应用时，各应用自行决定用哪套主题。
- `docs/design-baseline.md` 标题与规则 4 相应改写：Arco 为默认外观，antd 6.7 仍是组件语义与 Ant 主题的基线。

## 8. 留给构建者的部分

- 组件令牌缺省值的组织方式（是否引入 Arco 专用令牌结构，或复用现有字段）。
- 色板算法移植的代码组织。
- 截图对照工具的实现（复用 `site/tools` 的 Playwright 设施优先）。
- 每批内部的组件顺序。
