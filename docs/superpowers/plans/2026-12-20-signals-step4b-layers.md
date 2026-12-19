# Signals 4b：图层结构与 GPU 图层合成 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 滚动容器的内容与平移/透明度动画子树成为图层：图层内部用局部坐标，滚动与动画只改图层的合成参数，不让图层内节点绘制脏；GPU 渲染器（Metal、D3D11、GL）用跨帧保留的图层纹理只补画新露出的条带并合成；其余渲染器经展开回退得到与今天相同的像素。

**Architecture:** `paint` 新增实验级 `PushLayer`/`PopLayer` 操作和 `paint.FlattenLayers` 回退。Runner 在 `paintNode` 里为滚动容器和被提升的动画节点改用图层局部坐标录制，图层的增量绘制与损伤沿用 4a 的段表与区间（按图层分开记），图层偏移变化只产生「合成变化」和「新露出条带」两类损伤。`internal/render/gpu` 的 `Frame` 增加保留图层（环形纹理），设备实现创建、局部更新和带偏移/透明度的合成。

**Tech Stack:** Go；`ui`、`ui/paint`、`internal/render/gpu`（及 metal、d3d11、gl、cpuexec 子包）。

**Spec:** `docs/superpowers/specs/2026-12-19-signals-step4-compositing-design.md`（§7.3、§7.4、§7.6 第 1–4、7–10 条，§8）。前序：4a 已合入 `next` 2e21486b，报告 `/Users/admin/min/outputs/tango-signals-4a/report.md` 与 `finish/report.md`（「留给 4b/4c 的内部接口」一节）。

## Global Constraints

- 只改 `ui/`、`ui/paint/`、`internal/render/gpu/` 及其子包；`internal/render/quartz` 与 `paint.CPU` 的图层实现属于 4c，本步它们走展开回退，像素必须与今天逐字节一致。
- 不新增公开 API，`PushLayer`/`PopLayer`/`FlattenLayers` 例外（实验级，`// Experimental:` 注释，API 金样同步）。
- 合成只做「整数设备像素平移 + 透明度」；缩放、旋转、斜切不提升图层（§7.6 第 1 条）。
- 被合成的滚动偏移在绘制时吸附到设备像素，图层路径、展开回退和测试开关 `noScrollLayers` 的旧路径都用同一个吸附后的偏移（吸附本身改变的既有像素金样逐一核对后更新，报告列出文件名与原因）。CPU 展开回退坐标是绝对坐标，抖动与 `RoundShapeBounds` 照旧按绝对像素算，所以逐字节对照成立；GPU 保留图层内若因局部原点导致超出 1 级容差，再把这两处取整改为相对图层原点（§7.6 第 1 条），同样列出金样变化。
- 自带 `ScrollShift` 的组件（编辑器等）不提升为图层，走原机制（§7.6 第 8 条）。不预绘视口外内容。
- 每个提交整仓可编译、三项全量通过：`go test -p 1 ./ui/... -count=1`、`go test -p 1 -tags tango_dev ./ui/... -count=1`（纯度、布局影子、绘制影子报告为空）、`go test -p 1 ./examples/ui-gallery/... -count=1`；另加 `go test -p 1 ./internal/render/gpu/... -count=1`。
- 同一时刻只跑一个测试或基准进程，`-p 1`，独立 `GOCACHE`（用完删除）。不跑会抢前台的本机 GUI 测试。Metal 的无窗口设备测试可以跑。
- 提交作者 `tango <903300326@qq.com>`，不加任何 AI 署名尾注。

## Review Focus

1. **滚动容器里的 sticky 表头、固定列、浮动滚动条**：它们相对视口不动、相对内容在动。期望：每次滚动它们的新旧位置都进入图层损伤，不留残影（TableSticky、ProTable 页）。
2. **嵌套滚动**（页面滚动里套表格滚动、Select 下拉里的滚动列表）：内层滚动只让外层在内层视口矩形内重新合成，外层其他内容不重画；两层同时滚动也正确。
3. **滚动容器内有动画或时间依赖的节点**（Spin、Skeleton、光标闪烁）：图层内正常局部重画，不因图层而停帧。
4. **图层内容中途变化与滚动同帧发生**（流式追加一条并自动滚到底）：新内容和新露出条带都画出来，不重复也不遗漏。
5. **窗口缩放比例切换、主题切换、窗口尺寸变化**：图层全部失效重建，环形纹理按新尺寸重建，结果与整树重画一致。

---

### Task 1: `paint` 图层操作与展开回退

**Files:**
- Modify: `ui/paint/list.go`（新增操作类型、`List.PushLayer`/`PopLayer` 便捷方法）
- Create: `ui/paint/layer.go`（`FlattenLayers`、`LayerRenderer` 接口）
- Test: `ui/paint/layer_test.go`
- Modify: `internal/cmd/apitxt` 金样（`go run ./internal/cmd/apitxt -update` 后核对 diff 只含新增项）

**Interfaces:**
- Produces:
  - `type PushLayer struct { ID uint64; Viewport geom.Rect; Offset geom.Point; Opacity float32; Content geom.Rect }`：`Viewport` 为图层在外层坐标里的可见矩形（同时是裁剪），`Offset` 为局部坐标到外层坐标的平移（已吸附设备像素），`Content` 为图层局部坐标里的内容范围。之后到匹配 `PopLayer` 之前的命令都在局部坐标。
  - `type PopLayer struct{}`
  - `type LayerRenderer interface { SupportsLayers() bool }`
  - `func FlattenLayers(dst *List, src *List, cache *FlattenCache)`：把每个图层展开为 `PushClip{Viewport}` +（透明度 < 1 时 `PushOpacity`）+ 逐条平移后的命令 + 对应 `Pop`；平移直接改写命令坐标（文字基线、路径点、矩形、渐变端点、图像目标、损伤矩形），**不使用 `PushTransform`**（quartz 遇到变换会整帧回退 CPU）。
  - `type FlattenCache struct{...}`：按图层 ID 缓存展开结果；图层的命令区间和 `Offset` 都没变时直接复用，变了只重做该图层。
- [ ] **Step 1: 写失败测试** `TestFlattenLayersMatchesAbsolute`：构造同一画面的两份列表，一份用图层局部坐标 + `Offset`，一份直接用绝对坐标（今天的写法，偏移同样先吸附），覆盖 FillRect、圆角 StrokeRect、ShadowRect、Text、FillPath、Gradient（含抖动）、Image、嵌套 PushClip/PushOpacity、嵌套两层图层；断言 `paint.CPU` 渲染两者逐字节相等，`Offset` 取 (0,−37)、(0,−37.5→吸附后)、(12,−200) 三组。
- [ ] **Step 2: 写失败测试** `TestFlattenCacheReusesUnchangedLayers`：两个图层，只改其中一个的 `Offset`，断言另一个图层的展开命令没被重新生成（缓存命中计数 +1），展开结果与无缓存一致。
- [ ] **Step 3: 跑测试确认失败**：`go test -p 1 ./ui/paint/ -run 'FlattenLayers|FlattenCache' -count=1`，期望编译失败（类型未定义）。
- [ ] **Step 4: 实现**上述类型与函数。`paint.CPU`、`internal/render/quartz`、`internal/render/gpu` 遇到 `PushLayer` 时现在都返回错误（它们只该收到展开后的列表，Task 2 的 Runner 保证这一点），错误信息写明「需先 FlattenLayers」。
- [ ] **Step 5: 跑测试确认通过**，再跑三项全量与 `./internal/render/...`。
- [ ] **Step 6: 提交** `paint: experimental layer ops and FlattenLayers fallback`。

### Task 2: Runner 为滚动容器录制图层

**Files:**
- Modify: `ui/runner.go`（`paintNode` 及 4a 的段表、区间、`incrementalDamage`）、`ui/paint_full.go`、`ui/scroll.go`
- Create: `ui/paint_layer.go`（图层登记、偏移吸附、图层损伤）
- Test: `ui/paint_layer_test.go`

**Interfaces:**
- Consumes: Task 1 的操作与 `FlattenLayers`；4a 的 `fpNode` 命令区间、`paintSubtreeSpan`、`paintGeometry`、`incrementalDamage`。
- Produces:
  - `func (r *Runner) Layers() []LayerInfo`（包内，供测试与渲染器适配用）；`type LayerInfo struct { ID uint64; Viewport geom.Rect; Offset geom.Point; Damage []geom.Rect /* 图层局部坐标 */; Exposed []geom.Rect /* 新露出条带，局部坐标 */ }`
  - Runner 对外的 `List()`：渲染器实现 `LayerRenderer` 且 `SupportsLayers()` 为真时给带图层的列表，否则给 `FlattenLayers` 展开后的列表（展开缓存放在 Runner 上，跨帧保留）。

**做法（已定）：**
- 满足以下条件的 `ScrollBox` 内容提升为图层：有 `ScrollX`/`ScrollY`；没有声明 `ScrollShift`；不在被变换（`n.xf`）的祖先里；内容不含 `BackdropBlur`（含则不提升，照旧）。图层 ID 用节点 ID。
- 图层内节点的 `n.abs` 仍是屏幕坐标（命中、焦点、语义照旧），但它们的绘制几何（`paintGeometry`）与命令改为相对图层原点；所以纯滚动时图层内节点的绘制几何不变、不绘制脏。
- 滚动偏移吸附：`Offset = round(scroll * scale) / scale`；展开回退与图层路径共用。
- 纯滚动帧：图层只产生 `Exposed`（新露出条带 ∩ 视口，局部坐标），只对与 `Exposed` 相交的节点调用绘制（`vis` = 条带），其余图层内命令区间整段沿用；外层损伤 = 图层视口矩形（合成变化）。对不支持图层的渲染器，外层损伤同样是视口矩形（与今天一致），展开缓存只重做该图层。
- 图层内容脏（作用域重跑、悬停等）：损伤记在图层局部坐标；外层损伤 = 局部损伤平移到外层后 ∩ 视口。
- 视口里相对视口固定的节点（sticky 表头、固定列、滚动条）若在图层内：它们局部坐标随滚动变化，按 4a 规则绘制脏，新旧位置进入图层损伤（Review Focus 1）。
- 嵌套图层：内层图层的 `PushLayer` 录在外层图层的命令里；内层滚动 → 外层图层损伤 = 内层视口矩形（外层局部坐标）。
- 全量帧（4a 快路径：主题、缩放、窗口尺寸）：所有图层重建，`Exposed` = 整个视口。
- [ ] **Step 1: 写失败测试** `TestScrollLayerPureScrollDoesNotDirtyRows`：100 行列表在 ScrollBox 里，滚动 37 px，断言行节点的绘制回调调用数 = 新露出的行数（不是全部可见行），`Layers()[0].Exposed` 高度 = 37 px（按设备像素），外层损伤 = 视口矩形。
- [ ] **Step 2: 写失败测试** `TestScrollLayerFlattenMatchesLegacy`：同一个场景，图层路径展开后用 `paint.CPU` 渲染，和关闭图层（测试开关 `noScrollLayers`）的今天路径渲染，逐字节相等；覆盖：sticky 表头表格滚动、嵌套滚动（外 23 px、内 −41 px 同帧）、滚动同帧追加一行并滚到底、RTL 横向滚动、带圆角裁剪的滚动容器。
- [ ] **Step 3: 写失败测试** `TestScrollLayerSkipsScrollShiftAndBlur`：声明了 `ScrollShift` 的组件、含 `BackdropBlur` 的内容、变换祖先下的 ScrollBox 都不产生图层，行为与今天一致。
- [ ] **Step 4: 跑测试确认失败。**
- [ ] **Step 5: 实现。** 开发版绘制影子（4a 的 `paintShadow`）比较对象改为：同帧、同图层结构、不复用缓存重新录制的列表（§7.6 第 1 条①），命中/焦点/语义等副产物比较照旧。
- [ ] **Step 6: 跑上述测试、三项全量、gallery 699 页影子**；更新因吸附或局部原点取整而变化的像素金样，逐一列进报告。
- [ ] **Step 7: 提交** `ui: record scroll containers as layers in local coordinates`。

### Task 3: 平移/透明度动画子树提升为图层

**Files:**
- Modify: `ui/paint_layer.go`、`ui/runner.go`（`paintTransformed` 附近）
- Test: `ui/paint_layer_anim_test.go`

**Interfaces:**
- Consumes: Task 2 的图层登记与损伤。
- Produces: 无新接口；`LayerInfo` 对动画图层 `Exposed` 恒为空，只有 `Offset`/`Opacity` 变化。

**做法（已定，§7.6 第 7 条）：** 节点 `xf` 为纯平移（或无变换）且 `opacity` / 平移连续 2 帧变化、而自身及子树内容段不变 → 提升；提升期间变换回到恒等也保留；连续 30 帧不变 → 降级（降级帧按全量重画该子树一次）。缩放、旋转、斜切不提升。
- [ ] **Step 1: 写失败测试** `TestAnimLayerPromotesAfterTwoFrames`：透明度 1→0.9→0.8→…，第 3 帧起子树绘制回调为 0，`Layers()` 含该节点，外层损伤 = 图层视口；`TestAnimLayerDemotesAfterIdle`：停止变化 30 帧后不再是图层；`TestAnimLayerRejectsScaleRotate`：缩放动画每帧照常重画。
- [ ] **Step 2: 写失败测试** `TestAnimLayerFlattenMatchesLegacy`：Drawer 滑入、Modal 淡入、Collapse 平移三种 gallery 组件动画逐帧 CPU 展开渲染与今天路径逐字节相等。
- [ ] **Step 3: 跑测试确认失败，实现，跑测试与三项全量通过。**
- [ ] **Step 4: 提交** `ui: promote translate and opacity animations to layers`。

### Task 4: GPU 渲染器保留图层（设备无关部分 + cpuexec）

**Files:**
- Modify: `internal/render/gpu/frame.go`、`internal/render/gpu/renderer.go`、`internal/render/gpu/damage.go`、`internal/render/gpu/verify_dev.go`
- Create: `internal/render/gpu/retained_layer.go`
- Modify: `internal/render/gpu/cpuexec/device.go`
- Test: `internal/render/gpu/retained_layer_test.go`

**Interfaces:**
- Consumes: Task 1 操作、Task 2/3 列表形态。
- Produces（`Device` 内部接口按 §7.6 第 10 条扩展）：
  - `type RetainedLayer struct { ID uint64; Size image.Point; Origin image.Point /* 环形原点，纹素 */ }`，`Frame.Retained []RetainedLayer`（本帧仍存活的保留图层；不在列表里的由设备释放）。
  - `Batch.Target` 扩展：`TargetRetained(id)` 表示画进保留图层，画之前设备把该批的 `Scissor`（局部坐标）按环形原点取模映射，可能拆成至多 4 块。
  - 合成：新增 `KindRetainedComposite` 实例（或在 `KindPatch` 上加标志），参数为图层 ID、外层目标矩形、源局部矩形、透明度；设备按环形原点拆成至多 4 个采样四边形。
  - `type RetainedLayerDevice interface { MaxRetainedBytes() int64 }`：设备声明支持并给出预算；不实现的设备由 Renderer 自动对 `PushLayer` 走 Task 1 的展开（Renderer 的 `SupportsLayers()` 返回设备是否实现它）。
- **环形纹理（已定，作为 §7.3 图块方案的具体形式）：** 每个滚动图层一张纹理，尺寸 = 视口设备像素尺寸向上取整到 64 的倍数；内容按 `局部坐标 mod 尺寸` 存放，纹理里有效的永远只是当前视口的内容，因此不预绘、不缓存视口外内容，内存有界。滚动 = 环形原点前移 + 只画新露出条带。动画图层的纹理尺寸 = 子树内容范围。
- **预算：** 所有保留图层纹理总和 ≤ `MaxRetainedBytes()`（Metal/D3D11/GL 均取 `min(256 MiB, 4 × 窗口帧缓冲字节)`）；超出时按「最近未合成帧数」从大到小把图层降为非保留（该图层这一帧走展开路径），并在 `ResourceStats` 里计数。
- [ ] **Step 1: 写失败测试**（全部用 cpuexec 设备）：
  - `TestRetainedLayerScrollDrawsOnlyStrip`：滚动 37 px，断言画进保留图层的像素数 = 视口宽 × 37 × scale²（±一行），合成后整帧与「无图层整帧重画」在 `verifyPartial` 1 级容差内一致。
  - `TestRetainedLayerWrapsAround`：连续滚动累计超过纹理高度 3 倍，每帧对照一致。
  - `TestRetainedLayerOpacityComposite`：动画图层透明度 0.35，合成结果在 1 级容差内。
  - `TestRetainedLayerBudgetDemotes`：预算设为 1 个视口，两个滚动图层，断言一个降级、`ResourceStats.RetainedDemotions` = 1、像素仍正确。
  - `TestRetainedLayerResizeAndScaleRebuild`：窗口尺寸和缩放比例变化后图层重建，像素正确（Review Focus 5）。
- [ ] **Step 2: 跑测试确认失败。**
- [ ] **Step 3: 实现** Renderer 的图层录制、环形映射、合成实例与预算；cpuexec 实现保留纹理（按 RGBA 缓冲）。`SetVerify` 验证模式扩展：每帧另算一份无图层整帧，比较超容差像素并报告图层 ID。
- [ ] **Step 4: 跑 `go test -p 1 ./internal/render/gpu/... -count=1` 与三项全量通过。**
- [ ] **Step 5: 提交** `gpu: retained ring layers with offset and opacity composite`。

### Task 5: Metal、D3D11、GL 设备实现

**Files:**
- Modify: `internal/render/gpu/metal/metal_darwin.go`、`partial_draw_darwin.go`、`image_pool_darwin.go`
- Modify: `internal/render/gpu/d3d11/layers.go`、`layers_windows.go`、`partial_windows.go`、`plan.go`
- Modify: `internal/render/gpu/gl/layers.go`、`partial.go`、`textures.go`
- Test: 各子包新增 `retained_layer_*_test.go`，复用 Task 4 的场景，对照 cpuexec 结果。

**Interfaces:**
- Consumes: Task 4 的 `Frame.Retained`、保留目标、合成实例、`RetainedLayerDevice`。
- [ ] **Step 1: 写各设备测试**：Task 4 的五个场景逐一在设备上执行，读回像素与 cpuexec 结果比较（1 级容差）。Metal 在本机跑无窗口设备测试；D3D11 用 `tools/xtest` 在 win-209 上跑 `go test -p 1 ./internal/render/gpu/d3d11/ -run RetainedLayer`；GL 在本机能跑的部分（`context_darwin.go`/headless）先跑，Linux 环境不可用时记为待 4e 补测，不阻塞。
- [ ] **Step 2: 跑测试确认失败，按设备实现，跑测试通过。** win-209 不可达时，D3D11 记为待补测并在报告写明，代码须通过 `GOOS=windows go vet ./internal/render/gpu/...`。
- [ ] **Step 3: 跑 `./internal/render/gpu/...` 与三项全量，提交** `gpu: retained layers on Metal, D3D11 and GL`。

### Task 6: 影子、gallery 滚动/动画轮次、工作量断言与报告

**Files:**
- Modify: `ui/paint_shadow_dev.go`、gallery 影子测试（4a 的 699 页覆盖清单）
- Modify: `ui/table_gaps_test.go`（`BenchmarkTableStickyScroll` 输出分段）
- Create: `ui/paint_layer_work_test.go`

- [ ] **Step 1:** gallery 影子轮次加「滚动」（每个可滚动容器向下 3 次、向上 1 次、横向 1 次）与「动画」（触发后连续 40 帧）；每帧比较①缓存正确性（CPU 逐字节，参照为同结构不复用缓存）②视觉等价（展开整帧对今天路径，CPU 逐字节；GPU cpuexec 1 级容差）。报告须为空。
- [ ] **Step 2: 不靠计时的断言** `TestScrollLayerWorkIsIndependentOfContent`：非虚拟化长列表，内容高 1 万 / 10 万 / 100 万像素三档（视口相同），每帧滚动 40 px 共 32 帧，断言 Runner 绘制回调数、录制命令条数、cpuexec 画进图层的像素数三档相等；`TestTableStickyScrollPaintWork`：TableSticky 滚轮一格，绘制回调数 = 露出行数 + sticky 节点数。
- [ ] **Step 3: 参考数据**（串行短采样、写明负载，作参考不作门槛）：TableSticky 与 Button 主题切换按 4a 起点 `15a74c69`、4a 终点 `2e21486b`、本步三方分段（构建/链接/求解/绘制/损伤/展开/渲染器）；长列表滚动每帧耗时；内存：保留图层纹理字节、展开缓存字节、每节点新增字节。
- [ ] **Step 4:** 报告 `report.md` 写入 `/Users/admin/min/outputs/tango-signals-4b/`：提交列表与规模、Review Focus 各条对应测试、金样变化清单、影子结果、工作量断言、参考数据、内存、三端设备测试状态、偏离计划之处、留给 4c（CPU 位图图层、quartz 容器 CALayer）的接口。
- [ ] **Step 5: 提交** `ui: layer shadow passes and scroll work checks`。
