# Signals 第 3a 步：flexbox 求解器跨帧缓存与动态布局边界 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让 `ui/internal/flexbox` 能跨帧保留测量与排布结果，只对标脏的节点及其受影响范围重新求解，结果与整树重算逐位相同；本步不接入 Runner（Runner 继续调用整树 `Solve`，行为不变）。

**Architecture:** `Node` 增加父指针、自身脏 / 子孙脏标记和跨帧有效的测量备忘。新增 `SolveIncremental` / `SolveAtIncremental`：先自底向上「结算」所有自身脏节点——按上一帧用过的全部约束重测，结果都不变就停止（动态布局边界），否则把父级升为尺寸脏；再自顶向下排布，只进入自身脏或有脏子孙的节点，干净且尺寸不变的子树原样保留。整树 `Solve` 保留为参照实现，同时刷新缓存。

**Tech Stack:** Go；`ui/internal/flexbox`（`flexbox.go`、`flexstyle`）；`math/rand/v2` 随机对照测试。

**Spec:** `docs/superpowers/specs/2026-12-18-signals-step3-incremental-layout-design.md` §7.1、§7.3、§7.5（「影响父级排布的样式」「备忘容量」「弹层」）、§8。

## Global Constraints

- 在 `next` 拉出的分支 `signals/3a` 上工作；提交作者 `tango <903300326@qq.com>`，不加任何 AI 署名；不推送、不合并、不用裸 `git stash`。
- 只改 `ui/internal/flexbox/`（含测试）。若必须动 `ui/` 其他文件才能编译（例如 `Node` 字段改名），只做机械修改并在报告说明。
- 每个提交须通过：`gofmt -l` 为空、`go build ./...`、`go vet ./ui/...`、`GOOS=windows go vet ./ui/...`、`GOOS=linux go vet ./ui/...`、`go run ./internal/cmd/apitxt -check`、`cd cmd/tan && GOWORK=off go build -mod=readonly ./...`。
- 每个任务结束：`go test ./ui/internal/flexbox/... -count=1 -race` 通过；最后一个任务另跑三项全量（`go test ./ui/... -count=1 -timeout 60m`、`go test -tags tango_dev ./ui/... -count=1 -timeout 60m`、`go test ./examples/ui-gallery/... -count=1 -timeout 30m`）。只有计时断言失败、隔离复跑三次都通过的记为环境噪声。
- **正确性口径**：增量结果与同输入下的全新整树 `Solve` 逐节点 `Rect`、`Content` **逐位相等**（`==` 比较 float32，不用容差）。
- **整树路径不变慢**：现有 `BenchmarkSmallLayout`、`BenchmarkSolveLTR` 及新增的整树基准，相对分支起点慢不超过 3%（负载 ≤ 4 下 AB/BA 五对）；`TestSmallLayoutNoScratchAllocations` 继续通过。
- 原始数据与中文报告放 `/Users/admin/min/outputs/tango-signals-3a/`。

## 已定的规则（主会话的决定）

- **公开面**：全部在 `internal` 包内，不新增 `ui` 公开 API。
- **标记**：`dirtySelf`（自身样式、测量输入或子节点列表变了）、`dirtyDesc`（某个子孙 `dirtySelf`）。`MarkDirty` 沿父指针设置祖先的 `dirtyDesc`，遇到已设置的祖先即停（摊还 O(1)）。
- **影响父级排布的样式**：父级 `flex` / `stack` / `placeAbsolute` / `mirror` 读取的子节点字段（至少 `Margin`、`Grow`、`Shrink`、`Basis`、`AlignSelf`、`Absolute`、`Pos`、`NoMirror`，实现者按代码实际读取列全）变化时，父级直接 `dirtySelf`。
- **动态边界**：对 `dirtySelf` 节点，按上一帧保留的全部备忘约束重测；全部输出与原值相等则父级不受影响；任一不同，父级升为 `dirtySelf`。上一帧发生过备忘淘汰（超过 6 项）的节点，一律视为尺寸可能变化、父级升为 `dirtySelf`。没有备忘项（上一帧只被排布、未被测量，如根）的节点，按其上一帧最终尺寸处理。
- **排布三种情况**：节点 `dirtySelf` 或给定尺寸与上一帧不同 → 完整 `flex` 提交；节点干净但 `dirtyDesc` → 不跑自己的 `flex`，只对脏的子节点按其上一帧 `Rect` 尺寸递归排布；干净、无脏子孙且尺寸相同 → 直接返回，子树 `Rect`、`Content` 原样保留。
- **整树 `Solve`**：作为参照实现，清空并重建全部缓存、清除全部脏标记。首帧和全局失效（主题、缩放等，由 3b 决定何时调用）使用它。
- **弹层**：`SolveAtIncremental(root, w, h, fw, fh)` 与 `SolveAt` 语义相同；根尺寸由测量得出，测量结果变了则根整体重排。弹层平移的累加问题在 3b 修（不在 flexbox 包内）。

## Review Focus

1. **RTL 镜像后再增量**：`mirror` 改写子节点 `Rect.X`，干净子节点被保留时不得再镜像一次，父级重排时又必须重新镜像。随机树须覆盖 RTL 容器中只改一个孙节点。
2. **滚动容器**：内容变化改变 `Content` 但不改变容器尺寸时，容器的 `Content` 必须更新，祖先不受影响。
3. **绝对定位子节点**：只改它的 `Pos` 时，父级重排但兄弟流式布局结果不变；只改它内部时，不惊动父级。
4. **删除再加回同一个子节点指针**（3b 中作用域重跑会出现）：父指针和标记正确，不残留上一棵树的脏标记或备忘。
5. **同一帧内多次标脏、标脏后整树 `Solve`、整树后紧接增量**：标记与缓存一致，不重复计算也不漏算。

---

### Task 1: 父指针、脏标记与样式变化分类

**Files:**
- Modify: `ui/internal/flexbox/flexbox.go`
- Create: `ui/internal/flexbox/dirty.go`, `ui/internal/flexbox/dirty_test.go`

**Interfaces:**
- Produces:
  - `func (n *Node) Parent() *Node`
  - `func (n *Node) SetChildren(kids []*Node)`：设置 `Children` 与各子节点父指针；身份序列与当前不同时 `n.MarkDirty()`；被移出的子节点父指针清空。
  - `func (n *Node) SetStyle(s Style)`：与当前样式比较；自身字段变则 `n.MarkDirty()`；影响父级排布的字段变则父级 `MarkDirty()`（可同时发生）。
  - `func (n *Node) MarkDirty()`、`func (n *Node) Dirty() (self, desc bool)`
  - 现有直接写 `Children` / `Style` 的调用方继续可用（整树 `Solve` 不依赖标记）。

- [ ] **Step 1: 写失败测试** `TestMarkDirtyPropagatesOnceUpward`（三层链，标叶子后祖先 `desc==true`、自身 `self==false`；再标兄弟，遍历计数器证明遇到已标祖先即停）、`TestSetChildrenDetectsIdentityChange`（同序列不标脏；换序、增删各自标脏；移出的子节点 `Parent()==nil`）、`TestSetStyleClassifiesParentFields`（逐一修改 `Margin`、`Grow`、`Shrink`、`Basis`、`AlignSelf`、`Absolute`、`Pos`、`NoMirror` → 父级 `self==true`；修改 `Padding`、`Width` → 仅自身 `self==true`；相同样式 → 都不标）。
- [ ] **Step 2:** `go test ./ui/internal/flexbox -run 'Dirty|SetChildren|SetStyle'`，预期编译失败。
- [ ] **Step 3:** 实现上述接口；父级读取字段的清单写成一个函数并在注释中指明对应的读取位置。
- [ ] **Step 4:** 测试通过，现有 flexbox 测试全部通过。
- [ ] **Step 5:** 提交 `flexbox: parent links, dirty flags and style change classification`。

### Task 2: 跨帧备忘与增量求解（无边界：脏标记传到根）

**Files:**
- Modify: `ui/internal/flexbox/flexbox.go`
- Create: `ui/internal/flexbox/incremental.go`, `ui/internal/flexbox/difftest_test.go`, `ui/internal/flexbox/incremental_test.go`

**Interfaces:**
- Consumes: Task 1。
- Produces:
  - `func SolveIncremental(root *Node, w, h float32)`、`func SolveAtIncremental(root *Node, w, h float32, fw, fh bool) geom.Size`
  - 测试工具（仅测试文件）：`randomTree(r *rand.Rand, size int) *Node`、`cloneTree(*Node) *Node`、`mutate(r *rand.Rand, roots ...*Node)`（对两棵结构相同的树施加同一随机变更：改样式、改测量叶子内容并 `MarkDirty`、增删移动子节点经 `SetChildren`、改根尺寸）、`assertSameLayout(t, got, want *Node)`（逐节点 `Rect`、`Content` 逐位相等，失败时打印节点路径）。

- [ ] **Step 1: 写失败测试** `TestIncrementalMatchesFullRandom`：固定种子循环 500 次，每次 `randomTree` 约 200 节点（Row/Column/Stack、wrap、grow/shrink、min/max、绝对定位、RTL、ScrollX/Y、测量叶子），首帧 A 与 B 都整树 `Solve`；随后 50 步随机变更，A 用 `SolveIncremental`、B 每步克隆为全新树整树 `Solve`，每步 `assertSameLayout`。再写 `TestCleanSubtreeNotRevisited`：大 Column 下 100 个子容器，只改其中一个的叶子，用测试钩子计数 `flex` 调用，证明只有根到该叶子路径上的节点跑了 `flex`。
- [ ] **Step 2:** 运行，预期编译失败。
- [ ] **Step 3:** 实现：备忘去掉按 `pass` 换代、改为跨帧有效，`dirtySelf` 节点在本轮第一次测量时清空自身备忘（Task 3 改为「先按旧备忘约束重测比较、再更新」）；本任务中自身脏节点的父级一律升为 `dirtySelf`（脏传到根，即方案甲）；排布按「已定的规则」三种情况执行；求解结束清除所有标记。整树 `Solve` 清空全部缓存后按原逻辑计算。
- [ ] **Step 4:** 测试通过；`-race` 通过。
- [ ] **Step 5:** 提交 `flexbox: cross-frame memo and incremental solve`。

### Task 3: 动态布局边界

**Files:**
- Modify: `ui/internal/flexbox/incremental.go`
- Test: `ui/internal/flexbox/incremental_test.go`

**Interfaces:**
- Consumes: Task 2。
- Produces: `SolveIncremental` 在自身脏节点尺寸未变时不再惊动父级；测试钩子可统计 `flex`、`Measure` 调用次数。

- [ ] **Step 1: 写失败测试**
  - `TestBoundaryStopsWhenSizeUnchanged`：Column 下 100 个固定高度行，改其中一行内部文字（测量叶子换内容但行高固定）→ 只有该行子树跑 `flex`，父 Column 和其余 99 行的 `flex` 计数为 0。
  - `TestBoundaryPropagatesWhenSizeChanges`：同结构但行高随内容变化 → 父 Column 跑一次 `flex`，其余行不重测（测量计数 0，备忘命中）。
  - `TestBoundaryParentFieldForcesParent`：只改某行 `Margin.Left` → 父级重排。
  - `TestMemoOverflowIsNotBoundary`：构造上一帧同一节点被测量 7 种约束 → 下一帧标脏后父级必然重排。
  - `TestIncrementalMatchesFullRandom` 继续通过（加大到 1000 次）。
- [ ] **Step 2:** 运行，前四项失败。
- [ ] **Step 3:** 实现结算阶段：收集本轮自身脏节点，按深度从深到浅处理；每个节点按保留的全部备忘约束重测并更新备忘，结果全同则停止，否则父级升为自身脏并入队；固定宽高（`Width>0 && Height>0`，或上一帧两轴均被父级强制）节点走静态快速路径直接视为边界。随后自顶向下排布。
- [ ] **Step 4:** 测试通过；`-race` 通过。
- [ ] **Step 5:** 提交 `flexbox: dynamic relayout boundaries`。

### Task 4: RTL、滚动、绝对定位与弹层的增量覆盖

**Files:**
- Modify: `ui/internal/flexbox/incremental.go`、`flexbox.go`（如需）
- Test: `ui/internal/flexbox/incremental_test.go`

- [ ] **Step 1: 写失败测试**（对应 Review Focus 1–5）：`TestIncrementalRTLGrandchildOnly`、`TestIncrementalScrollContentGrows`（容器尺寸不变、`Content` 更新、祖先 `flex` 计数 0）、`TestIncrementalAbsolutePosOnly`、`TestIncrementalAbsoluteInnerOnly`、`TestReattachSameChildPointer`、`TestDirtyThenFullSolveThenIncremental`、`TestSolveAtIncrementalOverlay`（内容变大则根尺寸变大、只改内部且尺寸不变则根不重排）。每个测试末尾都与全新整树 `Solve` `assertSameLayout`。
- [ ] **Step 2:** 运行，记录失败项。
- [ ] **Step 3:** 修复直至全部通过；随机树生成器加大这些情形的出现概率并在报告给出各类变更的覆盖次数。
- [ ] **Step 4:** `-race` 通过。
- [ ] **Step 5:** 提交 `flexbox: incremental coverage for RTL, scroll, absolute and overlays`。

### Task 5: 基准、内存与收尾

**Files:**
- Create: `ui/internal/flexbox/incremental_bench_test.go`

- [ ] **Step 1:** 基准 `BenchmarkIncremental`，三档总节点 1k/10k/100k：根 Column 下若干块，每块 Column 100 行，被改动的块固定为 100 行，其余块数量随档位增长。子基准：`EditText`（改一行测量内容、行高不变）、`EditRowHeight`（行高变）、`InsertRow`（在被改块中插一行）、`ResizeWidth`（改根宽度，只报告）。每个子基准报告 `ns/op` 与 `flex` / `Measure` 调用数。
- [ ] **Step 2:** 门槛测试 `TestIncrementalScalesFlat`（隔离口径，负载 ≤ 4 下跑）：前三个子基准三档中位数之比 ≤ 2。
- [ ] **Step 3:** 整树路径：`BenchmarkSmallLayout`、`BenchmarkSolveLTR`、新增 `BenchmarkFullSolve`（三档）对分支起点 AB/BA 五对，慢不超过 3%。
- [ ] **Step 4:** 内存：100k 档报告每节点新增常驻字节（`Node` 结构体大小变化 + 跨帧备忘实际占用），与现有每节点开销比较；超过 50% 写明原因（spec §8）。
- [ ] **Step 5:** 三项全量、三端 vet、apitxt、cmd/tan 通过；写 `/Users/admin/min/outputs/tango-signals-3a/report.md`（提交列表、Review Focus 各条对应测试、随机对照的覆盖统计、基准与内存表、偏离计划之处、留给 3b 的接口说明）；提交 `flexbox: incremental layout benchmarks`。
