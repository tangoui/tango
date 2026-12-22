# Tango Arco Design 主题 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 新增内置主题 `theme.Arco`（亮/暗）与 Arco 图标集，全部组件按 Arco 2.66.20 外观绘制，验收后把 Tango 默认主题切到 Arco。

**Architecture:** 沿用 Element Plus 的接入方式：`ui/theme/arco.go` 写 `arcoCore(o options, full bool) *Theme` 填全局令牌，`ui/theme/arco_palette.go` 移植 `@arco-design/color` 色板；组件令牌在现有 `comp_*.go` 的默认值函数里按 `StyleArco` 填值；只有令牌表达不了的结构差异才在 `ui/*.go` 分支。图标用 `internal/cmd/icongen` 新增 `-arco` 输入，生成 `ui/icon/arco`。每批组件先写令牌对照测试（红），再填值（绿），再做无头截图对照并登记差异。

**Tech Stack:** Go 1.27；Node（`npm pack`、Playwright 无头截图，复用 `site/tools`）；`@arco-design/web-react@2.66.20`、`@arco-design/color`（web-react 依赖的版本）。

**Spec:** `docs/superpowers/specs/2026-12-21-arco-theme-design.md`

## Global Constraints

- 基线 `@arco-design/web-react@2.66.20`；Vue 版 `@arco-design/web-vue@2.59.0` 只作交叉参考。令牌取值从包源码读：`es/style/theme/*.less`（全局）、`es/<组件>/style/token.less`（组件），代码注释写 Arco 令牌名；未核对的标「依据知识，未核对」。
- 参考包解到 `/tmp/tango-arco-ref/`（`npm pack` 后解包），不进仓库；`docs/specs/align/arco-*.md` 记录包版本与 sha256。
- `Flavor` 只追加：`StyleArco` 加在 `StyleShadcn` 之后，`String()` 返回 `"arco"`；零值仍是 `Ant`。
- 新公开 API 只有 `theme.Arco(opts ...Option) *Theme`、`theme.StyleArco`、`theme.ArcoIcons() *icon.Style`（与现有 `ElementIcons()` 一致）；`api/` 金样同步更新。
- 尺寸：`ControlHeightSM/ControlHeight/ControlHeightLG = 28/32/36`；`Compact()` 时 `24/28/32`；不新增尺寸档。
- 图标：只收 outline 与 fill（不收 color 类）；描边在生成时转为填充轮廓（平头尖角），不改 `ui/icon` API；Arco 图标不随 `StrokeWidth` 变化，登记偏离；附 MIT 许可证文本到 `ui/icon/arco/LICENSE`。
- 结构差异才分支（每处注释原因），其余走令牌；不改 Ant 主题任何行为（Ant 主题令牌、像素测试必须全部原样通过）。
- Arco 源码默认值对比度不达标的保留原值，用 `ContrastStatusDesignDefault` 登记，不提亮。
- Pro 组件沿用 Ant Design Pro v6 结构，只换令牌；Tango 特有组件只换令牌并登记「无对应」。
- 默认主题切换（`ui/runner.go:150` 等）只在批 E 验收通过后单独提交。
- 文档批 D2 在 Signals 5e 合入 `next` 之后做。
- 提交作者 `tango <903300326@qq.com>`，不加 AI 署名；本机 Go 时段按 agent-progress 轮转规则，`-p 1`，私有 GOCACHE；截图用无头浏览器，不占前台。
- 单提交门禁：gofmt、`go build -p 1 ./...`、三端 vet、`apitxt -check`、`cmd/tan` 独立编译、`ui/theme` 与相关组件定向测试（发布版 + `tango_dev`）；每批结束跑 render、ui、`tango_dev` ui、gallery 四项全量。
- 性能（批 E）：Arco 主题首帧、主题切换、gallery 交互帧对 Ant 主题 ≤ +3%；Ant 主题自身对批 A 开工前的 `next` ≤ +3%；三端测。此前各批不计时，只用计数断言把关（Arco 主题下 gallery 每页节点数、作用域重跑数与 Ant 主题相同或登记原因）。

## Review Focus

1. 用户用 `theme.WithPrimary` 改主色 → Arco 色板按 `@arco-design/color` 生成 10 阶，亮暗都与 JS 输出逐值一致（Task 1 对照测试含 3 个非默认主色）。
2. 输入框聚焦、禁用、错误三态在 Arco 填充式外观下 → 聚焦变白底+主色边框、禁用灰底灰字、错误红边（Task 3 像素/令牌测试逐态覆盖）。
3. 暗色模式下 Arco 的独立暗色色板（不是亮色反转）→ 暗色 10 阶与 JS 一致，组件暗色截图对照（Task 1、每批截图）。
4. Arco 主题与 RTL、`Compact()` 组合 → gallery 影子与像素自检通过，控件高度降一档（Task 2 测试）。
5. 应用不指定主题时的外观在切换前后 → 切换提交前默认仍为 antd、切换后为 Arco，`theme.AntDesign()` 显式指定保持旧外观（Task 9 测试）。

---

### Task 1: 色板移植与参考包

**Files:**
- Create: `ui/theme/arco_palette.go`、`ui/theme/arco_palette_test.go`、`ui/theme/testdata/arco_palette.json`
- Create: `internal/cmd/arcoref/main.go`（可选：从 `/tmp/tango-arco-ref` 用 node 跑 `@arco-design/color` 生成 `testdata/arco_palette.json`；生成结果入库，测试不依赖 node）

**Interfaces:**
- Produces: `func ArcoPalette(primary Color, dark bool) Palette`（返回类型同 `ElementPalette(c Color, dark bool, bg Color) Palette`；Arco 暗色算法不依赖背景色故无 bg 参数；10 阶映射到 `Palette` 现有字段，映射写注释）

- [ ] **Step 1：** `npm pack @arco-design/web-react@2.66.20` 及其依赖的 `@arco-design/color`，解到 `/tmp/tango-arco-ref/`，记录版本与 sha256。
- [ ] **Step 2：写测试** `TestArcoPaletteMatchesJS`：默认 arcoblue `#165DFF`、成功 `#00B42A`、警告 `#FF7D00`、危险 `#F53F3F`，以及 3 个任意主色（如 `#722ED1`、`#14C9C9`、`#F7BA1E`），亮暗各 10 阶与 `testdata/arco_palette.json` 逐值相等。
- [ ] **Step 3：运行** 确认失败（函数未定义）。
- [ ] **Step 4：实现** `ArcoPalette`（亮色、暗色两套算法分别移植）。
- [ ] **Step 5：运行** 通过；**提交** `theme: port the Arco color palette`

### Task 2: 全局令牌与 `theme.Arco`（批 A 前半）

**Files:**
- Create: `ui/theme/arco.go`、`ui/theme/arco_test.go`
- Modify: `ui/theme/theme.go`（`StyleArco`、`String()`）、`ui/theme/contrast.go`（`BuiltinThemes` 追加 `Arco()`、`Arco(Dark())`）、`api/` 金样
- Modify: `examples/ui-gallery`（主题切换加 Arco 选项）、`site/tools/playground`（主题下拉加 Arco）

**Interfaces:**
- Consumes: Task 1 `ArcoPalette`
- Produces: `func Arco(opts ...Option) *Theme`、`func arcoCore(o options, full bool) *Theme`、`StyleArco Flavor`

- [ ] **Step 1：写测试** `TestArcoGlobalTokens`：字号、行高、圆角（`border-radius-small/medium/large`）、阴影、间距、中性色（`color-text-1..4`、`color-fill-1..4`、`color-border-1..4`、`color-bg-1..5`）、控件高度 28/32/36 与 `Compact()` 24/28/32，亮暗逐值对照 `es/style/theme/*.less`，每条注释写 Arco 令牌名；`TestFlavorString` 加 `StyleArco → "arco"`；`TestBuiltinThemes` 包含 Arco 亮暗。
- [ ] **Step 2：写测试** `TestArcoContrastRegistered`：对比度检查中 Arco 不达标项全部带 `ContrastStatusDesignDefault`，无未登记失败。
- [ ] **Step 3：实现**，运行到绿；`go run ./internal/cmd/apitxt` 更新金样后 `-check` 通过。
- [ ] **Step 4：** gallery 与 playground 加 Arco 选项；gallery 全部页面在 Arco 亮暗下影子/像素自检通过（此时组件仍用缺省令牌，外观未对齐属预期）。
- [ ] **Step 5：提交** `theme: add the Arco theme with global tokens`

### Task 3: 批 A 基础控件

**Files:**
- Modify: `ui/theme/comp_button.go`、`comp_input.go`、`comp_select.go`、`comp_checkbox.go`、`comp_radio.go`、`comp_switch.go`、`comp_tag.go`、`comp_badge.go`（按 `StyleArco` 填值）；结构差异处 `ui/button.go`、`ui/input.go`、`ui/select.go`（填充式输入、`secondary` 默认按钮）
- Create: `ui/theme/align_arco_a_test.go`、`docs/specs/align/arco-a.md`
- Create: `site/tools/arco-shots/`（最小 React 页面 + Playwright 无头截图脚本，复用 `site/tools` 依赖）

- [ ] **Step 1：写测试** 每个组件的 Arco 令牌对照（逐值，注释写 `token.less` 名）。
- [ ] **Step 2：实现** 令牌；结构差异按 Review Focus 2 写像素测试（输入框默认/悬停/聚焦/禁用/错误五态，Button primary/secondary/outline/text/dashed）。
- [ ] **Step 3：截图对照**：Arco 官方组件与 gallery 同组件 Arco 主题并排截图，差异逐项写 `docs/specs/align/arco-a.md`（每项：已修/偏离+原因）。
- [ ] **Step 4：** Ant 主题全部令牌与像素测试原样通过；四项全量。
- [ ] **Step 5：提交**（令牌、结构分支、对照记录分开）

### Task 4: 批 B 数据展示

与 Task 3 同一流程，组件：Table、List、Tree、Descriptions、Card、Collapse、Tabs（核对 Arco 默认线型/胶囊型结构差异）、Timeline、Statistic、Avatar、Image、Empty。产出 `align_arco_b_test.go`、`docs/specs/align/arco-b.md`。

### Task 5: 批 C 反馈与导航

同一流程，组件：Modal、Drawer、Message、Notification（核对结构差异）、Popover、Tooltip、Popconfirm、Alert、Progress、Spin、Skeleton、Menu、Dropdown、Pagination、Breadcrumb、Steps。产出 `align_arco_c_test.go`、`docs/specs/align/arco-c.md`。

### Task 6: 批 B2 其余对应件

先生成组件清单交集（web-react 2.66.20 `es/` 目录与 Tango 组件清单），写入 `docs/specs/align/arco-b2.md` 开头；再按同一流程处理（Slider、Rate、InputNumber、Cascader、TreeSelect、Transfer、Calendar、ColorPicker、Anchor、Carousel、Mention、Affix、BackTop 等）。

### Task 7: 批 D 日期表单、Pro、特有组件与图标集

**Files:**
- Modify: `internal/cmd/icongen/main.go`（新增 `-arco DIR` 输入：从编译后的 React 组件提取 outline/fill 路径；描边转填充轮廓，采样校验覆盖一致）
- Create: `ui/icon/arco/icons.go`、`ui/icon/arco/LICENSE`、`ui/icon/arco/doc.go`
- Modify: `ui/theme/icons.go`（`ArcoIcons()` 与风格映射；`arcoCore` 在 `full` 时用它）
- Modify: 日期时间、Form、Upload 相关 `comp_*.go`；Pro 组件与特有组件只换令牌
- Create: `align_arco_d_test.go`、`docs/specs/align/arco-d.md`

- [ ] **Step 1：写测试** `TestArcoIconsComplete`（outline+fill 数量与包内一致，排除 color 类）、`TestArcoIconStrokeOutlined`（抽样 20 个描边图标，转填充后与原 SVG 光栅覆盖率差在阈值内）、`TestArcoIconMapping`（风格映射里每个语义图标在 Arco 集有对应或登记缺失）。
- [ ] **Step 2：实现** 生成器与映射；日期/表单/上传按同一令牌流程；Pro 与特有组件登记「无对应，只换令牌」。
- [ ] **Step 3：** 四项全量；**提交**（图标生成器、生成结果、令牌分开）

### Task 8: 批 D2 文档（Signals 5e 合入后）

- Modify: 中英组件页主题示例、`site/guide/theme`（中英）、`docs/design-baseline.md`（加 Arco 行与偏离 §4）、汇总 `docs/specs/align/arco-*.md` 索引。
- doccheck（5e 的扫描与代码块编译）通过；**提交** `docs: document the Arco theme`

### Task 9: 批 E 验收与默认主题切换

- [ ] **Step 1：** 验收表（设计 §6.4）逐项：令牌对照全过；外观对照未登记差异为 0；gallery 全部页面 Arco 亮暗影子/像素/对比度通过；四项全量、API 金样、三端 vet。
- [ ] **Step 2：** 性能三端测（与 Signals 5f 同批或紧随其后，按当时的计时规则；win-209 不通则停下回报）。
- [ ] **Step 3：写测试** `TestDefaultThemeIsArco`（未指定主题的 Runner 构造 Arco；显式 `theme.AntDesign()` 仍为 antd），先红。
- [ ] **Step 4：切换**：`ui/runner.go` 默认、`cmd/tan/templates` 各模板、gallery 默认、站点 playground 默认改为 `theme.Arco()`（暗色 `theme.Arco(theme.Dark())`）；`docs/design-baseline.md` 标题与规则 4 改写；迁移指南（`site/guide/migrate-v1.md` 中英）与 v1.0 更新日志写明「保留旧外观用 `theme.AntDesign()`」。
- [ ] **Step 5：** gallery、`tan init` 生成项目编译、站点示例、四项全量通过；**单独提交** `theme: make Arco the default theme`
- [ ] **Step 6：** 报告 `/Users/admin/min/outputs/tango-arco/report.md`。
