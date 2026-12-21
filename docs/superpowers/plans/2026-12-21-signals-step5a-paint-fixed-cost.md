# Signals 5a：绘制每帧固定开销 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让干净子树的绘制复用与子树大小无关、放宽可复用条件、小页面自动走整树路径，并修 TableVirtual/TableFixed 与单层 Filter，使 gallery 小页面不再被每帧固定开销放大。

**Architecture:** 现有 `ui/paint_retain.go` 的 `retainPaintSubtree` 已能整段复用干净子树的绘制命令，但会逐条把上一帧的指纹记录（`c.fp.prev[i]`）拷到 `c.fp.cur` 并平移、逐个更新后代节点的 `retainedPaint`；`closePaintSpan` 要求 `paintKey`、非滚动、无变换才可复用。本计划把指纹记录与后代索引改为「区间 + 偏移」引用，把可复用条件改为只看脏标记与输入是否未变，再加整树路径的自动选择。

**Tech Stack:** Go；`ui` 包内部；`internal/render/gpu`（只读，用于表格分阶段插桩）；`ui/internal/pcoll`、`ui/internal/reactive`（Filter）。

**Spec:** `docs/superpowers/specs/2026-12-21-signals-step5-components-design.md`（§1.1、§6.2、§6.7、§7.1、§7.9）

## Global Constraints

- 提交作者 `tango <903300326@qq.com>`（`git -c user.name=tango -c user.email=903300326@qq.com commit`），不加任何 AI 署名或 Co-Authored-By。
- 只改 `ui/paint_*.go`、`ui/runner.go`、`ui/context.go`、`ui/damage*.go` 等绘制与损伤路径，及 Task 6 的 `ui/internal/pcoll`、`ui/internal/reactive`；不改组件文件（5c 在另一个工作区并行改组件）。确需改组件时停下来报告。
- 不新增公开 API；`go run ./internal/cmd/apitxt -check` 必须不变。
- 每个提交：`gofmt -l ui internal/render` 为空；`go build -p 1 ./...`；`go vet -p 1 ./ui/... ./uihost/... ./internal/render/...`；`GOOS=windows`、`GOOS=linux` 各 `go vet -p 1 ./ui/... ./internal/render/gpu/...`；`cd cmd/tan && GOWORK=off go build -p 1 -mod=readonly ./...`；四项全量 `go test -p 1 ./internal/render/... -count=1`、`go test -p 1 ./ui/... -count=1`、`go test -p 1 -tags tango_dev ./ui/... -count=1`（纯度与影子报告为空）、`go test -p 1 ./examples/ui-gallery/... -count=1`。
- 同一时刻只跑一个测试或基准进程，`-p 1`，独立 `GOCACHE`（用完删）。
- 计时：本机一分钟负载 ≤ 4，AB/BA 五对，两个汇总量（逐页 P50 中位数、P50 之和）各 ≤ +3%。基线 `15a74c69`（第 3 步终点）与 `7937c8cd`（v0.8.4）。墙钟插桩定位热点，不用 pprof（Metal/purego 处误报）。
- 影子：`TANGO_PAINT_SHADOW` 绘制影子与第 3 步布局影子必须全程为空。
- 远端：`/Users/admin/min/tools/xtest`（默认 Windows win-209，`--linux` 为 WSL，`--gui` 为已登录桌面）；包路径必须紧跟 `--` 之后。

## Review Focus

1. 复用子树里有节点本帧被删除或移动到别的父节点：区间引用不能指向已失效记录，命中测试、焦点、语义区域都要与整树一致（Task 2 加用例）。
2. 连续多帧复用同一子树（引用的引用）：区间链不得无限增长，内存与查找都保持有界（Task 2 加 100 帧连续复用用例）。
3. 滚动节点被放宽为可复用后，滚动偏移、`kbPad`、内容范围任一变化都必须让它失效（Task 3 加逐项用例）。
4. 整树路径与保留路径来回切换（阈值附近抖动）时，下一帧的保留数据必须完整重建，不得混用（Task 4 加交替用例）。
5. 主题切换、缩放切换、RTL 下的复用：继承指纹变化必须让后代失效（Task 2、3 的影子用例覆盖这三种组合）。

---

### Task 1：计数设施与失败的规模无关测试

**Files:**
- Modify: `ui/paint_retain.go`（`paintSubtrees` 增加计数字段）
- Create: `ui/paint_fixed_cost_test.go`

**Interfaces:**
- Produces：`paintSubtrees.recordsCopied int`（本帧从 `fp.prev` 拷到 `fp.cur` 的记录数）、`paintSubtrees.indexWrites int`（本帧写 `node.retainedPaint` 的次数）、已有 `visited`、`reused`、`inheritanceChecks`。`begin` 中清零。

- [ ] **Step 1：写失败测试 `TestPaintFixedCostIndependentOfShell`**：页面 = 外壳（N 个与交互无关的静态节点，N = 1000 / 10000）+ 小组件区（Tabs 切换一页、OTP 输入一位、Switch 切换、Button 悬停，各一子测试）。预热 8 帧后，交互 32 帧，累计 `visited`、`recordsCopied`、`indexWrites`、`inheritanceChecks`。断言两档完全相等。
- [ ] **Step 2：写失败测试 `TestPaintSmallPageVisitsBounded`**：Tabs、OTP、Switch 三页（不加外壳），交互一帧的 `visited` ≤ 脏节点数 + 祖先链长度 + 4。脏节点数与祖先链长度用 `paintBranch == paintEpoch` 的节点计数得到。
- [ ] **Step 3：运行，确认两测试失败且失败原因是计数随 N 增长 / visited 超限**；把两档实际计数写进提交说明。
- [ ] **Step 4：提交** `test(ui): paint fixed-cost counters and scale-independence tests`（两个测试先 `t.Skip("5a Task 2/3")`，Skip 文本注明由哪个任务取消）。

### Task 2：指纹记录与后代索引按区间引用

**Files:**
- Modify: `ui/paint_retain.go`、`ui/damage_fp.go`（或现有指纹记录所在文件）、`ui/paint_artifacts.go`
- Test: `ui/paint_fixed_cost_test.go`、`ui/paint_retain_test.go`

**Interfaces:**
- Consumes：Task 1 计数。
- Produces：`retainPaintSubtree` 的工作量与子树大小无关：`recordsCopied` 与 `indexWrites` 每个被复用子树为 O(1)。消费指纹记录的地方（损伤推导 `noteDamageRecord`、父指针 `fpParent`、继承 `setInheritance`、`retainedPaint` 查找、`recordRanges`）通过统一的查找函数读取，查找函数签名由实现者定，但须在本任务内全部替换旧的直接下标访问。

- [ ] **Step 1：取消 Task 1 中 `TestPaintFixedCostIndependentOfShell` 的 Skip**，确认失败。
- [ ] **Step 2：加 Review Focus 1、2、5 的用例**到 `ui/paint_retain_test.go`：`TestRetainedSubtreeChildRemoved`、`TestRetainedSubtreeChildReparented`、`TestRetainedSubtreeHundredFrames`（100 帧连续复用后区间链长度 ≤ 2，`len(c.fp.cur)` 不增长）、`TestRetainedSubtreeThemeScaleRTL`（三种切换后命令与整树重绘逐位一致）。
- [ ] **Step 3：实现**：被复用子树的后代记录不再逐条拷贝，以「上一帧区间 + 偏移（op、hit、focus、region、rect、owner、fp 下标）」整段登记；`node.retainedPaint` 改为可经区间链解析的惰性索引（帧号 + 区间号），解析时压缩链长。继承指纹不同（`root.inh != last.inh`）时退回逐条重算（这种帧本来就是全量变化，不计入固定开销）。
- [ ] **Step 4：运行** `go test -p 1 ./ui/ -run 'TestPaintFixedCost|TestRetainedSubtree|TestPaintAndDamageWork' -count=1` 通过；`go test -p 1 -tags tango_dev ./ui/ -count=1` 影子为空。
- [ ] **Step 5：全部门禁后提交** `ui: retain paint subtrees by range reference`。

### Task 3：放宽可复用条件

**Files:**
- Modify: `ui/paint_retain.go`（`closePaintSpan`、`retainPaintSubtree`）
- Test: `ui/paint_fixed_cost_test.go`、`ui/paint_retain_test.go`

**Interfaces:**
- Produces：`span.reusable` 的条件变为：`!record.self && !record.paintEffects`，子树内无脏标记，且（滚动节点）滚动输入 `{off, base, extent, kbPad}` 与上一帧逐位相同、（变换节点）变换矩阵与上一帧逐位相同。不再看 `paintKey`。`c.paintXfOn` 不再一票否决，改为把祖先变换纳入继承指纹比较。

- [ ] **Step 1：取消 `TestPaintSmallPageVisitsBounded` 的 Skip**，确认失败。
- [ ] **Step 2：加 Review Focus 3 的用例** `TestRetainedScrollInputsInvalidate`：滚动偏移、`base`、`extent`、`kbPad` 各改一项，下一帧该滚动子树不复用且命令与整树一致。加 `TestRetainedTransformInvalidate`（同理变换矩阵）。
- [ ] **Step 3：实现**。列出因 `self`/`paintEffects` 仍不可复用的绘制函数清单，写进 `/Users/admin/min/outputs/tango-signals-5a/report.md`（供 5b 处理）。
- [ ] **Step 4：运行** Task 2 Step 4 的命令外加 `go test -p 1 ./examples/ui-gallery/ -run 'TestGallery.*Verified|TestVisualFramesMatchFullRebuild' -count=1`。
- [ ] **Step 5：全部门禁后提交** `ui: reuse clean scroll and transform subtrees without paint keys`。

### Task 4：小页面自动走整树路径

**Files:**
- Modify: `ui/runner.go`、`ui/paint_full.go`
- Test: `ui/paint_fixed_cost_test.go`

**Interfaces:**
- Produces：`Runner` 内部判定 `preferFullPaint() bool`，依据为上一帧节点数低于阈值，或最近 8 帧复用率（`reused / (reused+visited)`）低于阈值。两个阈值是包级常量，取值由本任务实测定（墙钟，本机 quartz 与 CPU 两路），写进报告。整树路径帧结束时完整重建保留数据（下一帧可直接复用）。

- [ ] **Step 1：写测试** `TestPreferFullPaintAlternation`：构造在阈值附近来回切换的页面 40 帧，每帧命令与整树重绘逐位一致，切回保留路径的第一帧 `reused > 0`（Review Focus 4）。
- [ ] **Step 2：实现并实测阈值**：在 gallery 基线 <50 µs 的页面上比较两条路径，阈值取「保留路径不比整树慢」的边界。
- [ ] **Step 3：运行** Task 3 Step 4 的命令。
- [ ] **Step 4：全部门禁后提交** `ui: fall back to full paint for small pages`。

### Task 5：TableVirtual、TableFixed 分阶段归因与修复

**Files:**
- Create: `examples/ui-gallery/table_stage_test.go`（插桩测试，默认 `t.Skip` 除非 `TANGO_TABLE_STAGES=1`）
- Modify：按归因结果定；若落在组件文件，停下来报告（不改组件）。

- [ ] **Step 1：写插桩测试**：固定 40 个滚轮帧，按阶段（构建、布局、绘制列表、损伤、图层、提交）墙钟计时，输出 TSV。
- [ ] **Step 2：在 win-209 D3D11（`--gui`）与 WSL GL（`--linux`）分别跑本分支与 `15a74c69`**（用临时 worktree 放基线，测完删除），对比各阶段，找出超出的阶段。
- [ ] **Step 3：修复超出阶段**（先写不依赖计时的复现：调用次数或处理量计数断言）。
- [ ] **Step 4：定向复测**：两页对两个基线、四种渲染器（CPU、quartz、D3D11、GL）各五对，单页 ≤ +3%。
- [ ] **Step 5：全部门禁后提交**（每个独立原因一个提交）。

### Task 6：单层 Filter 追加/删除回退

**Files:**
- Modify: `ui/internal/reactive`（Filter 投影相关文件）、`ui/internal/pcoll`（如需）
- Test：现有 Filter 基准

- [ ] **Step 1：用现有基准对比 `2d28c65d^1` 与本分支**：单层 Filter 追加、删除、Reset，两层 Filter 的第二层内存，五对。
- [ ] **Step 2：定位并修复**单层路径多出的工作（例如对单层也走多层投影的通用路径），保持 Reset −72% 与两层内存收益。
- [ ] **Step 3：复测**：单层追加/删除对 `2d28c65d^1` ≤ +3%；Reset、两层内存不回退超过 3%。
- [ ] **Step 4：全部门禁后提交** `reactive: keep single-layer Filter on the direct path`。

### Task 7：5a 验收与报告

- [ ] **Step 1：本机** gallery 323 页 quartz 与 CPU，对 `15a74c69` 与 `7937c8cd` 各五对（交互帧、空帧）。
- [ ] **Step 2：远端** win-209 D3D11（`--gui`）与 WSL GL，对两个基线各五对；Iris Xe 五场景；两端扩展影子。
- [ ] **Step 3：首帧、主题切换、缩放切换**对 `15a74c69` 五对。
- [ ] **Step 4：内存**：100k 节点每节点字节数对 `3dc5afc5` 不增加超过 5%。
- [ ] **Step 5：写报告** `/Users/admin/min/outputs/tango-signals-5a/report.md`（中文）：每项门槛结果、逐页数据路径、仍超线的页面按基线耗时分组、各阶段分段。**停点**：任一汇总量仍超 +3% 时，写明逐阶段分段和原因后停止，交主会话裁定，不自行放宽门槛。
