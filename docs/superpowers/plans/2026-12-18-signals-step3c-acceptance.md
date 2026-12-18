# Signals 第 3c 步：第 3 步验收 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在低负载、三端条件下完成第 3 步设计 §8 的全部计时与内存验收，连同 3a、3b 挪过来的计时项，以及第 1、2 步欠下的 Linux、Windows 补测；查清并修复真实回归。

**Architecture:** 待验版本为 `next` 当前提交（`ff529dd4`：增量布局 + 集合内存优化）。沿用 2d 已验证的测量方法（驱动与汇总脚本在 `/Users/admin/min/outputs/tango-signals-2d/`），先 A/A 自检，再做对照，再定向复核，最后三端。除修复回归外不加功能、不改公开 API。

**Tech Stack:** Go；`ui/internal/flexbox` 的 `BenchmarkIncremental` / `TestIncrementalScalesFlat`、`ui/layout_frame_bench_test.go` 的 `BenchmarkLayoutFrame`、gallery 计时夹具、`tools/xtest`（Windows 直连 win-209，Linux 用 `--linux` 走 WSL）。

**Spec:** `docs/superpowers/specs/2026-12-18-signals-step3-incremental-layout-design.md` §8。前序报告：`/Users/admin/min/outputs/tango-signals-3a/report.md`、`tango-signals-3b/report.md`（「3c 正式计时清单」）、`tango-signals-optmem/report.md`、`tango-signals-2d/report.md`（方法、三端阻断与「用户裁定」）。

## Global Constraints

- 分支 `signals/3c` 从 `next` 拉出；提交作者 `tango <903300326@qq.com>`，不加 AI 署名；不推送、不合并、不用裸 `git stash`；基线用临时 worktree，用完即删。
- **机器负担（用户明确要求）**：同一时刻只运行一个测试或基准进程；编译与非计时测试用 `-p 1`，必要时 `GOMAXPROCS=2`；不要并行开全量、专项和基准。计时样本本身不限制 `GOMAXPROCS`，但仍一次只跑一个。
- 每个提交须通过：`gofmt -l` 为空、`go build ./...`、`go vet ./ui/...`、`GOOS=windows go vet ./ui/...`、`GOOS=linux go vet ./ui/...`、`go run ./internal/cmd/apitxt -check`、`cd cmd/tan && GOWORK=off go build -mod=readonly ./...`。有代码提交时跑三项全量（串行）。只有计时断言失败、隔离复跑三次都通过的记为环境噪声。共享 Go 缓存可能被清理，必要时用独立 `GOCACHE`（用完删除）。
- **负载门槛**：验收用的本机计时样本，采样前、换臂、结束时一分钟负载都 ≤ 4，否则整对作废。累计等待超过 2 小时仍凑不齐时停下报告负载来源。
- **对照方法**：AB/BA 交错五对；每页每场景报告 P50、P95、逐对变化中位数；汇总「各页 P50 变化中位数」「各页 P50 之和变化」，两者都 ≤ +3%。
- 原始数据、被拒样本、负载记录、逐页 TSV、中文报告 `report.md` 放 `/Users/admin/min/outputs/tango-signals-3c/`。

## 已定的规则（主会话的决定）

- **基线**：本机 gallery 对照两条：A = `v0.8.4`（`7937c8cd`）、A = 第 2 步终点 `b944e247`；B = 待验版本。首帧与主题切换对 `b944e247`。Windows、Linux 至少对 `v0.8.4` 与 `b944e247`。
- **真实回归**：负载 ≤ 4 下五对 P50 超 +3%，125 ms 定向五对复现且逐对中位数同号，才算真实回归，必须定位并修（剖析：CPU、分配；编辑器类用墙钟插桩）。定位到本步之外的写明证据，记「非本步引入」。
- **复杂度门槛**：flexbox `BenchmarkIncremental` 与帧级 `BenchmarkLayoutFrame` 的 `EditText`、`EditRowHeight`、`InsertRow` 三档（1k/10k/100k）布局阶段中位数之比 ≤ 2；`ResizeWidth` 只报告；整帧耗时作参考。
- **整树路径不变慢**：`BenchmarkSmallLayout`、`BenchmarkSolveLTR`、`BenchmarkFullSolve` 对 3a 起点 `9c7c76b1` 慢不超过 3%。
- **内存**：报告每节点新增常驻字节（3a 求解器 + 3b 节点快照），100k 节点单列；超过现有每节点开销 50% 写明原因交用户。集合与算子内存按优化后口径复测一次列表即可，不设新门槛。
- **Linux**：首帧只报告；WSL 再次失联时记录证据、其余项照做、标「阻断」交回。Windows 首帧需远端有登录用户，没有时标「阻断」。
- **Windows 组件预算**：沿用 2d 结论（该机第 1 步起即有大量超限）；本步报告超限项与 `b944e247` 同机对照的差异，只有新增超限项需定位。

## Review Focus

1. **增量布局的簿记开销拖慢首帧与主题切换**（全量路径）：两者单独对照，不能被 gallery 汇总掩盖。
2. **窗口连续缩放**：`ResizeWidth` 多次后再局部编辑，3a 已知备忘溢出会保守传播，须报告其代价是否只影响一帧。
3. **负载混样**：汇总脚本按负载记录自动剔除，报告剔除数。
4. **两侧夹具一致**：A、B 用同一份夹具补丁，报告列出补丁。
5. **三端阻断**：Windows/Linux 每项都给出「通过 / 未通过 / 阻断」与证据路径，不得空缺。

---

### Task 1: 方法复用与 A/A 自检

- [ ] **Step 1:** 复制 2d 的驱动与汇总脚本到 `outputs/tango-signals-3c/`，按需适配新提交；夹具补丁（如需）两侧共用。
- [ ] **Step 2:** A = B = 待验版本跑 gallery 全页五对，两个汇总量绝对值 ≤ 1%；超过先调方法并写明参数。

### Task 2: 本机计时验收

- [ ] **Step 1:** 复杂度：flexbox 与帧级两组三档，门槛按「已定的规则」。
- [ ] **Step 2:** 整树路径三个基准对 `9c7c76b1`。
- [ ] **Step 3:** gallery 两条对照（Unchanged、Interact），首帧、主题切换对 `b944e247`。
- [ ] **Step 4:** 逐页超 +3% 的页做 125 ms 定向五对，按规则判定，产出回归清单。

### Task 3: 修复真实回归

- [ ] **Step 1:** 每个回归先写稳定复现（固定操作数的基准或分配断言），确认在待验版本上劣化。
- [ ] **Step 2:** 修复；不调预算、不改门槛。复测通过、三项全量串行通过后提交，每个回归一个提交。清单为空则跳过。

### Task 4: 内存报告

- [ ] **Step 1:** 100k 节点帧级夹具测每节点新增常驻字节（HeapAlloc、HeapInuse，五对中位数，强制 GC 两次），拆分求解器与节点快照部分。
- [ ] **Step 2:** 集合与算子按 opt-mem 口径复测一次，列表对照。

### Task 5: Windows 与 Linux

- [ ] **Step 1:** Windows（`xtest`）：三项全量、gallery 对 `v0.8.4` 与 `b944e247`、首帧（`--gui`）、复杂度三档（只报告）、组件预算与 `b944e247` 同机差异、gallery 正确性全量（第 2 步欠项）。
- [ ] **Step 2:** Linux（`xtest --linux`）：三项全量、gallery 对 `v0.8.4` 与 `b944e247`、HoverSweep、保留内存（第 1、2 步欠项）、复杂度三档（只报告）、首帧（只报告）。
- [ ] **Step 3:** 报告：每端每项状态与证据路径。

### Task 6: 收尾

- [ ] **Step 1:** 写 `report.md`：提交列表、各项状态总表、回归清单与处理、内存表、偏离计划之处、待用户裁定项。
- [ ] **Step 2:** 有代码改动则提交；工作区干净后回报。不合并、不推送。
