# Signals 5c：组件作用域细分 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** gallery 全部页面的一次典型交互只重跑受影响的作用域，重跑数与重建节点数和页面其余部分规模无关；清空 `visualRebuildDebt`；Pro 系列、编辑器、终端的局部更新有计数断言。

**Architecture:** 新增一个「外壳」测试设施：把 gallery 页面和 N 个无关静态节点放在同一棵树，脚本化交互后比较 N=1000 与 N=10000 两档的作用域重跑数（已有 `scopeRuns`）与重建节点数。先全量跑出失败清单，再按共同原因逐组修组件。编辑器、终端不拆逐行作用域，只对其内部按行损伤加计数断言。

**Tech Stack:** Go；`ui` 组件文件、`ui/editor`、`ui/terminal`、`examples/ui-gallery` 测试。

**Spec:** `docs/superpowers/specs/2026-12-21-signals-step5-components-design.md`（§1.2、§6.4、§6.7、§7.4、§7.6）

## Global Constraints

- 提交作者 `tango <903300326@qq.com>`（`git -c user.name=tango -c user.email=903300326@qq.com commit`），不加任何 AI 署名或 Co-Authored-By。
- **不改** `ui/paint_*.go`、`ui/damage*.go`、`ui/runner.go` 的绘制路径（5a 在 `signals/5a` 并行改）。可改组件文件、`ui/scope*.go`、`ui/editor`、`ui/terminal`、`examples/ui-gallery`。确需改绘制路径时停下报告。
- 不新增公开 API；不改组件外观与 antd 6.7 对齐的视觉；`go run ./internal/cmd/apitxt -check` 不变。
- 每个提交：`gofmt -l ui internal/render` 为空；`go build -p 1 ./...`；`go vet -p 1 ./ui/... ./uihost/... ./internal/render/...`；`GOOS=windows`、`GOOS=linux` 各 `go vet -p 1 ./ui/... ./internal/render/gpu/...`；`cd cmd/tan && GOWORK=off go build -p 1 -mod=readonly ./...`；四项全量 `go test -p 1 ./internal/render/... -count=1`、`go test -p 1 ./ui/... -count=1`、`go test -p 1 -tags tango_dev ./ui/... -count=1`（纯度与影子报告为空）、`go test -p 1 ./examples/ui-gallery/... -count=1`。
- 同一时刻只跑一个测试或基准进程，`-p 1`，独立 `GOCACHE`（用完删）。另一个 Codex（5a）同时在本机跑测试。
- 计时：本机一分钟负载 ≤ 4，AB/BA 五对，基线为本分支起点。
- 每次细分后，`TestGalleryScopedFramesMatchFullRebuild`、`TestVisualFramesMatchFullRebuild` 等「细分帧与整树重建一致」的测试必须通过。

## Review Focus

1. 弹层（Tooltip、子菜单、调色板）挂载期间页面被滚动或缩放：弹层位置与整树重建一致（Task 3 加用例）。
2. 失焦校验让表单项高度变化：后续兄弟的位置正确，重建只限表单项（Task 3 断言重建范围）。
3. 同一信号被页面和细分后的子作用域同时读：写一次只各重跑一次，不重复（Task 2 加用例）。
4. Pro 系列表格分两个场景验收（Task 4）。
   - EditableProTable（100 / 1,000 行）编辑一个单元格并通过 Set 保存。只有该行以及有汇总或校验依赖时的表头作用域可重跑，两档重跑作用域数相等。
   - ProTable（100 / 1,000 行）通过同步假 Request 验证排序和筛选，分页或虚拟滚动使两档可见行数相同。只有表头和数据变动的可见行作用域可重跑，两档重跑作用域数相等。
5. RTL、主题切换、缩放切换后再交互：规模无关检查同样成立（Task 1 夹具含这三种变体的一次复跑）。

---

### Task 1：外壳设施与全量失败清单

**Files:**
- Create: `examples/ui-gallery/scale_shell_test.go`
- Create（如无重建节点计数）：`ui/scope_stats.go` 内部计数（不改 `ui/context.go`，避免与 5a 冲突；不公开，测试经现有内部访问方式读取）

**Interfaces:**
- Produces：`func shellRunner(p gallery.Page, filler int) *ui.Runner`；`func pageActions(r *ui.Runner) []shellAction`（每页适用的动作：点击第一个可聚焦控件中心、向聚焦输入框输入 `a`、`galleryInteract` 滚动一格、悬停扫描、Tab 一次）；`func measureAction(r *ui.Runner, a shellAction) (scopes, nodes int)`；`var scaleDebt = map[string]string{}`（页面/动作 → 原因）。

- [ ] **Step 1：写 `TestGalleryScaleIndependent`**：遍历 `gallery.Pages()`（跳过 `gallery.IsVariant`），对每页每个动作，N=1000 与 N=10000 各测一次，断言 `scopes`、`nodes` 两档相等；不在 `scaleDebt` 中的失败报错，在 `scaleDebt` 中但已通过的也报错（防止白名单过期）。另对 Tabs、Form、Table 三页在 RTL、暗色主题、缩放 1.5 下各复跑一次（Review Focus 5）。
- [ ] **Step 2：运行，收集全部失败**，按原因归组填入 `scaleDebt`（每条写原因），使测试通过。原因分组与页面数写进 `/Users/admin/min/outputs/tango-signals-5c/report.md`。
- [ ] **Step 3：全部门禁后提交** `test(gallery): scale-independence shell for page interactions`。

### Task 2：按共同原因细分组件作用域

**Files:** 按 Task 1 分组定；每组一个提交。
- Test: `examples/ui-gallery/scale_shell_test.go`（删除对应 `scaleDebt` 条目）

- [ ] **Step 1：取最大的一组**，写该组代表组件的最小失败测试（`ui/<组件>_scope_test.go`，断言交互后重跑的作用域集合）。
- [ ] **Step 2：细分作用域**（把交互读取的状态移进组件自己的作用域、或拆出子作用域），删除该组 `scaleDebt` 条目。
- [ ] **Step 3：加 Review Focus 3 用例**（首组时加一次）：`TestSharedSignalReadOnce`，页面与子作用域同读一个信号，写一次两边各重跑一次。
- [ ] **Step 4：全部门禁后提交** `ui: scope <组件组> interactions locally`。
- [ ] **Step 5：重复 Step 1–4 直到 `scaleDebt` 为空**；确实无法细分的条目保留并在报告写明原因（交主会话裁定）。

### Task 3：清空 `visualRebuildDebt`

**Files:** `ui/tooltip*.go`、`ui/popover*.go`、`ui/menu*.go`、`ui/hotkey*.go`、`ui/form*.go`、`ui/conversations*.go`、`ui/virtualselect*.go`、`ui/colorpicker*.go`、`ui/carousel*.go`（以实际文件名为准）；`examples/ui-gallery/hover_sweep_test.go`。

- [ ] **Step 1：对 10 项逐项**把悬停/聚焦挂载的内容放进组件自己的作用域，悬停/聚焦只重跑该作用域，删除对应条目。`TestBuiltinVisualStateDoesNotRebuild` 对该页通过。
- [ ] **Step 2：FormItem 失焦校验**：允许重建表单项自身，加 `TestFormItemBlurRebuildsItemOnly`（断言重跑作用域只属于该表单项，且后续兄弟位置与整树重建一致，Review Focus 2）。
- [ ] **Step 3：加 Review Focus 1 用例** `TestOverlayFollowsScrollAndScale`：Tooltip、子菜单、调色板挂载期间滚动页面与切换缩放，弹层位置与整树重建一致。
- [ ] **Step 4：`visualRebuildDebt` 为空**（只剩 FormItem 失焦若以「重建限于自身」方式处理，则从表中移除并由 Step 2 测试把守）。每 2–3 项一个提交，全部门禁通过。

### Task 4：Pro 系列计数断言

**Files:** `ui/pro*.go`；Test: `ui/pro_scope_test.go`

- [ ] **Step 1：写测试**：验证 Review Focus 4 的 EditableProTable 编辑与 ProTable 排序、筛选。ProForm（10 / 100 字段）改一个字段，ProList（100 / 1000 项）勾选一项，各断言两档重跑作用域数相等。
- [ ] **Step 2：修复失败项**，每个组件一个提交，全部门禁通过。

### Task 5：编辑器、终端计数断言

**Files:** `ui/editor`、`ui/terminal`（只加测试可见的内部计数，必要时修复）；Test: `ui/editor/line_work_test.go`、`ui/terminal/row_work_test.go`

- [ ] **Step 1：编辑器**：1k 行与 10k 行文档，光标在中部输入一个字符，断言重排行数、重画行数两档相等且 ≤ 3（当前行 + 括号/诊断影响行；若实际需要更多，以实测常数写进测试并在报告说明）；宿主组件所在页面作用域重跑数为 0。
- [ ] **Step 2：终端**：1k 与 10k 行回滚，输出一行，断言重画行数两档相等且 ≤ 2；页面作用域重跑数为 0。
- [ ] **Step 3：修复失败项**，全部门禁后提交 `test(editor,terminal): line work stays local`（及修复提交）。

### Task 6：性能复核与报告

- [ ] **Step 1：本机 gallery 323 页 quartz**，本分支对起点五对（交互帧、空帧），两个汇总量 ≤ +3%（作用域细分不得让整体变慢）。
- [ ] **Step 2：写报告** `/Users/admin/min/outputs/tango-signals-5c/report.md`（中文）：`scaleDebt`、`visualRebuildDebt` 的初始与最终条目、每组修复的提交、Pro/编辑器/终端计数、计时结果。仍有条目时写明原因后停，交主会话裁定。
