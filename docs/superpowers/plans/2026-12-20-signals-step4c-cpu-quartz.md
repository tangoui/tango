# Signals 4c：CPU 与 quartz 渲染器图层 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让 `paint.CPU`（Windows/Linux 软件路径、测试、移动端回退）与 macOS 默认原生路径 `internal/render/quartz` 也吃到 4b 的图层：滚动只搬像素或改容器偏移并补画新露出条带，动画图层复用缓存位图；像素与展开回退逐字节一致。

**Architecture:** `paint.LayerRenderer` 增加按图层种类声明支持的能力，Runner 只把渲染器支持的种类保留为 `PushLayer`，其余照旧展开。CPU 在 `RenderDamage` 内对滚动图层就地平移视口像素、只重放露出条带与外层损伤；对透明度/平移动画图层缓存分组位图。quartz 把滚动图层映射为一个容器 `CALayer`（`bounds.origin` = 滚动偏移），图层内条目用局部坐标作 key，纯滚动只改一个属性。

**Tech Stack:** Go；`ui`、`ui/paint`、`internal/render/quartz`（darwin/arm64 CoreAnimation，经 purego/objc 调用）。

**Spec:** `docs/superpowers/specs/2026-12-19-signals-step4-compositing-design.md`（§7.3、§7.6 第 1、3、8、9、11 条，§7.7，§8）。前序：4b 已合入 `next` 2f291bb1，报告 `/Users/admin/min/outputs/tango-signals-4b/report.md` 与 `finish/report.md`（「留给 4c 的接口」）。

## Global Constraints

- 只改 `ui/`（Runner 图层输出选择）、`ui/paint/`（CPU 渲染器）、`internal/render/quartz/`；`internal/render/gpu` 不动。
- 资格规则沿用 §7.7：不透明纯色底、圆角裁剪链不提升、未登记平移不变的回调在图层内照常重画。本步不放宽资格。
- `DamagePresenter` 公开约定不变：`img` 仍是完整一帧，`dirty` 列出变化区域（就地平移的视口矩形计入 `dirty`）。`BackdropBlur`、`ExternalTexture` 的整帧回退保留。
- quartz 只做滚动图层（§7.6 第 9 条）；透明度与变换图层在 quartz 上继续展开，沿用它现有的整帧 CPU 回退，不在本步重写。
- 像素门槛：CPU 逐字节等于「同帧展开回退、整帧重放」；quartz 用现有的原生对照测试方式（读回 CALayer 树渲染结果对照 `paint.CPU`），容差沿用该测试已有值。
- 公开 API：`LayerRenderer` 只新增实验级方法，API 金样同步；不新增其他公开 API。
- 每个提交整仓可编译、三项全量通过（`go test -p 1 ./ui/... -count=1`；`go test -p 1 -tags tango_dev ./ui/... -count=1`，纯度、布局影子、绘制影子报告为空；`go test -p 1 ./examples/ui-gallery/... -count=1`），另加 `go test -p 1 ./internal/render/... -count=1`。
- 同一时刻只跑一个测试或基准进程，`-p 1`，独立 `GOCACHE`（用完删除）。不跑会抢前台的本机 GUI 测试；quartz 用无窗口/离屏 CALayer 测试（现有 `renderer_darwin_arm64_test.go` 的方式）。
- 提交作者 `tango <903300326@qq.com>`，不加任何 AI 署名尾注。

## Review Focus

1. **就地平移覆盖了外层画在视口上的内容**（悬浮滚动条、弹层边缘、焦点环跨出容器）：平移后这些像素必须被外层损伤重画，不残留在新位置。
2. **一帧里同一个滚动容器既滚动又有内容变化**（流式追加并滚到底、悬停行变色）：平移、露出条带、局部损伤三者的顺序正确，不重复画、不遗漏。
3. **视口部分在窗口外或被祖先裁剪**（页面滚动把表格滚出一半）：就地平移只搬窗口内且未被裁掉的像素，搬入的空缺由露出条带补齐。
4. **quartz 上滚动图层内的条目被复用到别处**（同 key 的行滚出又滚入、行内容变化）：容器内外的 CALayer 复用不会把条目挂错父层，也不会因复用改变绘制顺序。
5. **渲染器中途换成不支持的种类或资格变化**（窗口缩放比例切换、主题切换、容器失去纯色底）：该帧整帧或整区域重画，之后的平移基于新像素。

---

### Task 1: 按图层种类声明支持

**Files:**
- Modify: `ui/paint/layer.go`、`ui/paint_layer.go`、`internal/render/gpu/retained_layer.go`（只加方法实现，行为不变）
- Test: `ui/paint_layer_kinds_test.go`
- Modify: API 金样（`go run ./internal/cmd/apitxt -w` 后核对 diff 只含新增）

**Interfaces:**
- Produces:
  - `type LayerKind uint8`，常量 `LayerScroll`、`LayerOpacity`、`LayerTranslate`；`PushLayer` 增加字段 `Kind LayerKind`（4b 已有的图层按来源填写）。
  - `type LayerKindRenderer interface { LayerRenderer; SupportsLayerKind(LayerKind) bool }`：实现它的渲染器按种类选择；只实现 `LayerRenderer` 的渲染器视为支持全部种类（GPU 现状）。
  - `func FlattenLayersExcept(dst, src *List, cache *FlattenCache, keep func(LayerKind) bool)`：只展开 `keep` 返回假的图层，嵌套关系保持；`FlattenLayers` 等于 `keep` 恒假。
- [ ] **Step 1: 写失败测试** `TestRunnerKeepsOnlySupportedLayerKinds`：假渲染器只支持 `LayerScroll`，页面同时有滚动图层和透明度动画图层，断言 `List()` 里只剩滚动图层的 `PushLayer`，动画子树已展开；CPU 渲染该列表与全部展开逐字节相等。`TestFlattenLayersExceptNested`：滚动图层里套透明度图层，保留外层、展开内层，结果与全部展开逐字节相等。
- [ ] **Step 2: 跑测试确认失败，实现，跑测试与全量通过。**
- [ ] **Step 3: 提交** `paint: per-kind layer support and partial flattening`。

### Task 2: CPU 滚动图层：就地平移 + 补画

**Files:**
- Modify: `ui/paint/cpu_damage.go`、`ui/paint/cpu.go`
- Create: `ui/paint/cpu_layer.go`
- Modify: `ui/runner.go`（CPU 呈现路径把平移后的视口矩形并入 `dirty`）
- Test: `ui/paint/cpu_layer_test.go`、`ui/paint_layer_cpu_test.go`

**Interfaces:**
- Consumes: Task 1；4b 的 `LayerInfo{ID, Viewport, Offset, Damage, Exposed}`、`PushLayer.Clear`。
- Produces: `paint.CPU` 实现 `SupportsLayerKind`（本任务只对 `LayerScroll` 返回真）。

**做法（已定）：**
- CPU 记住每个滚动图层上一帧的 `Offset` 与设备像素视口。本帧偏移变化且视口不变时：在主位图内把「上一帧视口 ∩ 本帧视口 ∩ 窗口 ∩ 祖先裁剪」区域按偏移差整数设备像素搬移（重叠搬移按方向选择行序，等价于 `memmove`），然后在视口内只重放 `Exposed` 条带与图层局部 `Damage`（平移到主坐标），最后重放外层损伤（外层在该视口上方后画的命令的新旧范围，由 Runner 给出，Review Focus 1）。
- 视口尺寸、缩放比例、底色、资格任一变化：该视口整区重放。
- `RenderDamage` 的「损伤面积超过一半就整帧重画」规则对滚动图层改为只计露出条带与真实损伤，不计就地平移的面积。
- [ ] **Step 1: 写失败测试**（`paint` 包内，直接构造列表）：`TestCPUScrollLayerShiftsInPlace`：240×160 视口、纯色底、40 行文字，连续 24 帧每帧滚动 7 px（含向上与跨过 0），每帧结果与「同列表整帧重放」逐字节相等，且每帧重放的像素数 = 视口宽 × 7 × scale²（±一行）；`TestCPUScrollLayerOverlayRedrawn`：视口上方画悬浮滚动条与跨出容器的焦点环，平移后逐字节相等（Review Focus 1）；`TestCPUScrollLayerPartlyClipped`：视口一半在窗口外（Review Focus 3）。
- [ ] **Step 2: 写失败测试**（Runner 级）：`TestCPUScrollLayerStreamAppend`：流式追加一行并滚到底、同帧悬停另一行（Review Focus 2）；`TestCPUScrollLayerRebuildOnScaleThemeBg`：缩放比例、主题、底色改为渐变（失去资格）三种切换后下一帧整区重画，再滚动仍逐字节相等（Review Focus 5）。
- [ ] **Step 3: 跑测试确认失败，实现，跑测试与全量通过。**
- [ ] **Step 4: 提交** `paint: CPU scroll layers shift in place and repaint exposed strips`。

### Task 3: CPU 动画图层缓存分组位图

**Files:**
- Modify: `ui/paint/cpu_group.go`、`ui/paint/cpu_layer.go`
- Test: `ui/paint/cpu_layer_anim_test.go`

**Interfaces:**
- Consumes: Task 1/2。
- Produces: `paint.CPU.SupportsLayerKind` 对 `LayerOpacity`、`LayerTranslate` 也返回真。

**做法（已定）：** 透明度图层：分组位图（今天 `PushOpacity` 本来就画进离屏分组）按图层 ID 跨帧保留，内容无局部损伤时只用新透明度重新合成；有局部损伤时只重画分组内损伤区。平移图层（§7.7 第 4 条保证根有不透明底、内容不出根范围）：缓存根范围位图，新位置拷贝、旧位置露出的部分按外层损伤重放。缓存总量上限 = 4 × 窗口帧位图字节，超出按最久未用淘汰（淘汰的图层下帧按展开处理）。
- [ ] **Step 1: 写失败测试** `TestCPUOpacityLayerRecompositesWithoutReplay`：透明度 1→0.1 共 10 帧，组内命令重放次数第 2 帧起为 0，每帧与展开整帧逐字节相等；`TestCPUTranslateLayerCopies`：Drawer 式平移 12 帧逐字节相等；`TestCPULayerCacheBudget`：上限设为 1 个图层，两个动画图层交替，像素正确且淘汰计数增加。
- [ ] **Step 2: 跑测试确认失败，实现，跑测试与全量通过。**
- [ ] **Step 3: 提交** `paint: CPU retains animation layer bitmaps`。

### Task 4: quartz 滚动图层映射为容器 CALayer

**Files:**
- Modify: `internal/render/quartz/plan.go`、`internal/render/quartz/key.go`、`internal/render/quartz/renderer_darwin_arm64.go`、`internal/render/quartz/native_darwin_arm64.go`
- Test: `internal/render/quartz/plan_test.go`、`internal/render/quartz/renderer_darwin_arm64_test.go`

**Interfaces:**
- Consumes: Task 1（quartz 的 `SupportsLayerKind` 只对 `LayerScroll` 返回真）。
- Produces: 无新接口。

**做法（已定）：** `plan` 遇到 `PushLayer{Kind: LayerScroll}` 时开一个容器条目：一个 `CALayer`，`frame` = 视口（主坐标），`masksToBounds = YES`，`bounds.origin` = `Offset` 的相反数（局部坐标原点映射）；`PopLayer` 之前的条目作为它的子层，key 加上图层 ID 前缀并使用局部坐标，所以纯滚动时子层 key 与 frame 都不变，只改容器的 `bounds.origin`。条目复用只在同一父层内进行（Review Focus 4）。容器内若出现 quartz 原本会触发整帧回退的命令（变换、透明度分组、圆角裁剪、模糊），整帧回退规则照旧，不在容器内特殊处理。
- [ ] **Step 1: 写失败测试**（不开窗口）：`TestPlanScrollLayerKeysAreLocal`：滚动 37 px 前后 `plan` 产出的容器内条目 key 完全相同、只有容器偏移变化；`TestQuartzScrollLayerUpdatesOnlyContainer`：用现有离屏渲染测试设施，滚动帧的 CALayer 属性写入次数 = 1（容器）+ 新露出条目数，渲染结果与展开路径对照在现有容差内；`TestQuartzScrollLayerReuseStaysInParent`：一行滚出后同 key 的行在容器外出现，断言父层正确、顺序正确。
- [ ] **Step 2: 跑测试确认失败，实现，跑测试与 `./internal/render/...` 全量通过。**
- [ ] **Step 3: 提交** `quartz: map scroll layers to container CALayers`。

### Task 5: 影子、工作量断言与报告

**Files:**
- Modify: 4b 的 gallery 扩展影子测试（overlay 形式沿用，`/Users/admin/min/outputs/tango-signals-4b/finish/gallery-shadow-overlay.json`），新增 CPU 图层与 quartz 图层两个后端轮次
- Create: `ui/paint_layer_cpu_work_test.go`

- [ ] **Step 1:** gallery 699 页扩展影子加 CPU 图层轮次（每帧对展开整帧逐字节）与 quartz 计划轮次（每帧比较 `plan` 产出对展开路径的等价性，不开窗口）；报告须为空。
- [ ] **Step 2: 不靠计时的断言** `TestCPUScrollLayerWorkIsIndependentOfContent`：长列表 1 万 / 10 万 / 100 万像素三档，每帧滚动 40 px 共 32 帧，断言 CPU 每帧重放像素数、重放命令条数三档相等；quartz 同场景每帧 CALayer 属性写入次数三档相等。
- [ ] **Step 3: 参考数据**（串行短采样、写明负载，作参考不作门槛）：TableSticky 滚轮与长列表滚动在 CPU 渲染器、quartz 上的每帧耗时，对 4b 终点 `2f291bb1`；内存：CPU 动画位图缓存字节、quartz 容器层数。
- [ ] **Step 4:** 报告 `report.md` 写入 `/Users/admin/min/outputs/tango-signals-4c/`：提交列表与规模、Review Focus 各条对应测试、影子结果、工作量断言、参考数据、内存、偏离计划之处、留给 4e 的验收项。
- [ ] **Step 5: 提交** `ui: CPU and quartz layer shadow passes and work checks`。
