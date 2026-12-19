# Signals 第 4a 步：增量绘制列表与增量损伤 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 绘制遍历只进入绘制脏的节点：干净子树沿用上一帧的命令与命中、焦点、滚动目标等产物；损伤直接由脏节点得出；结果与整树绘制逐项相同。本步不引入图层（4b/4c）。

**Architecture:** 绘制列表改为跨帧保留的连续缓冲，每个节点记录自己的两段命令区间（子节点之前 `[a0,a1)`、之后 `[b0,b1)`，即现有 `fpNode` 的区间）。脏节点重绘时，新命令段长度不变则原地覆盖，长度变了则在缓冲中拼接移动后段并修正后续区间。命中、焦点、滚动目标、语义矩形、指针区域等副产物同样按节点保留。损伤 = 脏节点上一帧与本帧绘制范围之并。开发版保留全量指纹与整树重绘作为影子校验。

**Tech Stack:** Go；`ui/runner.go`（`layoutAndPaint`、`paintNode`）、`ui/damage.go`、`ui/damage_fp.go`、`ui/paint/list.go`、`ui/editor/damage_ink.go`；第 3 步的触碰集合与影子校验设施。

**Spec:** `docs/superpowers/specs/2026-12-19-signals-step4-compositing-design.md` §7.1、§7.2、§7.4、§7.6（第 4、5、6 条）、§8。

## Global Constraints

- 分支 `signals/4a` 从 `next` 拉出（须在 3c 合入后开始）；提交作者 `tango <903300326@qq.com>`，不加 AI 署名；不推送、不合并、不用裸 `git stash`。
- **机器负担**：同一时刻只运行一个测试或基准进程；编译与测试用 `-p 1`。
- 每个提交：`gofmt -l` 为空、`go build ./...`、`go vet ./ui/... ./uihost/...`、`GOOS=windows go vet ./ui/...`、`GOOS=linux go vet ./ui/...`、`go run ./internal/cmd/apitxt -check`、`cd cmd/tan && GOWORK=off go build -mod=readonly ./...`。每个任务结束串行跑三项全量（发布版 UI、`tango_dev` UI 且纯度与影子报告为空、gallery）。只有计时断言失败、隔离复跑三次通过的记为环境噪声。
- 不新增公开 API（`apitxt -check` 无差异）。
- **正确性口径**：增量路径产生的 `paint.List.Ops`、损伤矩形集合、命中表、焦点顺序、滚动目标、语义矩形、指针区域，与同一帧整树绘制的结果逐项相等（命令逐字段 `==`，不用容差）；损伤须覆盖全量指纹算出的损伤。
- 计时只作参考（本步用调用计数断言证明局部性）；正式计时在 4e。原始数据与中文报告放 `/Users/admin/min/outputs/tango-signals-4a/`。

## 已定的规则（主会话的决定）

- **绘制脏的来源**：①节点在本轮被重建（第 3 步触碰集合）且绘制比较键不同或未提供；②节点 `abs` 矩形、所受裁剪、继承的透明度或变换变了；③绘制回调中读到的信号变了（同第 3 步测量依赖的登记方式）；④绘制回调读取 `c.Now` 且本帧是其 `WakeAt` 唤醒帧；⑤显式 `Context.Damage` / `ScrollShift` 声明；⑥悬停、按下、焦点环等视觉状态变化时，在绘制中读取它们的节点。父节点的 `abs` 变化会让整个子树 `abs` 变化，属于固有开销。
- **绘制比较键**：节点新增内部字段 `paintKey`（零值为未提供），至少为文字、图标、按钮、输入框、标签、徽标、分割线、卡片提供；键须覆盖绘制所需的全部输入（颜色、字体、圆角、阴影、边框等由组件决定），并有「键相同则命令相同」的表驱动测试。
- **主题、缩放、`PixelScale`、语言、RTL、`Runner.Invalidate`、首帧**：整树绘制（与今天相同路径），同时重建全部保留数据。
- **列表缓冲**：跨帧保留；原地覆盖与拼接两种更新；拼接次数与移动字节数计入报告。命令里引用的路径、图片沿用「记录后不可修改」的现有规则。
- **读回列表**：`ui/editor/damage_ink.go` 的 `transformedPaint` 等读回 `l.Ops` 的绘制回调，改为从 Context 读取当前累积变换（新增内部方法 `c.paintTransform()`）；加扫描测试 `TestPaintCallbacksDoNotReadOps`。
- **影子校验**：`tango_dev` 下 `TANGO_PAINT_SHADOW=1`（测试辅助默认开启）：每帧增量绘制后，用整树绘制到一个影子列表并逐项比较上面「正确性口径」列出的全部产物；全量指纹损伤须被增量损伤覆盖。不一致报告节点路径、kind、ID 与差异，汇总到与布局影子相同的报告。发布版不编译。

## Review Focus

1. **滚动**：滚动容器偏移变化让内容子树全部 `abs` 变化，在 4a 中整个内容子树绘制脏，结果须正确（4b/4c 用图层消除这部分开销）。
2. **弹层与绘制层**（`paintNode` 的 `layer` 参数、`nextOverlayLayer`）：弹层开关、层序变化时命中表和焦点顺序的层号正确。
3. **透明度为 0、完全裁剪掉的节点**（`vis.Empty()` 提前返回但仍记录语义矩形与保留焦点）：节点从可见变不可见、再变可见时保留数据正确。
4. **节点卸载与 ID 复用**：上一帧的命令段、命中、焦点条目随卸载移除，新节点复用同一 ID 时不沿用旧段。
5. **`BackdropBlur`**：被其覆盖的内容变化时，模糊节点按 `addBlurDamage` 的语义重新计入损伤。

---

### Task 1: 绘制依赖与绘制脏标记

**Files:** 新增 `ui/paint_dirty.go`、`ui/paint_dirty_test.go`；修改 `ui/runner.go`、`ui/node_reuse.go`、`ui/signal.go`（绘制期间读取登记）、`ui/editor/damage_ink.go`

**Interfaces:**
- Produces: 节点内部字段 `paintDirty bool`、`paintKey any`；`func (c *Context) markPaintDirty(n *node)`；`func (c *Context) paintTransform() geom.Affine`（名称与类型以现有变换类型为准）；本任务仍整树绘制，只计算标记。

- [ ] **Step 1: 写失败测试** `TestPaintDirtyFromRebuildKey`、`TestPaintDirtyFromRectChange`、`TestPaintDirtyFromSignalRead`、`TestPaintDirtyFromClockWake`、`TestPaintDirtyFromHover`（悬停一个按钮只标该按钮）、`TestPaintCallbacksDoNotReadOps`（扫描）、各带键组件「键相同则命令相同」表驱动测试。
- [ ] **Step 2:** 运行，预期失败。
- [ ] **Step 3:** 实现标记来源①–⑥；改写读回列表的回调。
- [ ] **Step 4:** 测试通过，三项全量串行通过。
- [ ] **Step 5:** 提交 `ui: paint dependencies and paint-dirty flags`。

### Task 2: 保留绘制产物与增量遍历

**Files:** 新增 `ui/paint_retain.go`、`ui/paint_retain_test.go`；修改 `ui/runner.go`（`layoutAndPaint`、`paintNode`）、`ui/paint/list.go`（如需缓冲辅助，内部）

**Interfaces:**
- Consumes: Task 1 的标记。
- Produces: 跨帧列表缓冲与每节点区间表；每节点保留的命中、焦点、滚动目标、语义矩形、`owner`、指针区域、`drawn`/`scr`、`kbPad`；`paintNode` 对干净且无脏子孙的子树直接沿用（需要第 3 步式的「子孙绘制脏」标记沿父链传播）。

- [ ] **Step 1: 写失败测试** `TestRetainedPaintMatchesFull`（随机组件树随机变更 2000 步，每步与整树绘制逐项相等）、`TestCleanSubtreeNotRepainted`（1000 个 `ui.Comp` 改一个文字，绘制回调调用数与该组件节点数同阶）、`TestInPlaceOverwriteVsSplice`（同长度原地覆盖、长度变化拼接，区间修正正确）、Review Focus 2–4 各一个测试。
- [ ] **Step 2:** 运行，预期失败。
- [ ] **Step 3:** 实现。
- [ ] **Step 4:** 测试通过，三项全量串行通过。
- [ ] **Step 5:** 提交 `ui: retain paint output and walk only dirty subtrees`。

### Task 3: 增量损伤

**Files:** `ui/damage.go`、`ui/damage_fp.go` 及测试

- [ ] **Step 1: 写失败测试** `TestIncrementalDamageCoversFingerprint`（随机变更，增量损伤 ⊇ 全量指纹损伤，且不超过「脏节点新旧范围之并」）、`TestBlurDamageIncremental`（Review Focus 5）、`TestScrollShiftDamageUnchanged`。
- [ ] **Step 2:** 运行，预期失败。
- [ ] **Step 3:** 损伤改由脏节点新旧范围得出；`fpBegin`、`scanDamageOps`、`fingerprintDamage`、`addBlurDamage` 改为只处理脏节点及其影响范围；全量指纹移入开发版影子校验。
- [ ] **Step 4:** 测试通过，三项全量串行通过。
- [ ] **Step 5:** 提交 `ui: damage from dirty nodes`。

### Task 4: 影子校验与 gallery 全页

**Files:** 新增 `ui/paint_shadow_dev.go`（`//go:build tango_dev`）及发布版空实现、测试辅助

- [ ] **Step 1: 写失败测试** `TestPaintShadowReportsMismatch`（人为破坏一个保留段，报告节点路径）、`TestGalleryRetainedPaintMatchesFull`（gallery 全部页面：打开、悬停扫过、点击、输入、滚动、动画各一轮，每帧绘制影子比较为空）。
- [ ] **Step 2:** 运行，修复全部不一致（每个修复带最小复现测试，可按组件分多个提交）。
- [ ] **Step 3:** 三项全量串行通过，影子与纯度报告为空。
- [ ] **Step 4:** 提交 `ui: dev paint shadow check`。

### Task 5: 调用计数、参考数字与收尾

- [ ] **Step 1:** 基准 `BenchmarkPaintFrame`（复用第 3 步帧级夹具，1k/10k/100k，被改容器固定 100 行）：`EditText`、`HoverButton`、`ScrollList`（只报告）。报告绘制回调调用数、访问节点数、原地覆盖/拼接次数与移动字节、损伤矩形数，以及参考耗时与当时负载。
- [ ] **Step 2:** 断言测试 `TestPaintFrameWorkIsLocal`：`EditText`、`HoverButton` 三档的绘制回调调用数与访问节点数相同。
- [ ] **Step 3:** 报告每节点新增常驻字节（区间表、保留副产物、`paintKey`）。
- [ ] **Step 4:** 三项全量、三端 vet、apitxt、cmd/tan 通过；写 `report.md`（提交列表、Review Focus 对应测试、影子不一致清单与修复、计数与参考数字、内存、偏离计划之处、留给 4b/4c 的接口）；工作区干净后回报。
