# Signals 第 3b 步：增量布局接入 Runner 与组件 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Runner 每帧改用 3a 的 `SolveIncremental` / `SolveAtIncremental`：只对本轮重建且样式、子节点或测量输入真正变了的节点标脏；节点重建保留跨帧布局缓存；改写在测量或绘制中求解、改写布局结果的组件；开发版和测试中用影子整树重算逐节点兜底。

**Architecture:** 节点重建（`resetNode`）保留 `flexbox.Node` 的跨帧状态及上一帧样式、子节点身份、测量比较键的快照；布局前对「本轮被触碰的节点」（重建过的节点、子节点列表被追加或替换的宿主）比较快照并调用 3a 的标脏接口；其余节点不访问。测量函数可附带比较键，键相同的重建不标脏；测量中读取的信号登记为节点的布局依赖。全局输入（主题、语言、RTL、缩放、字体版本、`Runner.Invalidate`、首帧）走整树 `Solve`。

**Tech Stack:** Go；`ui/runner.go`、`ui/node_reuse.go`、`ui/context.go`、`ui/env.go`、`ui/scope_log.go`、`ui/overlay.go`；3a 的 `ui/internal/flexbox` 接口（见 `/Users/admin/min/outputs/tango-signals-3a/report.md`「供 3b 接入的内部接口」）。

**Spec:** `docs/superpowers/specs/2026-12-18-signals-step3-incremental-layout-design.md` §7.1–§7.5、§8。

## Global Constraints

- 在 `next` 拉出的分支 `signals/3b` 上工作；提交作者 `tango <903300326@qq.com>`，不加任何 AI 署名；不推送、不合并、不用裸 `git stash`。
- 每个提交须通过：`gofmt -l` 为空、`go build ./...`、`go vet ./ui/... ./uihost/...`、`GOOS=windows go vet ./ui/...`、`GOOS=linux go vet ./ui/...`、`go run ./internal/cmd/apitxt -check`、`cd cmd/tan && GOWORK=off go build -mod=readonly ./...`。
- 每个任务结束跑三项全量：`go test ./ui/... -count=1 -timeout 60m`、`go test -tags tango_dev ./ui/... -count=1 -timeout 60m`（纯度报告与影子比较报告须为空）、`go test ./examples/ui-gallery/... -count=1 -timeout 30m`。只有计时断言失败、隔离复跑三次都通过的记为环境噪声。共享 Go 缓存被其他会话清理时，用任务独立 `GOCACHE`。
- 不新增 `ui` 公开 API（`apitxt -check` 无差异）。
- **正确性口径**：增量布局结果与整树 `Solve` 逐节点 `Rect`、`Content` 逐位相等。
- **计时**：本步只做功能验收与调用计数类断言；正式计时（负载 ≤ 4 的三档比、gallery 不变慢、首帧、主题切换）全部在 3c 做。本步报告中可附参考数字，注明负载。
- 原始数据与中文报告放 `/Users/admin/min/outputs/tango-signals-3b/`。

## 已定的规则（主会话的决定）

- **触碰集合**：Runner 维护本轮被触碰的节点集合：经 `Context.add` 重建的节点、子节点切片被追加或替换的宿主（作用域输出回放、`retainOutput`、闭包作用域、弹层根）。只对集合内节点比较快照、调用 `SetChildren` / 样式分类 / `MarkDirty`；集合外节点不访问。
- **样式比较**：组件在构建中直接写 `n.ln` 的样式字段，因此快照在 `resetNode` 时保存，比较在布局前进行；分类使用 3a 的字段清单（自身字段 → 节点自身脏；父级排布字段 → 父级自身脏，叶子测量也可能读到时同时标自身）。做法：布局前取 `newStyle := n.ln.Style`，把 `n.ln.Style` 还原为快照，再调用 3a 的 `n.ln.SetStyle(newStyle)`，由它完成比较与分类（3a 已把 Width/Height/Min/Max/HasBasis/NoStretch 归为父级读取字段，见 3a 报告「计划偏离」）。`SetChildren` 要求调用方不得原地改写当前 `Children` 的底层数组，增量 `link` 须用新切片或双缓冲。
- **子节点**：`link` 改为只对触碰集合中的节点按身份序列调用 `SetChildren`；被跳过作用域内部的节点保留上一帧的 `Children`。
- **测量比较键**：节点新增内部字段 `measureKey`（可比较值，零值表示「未提供」）。重建时新旧键都非零且相等 → 测量不标脏；否则有 `Measure` 的节点标自身脏。本步至少为文字（`Text` 及富文本、标签文字）、图标、按钮、输入框、标签、徽标提供键；键须包含测量结果依赖的全部输入（文字、字体、字号、字重、换行、最大行数、内边距等由组件决定），并加测试证明「键相同则测量结果相同」。
- **`wrapMeasure`**：包裹后的闭包不影响比较；`measureWrapped` 标记随重建保留或改为按需包裹，不得每帧叠加包裹层。
- **测量中的信号**：调用 `Measure` 时 Context 记录「正在测量的节点」；此时的 `Signal.Get(c)` 登记为该节点的布局依赖（首次读到信号时才为节点创建依赖观察者），信号变化时该节点 `MarkDirty` 并请求一帧。内部函数 `markLayoutDirty(n *node)` 供组件在事件或后台写入测量会读到的字段时调用。
- **`beforeLayout`**：签名改为同时声明会写哪些节点：`c.beforeLayout(fn, nodes ...*node)`；回调前对这些节点保存样式快照，回调后比较并标脏。现有 4 处调用点（`shad_command.go`、`selector.go`、`fill_virtual_select.go`、`prolayout.go`）随同修改。
- **组件改写**：`nav_affix.go`、`pro2_page.go` 测量内的 `link`+`SolveAt` 改用新增内部辅助 `c.measureSubtree(host, root *node, maxW, maxH float32, fw, fh bool) geom.Size`：外挂子树在独立根上用 `SolveAtIncremental` 求解，外挂子树任何节点变脏时宿主节点自身脏，且不改写子树的最终 `Rect`。绘制回调中的再求解与对 `ln.Rect` 的写入（`nav_affix`、`pro2_page`、`nav_dropdown`，以及审阅提到的 `nav_notify`、`nav_splitter`，实现者以扫描结果为准）移到布局阶段（`beforeLayout` 或新增内部 `afterLayout(fn, nodes...)`）。加扫描测试 `TestNoSolveOrRectWriteInMeasureOrPaint`：`ui/` 非测试代码中，除 `runner.go`、`overlay.go`、`measureSubtree` 实现外不得出现 `flexbox.Solve`/`SolveAt`/`SolveIncremental`，测量与绘制回调中不得写 `ln.Rect`。
- **弹层**：`layoutOverlay` 的 `Rect.X += ShiftX` 改为基于 `placeOverlay` 结果赋值；弹层每帧照常放置，内部用 `SolveAtIncremental`。
- **全量与增量的选择**：首帧、`Runner.Invalidate`、主题、语言、RTL、缩放、字体版本（`fontrevision`）变化 → `Solve`；窗口尺寸变化 → `SolveIncremental` 新根尺寸；其余帧 → `SolveIncremental`。
- **影子校验**：`tango_dev` 构建下提供开关（环境变量 `TANGO_LAYOUT_SHADOW=1`，测试辅助默认开启）：每帧增量求解后，把整棵树（含弹层）克隆到影子树整树 `Solve`，逐节点比较 `Rect`、`Content`，不一致时报告节点路径、kind、ID 和两边数值，并计入与纯度报告同一个汇总（须为空）。发布版不编译影子代码。

## Review Focus

1. **被跳过作用域内的节点**：其 `Children` 和缓存在多轮后仍正确；作用域重跑后又被跳过，不残留脏标记。
2. **同一节点 ID 在作用域间移动**（闭包作用域从父作用域取节点，`takeNode` 的 `s.parent.nodes` 分支）：父指针与缓存随之迁移，不留在旧父下。
3. **测量依赖的信号在后台线程写入**：只让该节点重新测量，并在下一帧生效；节点卸载后依赖释放。
4. **`Hovered()` 等构建期读取导致结构变化**（第 1 步的 `visualRebuildDebt` 组件，如 Tooltip、PopupMenu 子菜单）：布局随结构增量更新，影子比较通过。
5. **窗口连续缩放**：每次尺寸不同，根约束变化按边界规则传播；连续缩放后再做局部编辑，结果仍与整树一致（3a 已知备忘溢出时保守传播，只影响性能）。

---

### Task 1: 节点重建保留布局缓存，增量 `link`

**Files:** `ui/node_reuse.go`、`ui/runner.go`（`link`）、`ui/context.go`（`add`）、新增 `ui/layout_touch.go` 与 `ui/layout_touch_test.go`

**Interfaces:**
- Produces: 节点内部字段 `prevStyle flexbox.Style`、`prevKids` 身份序列（实现者决定存储形式）、`measureKey any`；Runner 的触碰集合 `c.layoutTouched`；`func (c *Context) touchLayout(n *node)`；本任务仍调用整树 `Solve`。

- [ ] **Step 1: 写失败测试** `TestRebuildKeepsLayoutCache`（重建同样式节点后 `flexbox.Node` 跨帧状态仍在、`Dirty()` 为 false）、`TestRebuildStyleChangeMarksDirty`（改 Padding → 自身脏；改 Margin → 父级脏）、`TestSkippedScopeNodesNotTouched`（1000 个 `ui.Comp`，只改一个信号，触碰集合大小与该组件节点数同阶，测试钩子计数）、`TestScopeOutputSpliceTouchesHost`。
- [ ] **Step 2:** 运行，预期失败。
- [ ] **Step 3:** 实现：`resetNode` 保留 `ln` 的跨帧部分并保存样式快照；`add` 把节点加入触碰集合；作用域回放、`retainOutput`、闭包作用域把宿主加入触碰集合；布局前对触碰集合做样式分类与 `SetChildren`。
- [ ] **Step 4:** 测试通过，三项全量通过。
- [ ] **Step 5:** 提交 `ui: keep layout cache across rebuilds and link only touched nodes`。

### Task 2: 测量比较键与测量依赖

**Files:** `ui/env.go`（`wrapMeasure`）、文字/图标/按钮/输入框/标签/徽标所在文件、新增 `ui/layout_measure.go` 与测试

- [ ] **Step 1: 写失败测试** `TestMeasureKeyEqualKeepsClean`、`TestMeasureKeyChangeMarksDirty`、`TestMeasureWithoutKeyMarksDirtyOnRebuild`、`TestMeasureSignalDependency`（测量中读信号 → 信号变化时只该节点脏；卸载后依赖释放）、`TestWrapMeasureDoesNotStack`、每类带键组件一个「键相同则测量结果相同」的表驱动测试。
- [ ] **Step 2:** 运行，预期失败。
- [ ] **Step 3:** 实现 `measureKey` 比较、测量期间的信号登记、`markLayoutDirty`；为列出的组件提供键。
- [ ] **Step 4:** 测试通过，三项全量通过。
- [ ] **Step 5:** 提交 `ui: measure keys and layout dependencies`。

### Task 3: 改写在测量或绘制中求解的组件；弹层与 beforeLayout

**Files:** `ui/nav_affix.go`、`ui/pro2_page.go`、`ui/nav_dropdown.go`、扫描命中的其他组件、`ui/overlay.go`、`ui/scope_log.go` 及 4 个 `beforeLayout` 调用点；新增 `measureSubtree`、`afterLayout`（内部）

- [ ] **Step 1: 写失败测试** `TestNoSolveOrRectWriteInMeasureOrPaint`（扫描）、`TestMeasureSubtreeDirtiesHost`、`TestOverlayShiftNotCumulative`（弹层根干净时连续 10 帧位置不变）、`TestBeforeLayoutDeclaredNodesCompared`；各改写组件已有测试保持通过，并各加一个「改外挂内容后布局与整树一致」的测试。
- [ ] **Step 2:** 运行，预期失败。
- [ ] **Step 3:** 实现改写；绘制结果须与改写前逐像素相同（沿用 gallery 像素对照）。
- [ ] **Step 4:** 测试通过，三项全量通过。
- [ ] **Step 5:** 提交 `ui: move layout work out of measure and paint callbacks`。

### Task 4: 切换到增量求解与影子校验

**Files:** `ui/runner.go`（`layoutAndPaint`）、`ui/overlay.go`、新增 `ui/layout_shadow_dev.go`（`//go:build tango_dev`）及发布版空实现、测试辅助

- [ ] **Step 1: 写失败测试** `TestLayoutShadowReportsMismatch`（人为破坏一个节点缓存，影子报告节点路径）、`TestFullSolveOnGlobalInputs`（主题、语言、RTL、缩放、字体版本、`Invalidate`、首帧各走整树，测试钩子计数）、`TestResizeUsesIncremental`、`TestGalleryIncrementalMatchesFull`（gallery 全部 323 页：打开、HoverSweep、点击、输入、滚动各一轮，每帧影子比较为空）。
- [ ] **Step 2:** 运行，预期失败。
- [ ] **Step 3:** 实现选择逻辑与影子校验；测试辅助在 `tango_dev` 下默认开启影子。
- [ ] **Step 4:** 测试通过，三项全量通过（`tango_dev` 下影子报告为空）。
- [ ] **Step 5:** 提交 `ui: incremental layout in the frame loop with dev shadow check`。

### Task 5: 清理影子不一致与测量纯度违规

- [ ] **Step 1:** 在 `tango_dev` 下跑 `ui` 全量与 gallery 全量，收集全部影子不一致，按组件归类写进报告。
- [ ] **Step 2:** 逐项修复：事件或绘制中写入测量会读到的字段的，改信号或在写入处 `markLayoutDirty`；`selector.go` 读 `nodeState` 的测量按 spec §7.5 口径改造。每个修复带一个能复现的最小测试。
- [ ] **Step 3:** 三项全量通过，影子报告与纯度报告均为空。
- [ ] **Step 4:** 提交（可按组件分多个提交）。

### Task 6: 参考基准与收尾

- [ ] **Step 1:** 帧级基准 `BenchmarkLayoutFrame`（复用 `scopeBenchmarkRunner` 思路，1k/10k/100k，被改动的容器固定 100 行）：`EditText`、`EditRowHeight`、`InsertRow`（带 key 的行）、`ResizeWidth`；报告布局阶段与整帧耗时、`flex`/`Measure` 调用数。只报告，不设计时门槛（正式计时在 3c）；但用调用计数断言 `TestLayoutFrameWorkIsLocal`：前三项在三档下的 `flex` 与 `Measure` 调用数相同。
- [ ] **Step 2:** 报告每节点新增常驻字节（节点快照字段 + 3a 的 32 B）。
- [ ] **Step 3:** 三项全量、三端 vet、apitxt、cmd/tan 通过；写 `report.md`（提交列表、Review Focus 各条对应测试、影子不一致清单与修复、参考数字及当时负载、内存、偏离计划之处、留给 3c 的计时清单）；工作区干净后回报。
