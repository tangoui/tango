# Tango Signals 5b：图层覆盖 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让 gallery 可滚动页面的滚动内容尽量走图层平移（未登记而退回重画的比例 ≤ 5%），并让圆角滚动视口也能升图层且像素与平面路径一致。

**Architecture:** 现有 `scrollPaintRegistered`（`ui/paint_layer_registry.go`）只认 Box/Label/滚动条三种内置绘制与 `node.translationInvariantPaint` 标记（目前仅 `table_body.go` 两处）。5b 先用计数夹具量出「因未登记退回」的分布，再逐组件审计并登记；登记由开发版随机平移校验兜底。圆角视口目前在 `paint_layer.go` 的候选循环里直接拒绝（`f.rounded++`），5b 给图层加圆角裁剪，各渲染器合成时用与平面路径相同的覆盖率函数。

**Tech Stack:** Go 1.27，`ui`、`ui/paint`、`internal/render/gpu`（Metal / D3D11 / GL），quartz 后端。

**Spec:** `docs/superpowers/specs/2026-12-21-signals-step5-components-design.md` §6.3、§7、§8。

## Global Constraints

- 正确性优先：不能证明平移不变的绘制函数保持未登记。
- 登记的函数在开发版随机平移下绘制命令逐位一致（除整体平移外）。
- 目标：gallery 可滚动页面中，滚动内容因未登记而退回重画的比例 ≤ 5%；剩余项列清单和原因。
- 圆角视口：图层合成与平面绘制的像素差回到渲染器现有容差内（CPU 逐字节）；做不到的后端保持不升图层，报告说明。
- 不改公开 API（`api/stable`、`api/go` 金样不变），除非先停下回报。
- 第 5 步不做计时：性能只用计数断言、像素对照、影子校验；墙钟统一在 5f。
- 提交作者 `tango <903300326@qq.com>`，不加 AI 署名；本机同一时刻一个 Go 测试进程，`-p 1`，私有 GOCACHE；01:00–07:00 Tango 独占时段；win-209 恢复前，四项全量在本机跑。
- 单提交门禁：gofmt、`go build -p 1 ./...`、三端 vet、`apitxt -check`、`cmd/tan` 独立编译、相关定向（发布版 + `tango_dev`，影子/纯度为空）；每个 Task 结束跑一次 render、ui、`tango_dev` ui、gallery 四项全量。

## Review Focus

1. 登记的绘制函数读了 `vis`、窗口绝对坐标、`c.now`、指针位置或主题外部状态 → 随机平移校验必须抓到（Task 1 的校验覆盖每个登记项）。
2. 子像素滚动偏移（DPI 1.25/1.5）下圆角边缘 → 图层合成与平面路径同一覆盖率，CPU 逐字节（Task 3 用 1.0/1.25/1.5/2.0 四档）。
3. 圆角视口嵌套在另一个滚动图层、或带不透明度/变换的祖先 → 仍拒绝升图层，结果与现在一致（Task 3 测试）。
4. 圆角视口在 RTL 与暗色主题下 → 像素对照通过（Task 3 夹具覆盖 RTL 变体）。
5. 应用自定义 `Paint` 回调替换内置绘制 → 不被误判为已登记（Task 2 用方法值身份判断，测试覆盖替换场景）。

---

### Task 1: 退回计数夹具与平移校验

**Files:**
- Create: `ui/paint_layer_coverage.go`（不导出计数：`scrollFallbacks` 按节点种类/绘制函数代码地址汇总）
- Create: `examples/ui-gallery/scroll_coverage_test.go`
- Create: `ui/paint_translate_dev.go`（`//go:build tango_dev`）、`ui/paint_translate_dev_test.go`

**Interfaces:**
- Produces: `func (r *Runner) scrollCoverage() scrollCoverageStats`，`scrollCoverageStats{Layered, Fallback int; ByPainter map[string]int}`（键为 `runtime.FuncForPC` 名）；开发版 `verifyTranslationInvariant(n *node)`：对登记节点以两组随机平移（整数与非整数）各重录一次，比较命令序列（平移归一后）逐位一致，不一致即 `reportDev`。

- [ ] **Step 1：写测试** `TestGalleryScrollCoverage`：遍历 gallery 中有滚动范围的页面（含 RTL/暗色/缩放变体），每页滚动 8 次，汇总 `Fallback/(Layered+Fallback)`；本步只写出逐页表（`t.Log` + 写到 `$TANGO_COVERAGE_OUT`），断言暂为「计数非负且每页可滚动」，阈值断言在 Task 2 末打开。
- [ ] **Step 2：写测试** `TestTranslationInvariantDevGuard`（`tango_dev`）：手工登记一个读 `c.Rect().X` 绝对值的坏绘制函数，断言开发版报告 1 条；登记 Box/Label 不报告。
- [ ] **Step 3：实现** 计数与开发版校验；校验挂在 `scrollPaintRegistered` 返回 true 的节点上，每节点每次登记变化只校验一次。
- [ ] **Step 4：运行** `go test -p 1 -run 'GalleryScrollCoverage' ./examples/ui-gallery/ -v` 产出基线表，存 `outputs/tango-signals-5b/coverage-before.tsv`；`go test -tags tango_dev -run TranslationInvariantDevGuard ./ui/`。
- [ ] **Step 5：提交** `test(ui): count scroll layer fallbacks and guard translation registration`

### Task 2: 审计并登记绘制函数

**Files:**
- Modify: `ui/paint_layer_registry.go`（登记表）、按基线表排名靠前的组件文件（预计 `select`、`list`、`menu`、`tree`、`table_*`、`card`、`tag`、`avatar`、`icon`、`divider`、`descriptions`、`timeline` 等）
- Test: `ui/paint_layer_registry_test.go`、`examples/ui-gallery/scroll_coverage_test.go`

**Interfaces:**
- Consumes: Task 1 的 `scrollCoverage`、`verifyTranslationInvariant`
- Produces: 内部登记入口 `func (b B) translationInvariant() B`（只设 `n.translationInvariantPaint`，组件在确认绘制只用局部坐标时调用）；方法值登记沿用 `appendOnlyPainter(fn, code)` 形式，新增代码地址常量放 `paint_layer_registry.go`。

- [ ] **Step 1：按基线表从大到小审计**：每个绘制函数逐行确认只读节点局部矩形、主题令牌、组件自身信号；读 `vis`、绝对坐标、`c.now`（时钟动画）、指针的不登记，能改成局部坐标的改掉（改动单独提交）。
- [ ] **Step 2：写测试** 每个新登记项在 `TestPaintRegistryTranslation` 表里加一行：渲染该组件、随机平移两次、命令逐位一致；另加 `TestRegistryIgnoresReplacedPaint`：应用用自定义 `Paint` 替换内置 Label 绘制后不算登记。
- [ ] **Step 3：登记**，按组件族分组提交，每组带 gallery 像素对照与 `tango_dev` 校验为空。
- [ ] **Step 4：打开阈值**：`TestGalleryScrollCoverage` 断言汇总退回比例 ≤ 5%，剩余项写成 `scrollCoverageDebt` 表（页面 → 原因），表外新增退回即失败。
- [ ] **Step 5：运行** 四项全量；产出 `coverage-after.tsv`。
- [ ] **Step 6：提交**（每组一提交）`ui: register translation-invariant painters for <组件族>`

### Task 3: 圆角滚动视口升图层

**Files:**
- Modify: `ui/paint/layer.go`（`PushLayer` 增加不导出的 `radii geom.Radii` 字段或内部扩展结构，保持公开字段不变）、`ui/paint/cpu_layer_anim.go`、`ui/paint/cpu*.go`（合成时用平面路径同一圆角覆盖率掩码）、`internal/render/gpu/*`（Metal / D3D11 / GL 合成着色器加圆角裁剪）、quartz 合成路径、`ui/paint_layer.go`（移除 `f.rounded` 拒绝，按后端能力决定）
- Test: `ui/paint_layer_rounded_test.go`、`internal/render/gpu/*_test.go`

**Interfaces:**
- Consumes: 平面路径现有圆角覆盖率函数（`ui/paint` 中 RRect 填充/裁剪所用的同一实现，复用不复制）
- Produces: 渲染器能力位 `RoundedLayerClip bool`（内部接口，不进公开 API）；不支持的后端返回 false，`paint_layer.go` 照旧拒绝。

- [ ] **Step 1：写测试** `TestRoundedScrollViewportLayer`：圆角半径 4/8/12，DPI 1.0/1.25/1.5/2.0，滚动偏移整数与 0.5 像素，LTR/RTL；CPU 断言图层合成帧与强制平面帧逐字节一致；GPU（离屏，可用时）在渲染器现有容差内；同时断言升了图层（`scrollCoverage().Layered` 增加）。
- [ ] **Step 2：写测试** `TestRoundedViewportNestedStillFlat`：圆角视口祖先带不透明度/变换、或嵌套在另一图层内时仍走平面，帧一致。
- [ ] **Step 3：实现 CPU 与 quartz**，跑测试到绿。
- [ ] **Step 4：实现 GPU 三后端**；macOS 跑 Metal，D3D11/GL 在 win-209/WSL 可用时跑，不可用时该后端能力位保持 false 并在报告标注待 5f 补测。
- [ ] **Step 5：运行** 四项全量 + macOS quartz/Metal 专属包。
- [ ] **Step 6：提交** `paint: clip rounded scroll layers with the flat coverage mask`

### Task 4: 非计时验收与报告

**Files:**
- Create: `/Users/admin/min/outputs/tango-signals-5b/report.md`

- [ ] **Step 1：** 汇总：退回比例前后表、剩余项及原因、圆角视口各后端状态、像素/影子/纯度结果、四项全量退出码。
- [ ] **Step 2：** 确认工作区干净、全部提交作者为 tango；墙钟计时写明移交 5f。
