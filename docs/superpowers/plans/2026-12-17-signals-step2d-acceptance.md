# Signals 第 2d 步：第 2 步验收 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在低负载、三端（macOS、Windows、Linux）条件下完成 spec §8 的全部验收；把 2c 遗留的性能未通过项查清楚，属于真实回归的修掉；压低 Transfer 集合入口的内存；补上第 1 步欠下的 Linux 对照。

**Architecture:** 以 `next` 当前提交（`e5ff44d9`）为待验版本。先把测量方法固定下来，让每个结论都能复现；再逐项定位与修复；最后用同一方法跑三端终验。除修复回归和 Transfer 内存外，不加新功能、不改公开 API。

**Tech Stack:** Go；`ui/perf_*_test.go` 预算夹具；gallery 计时夹具（`examples/ui-gallery`）；`tools/xtest`（`--linux` 走 win-209 上的 WSL ubuntu-24.04，Windows 直连 win-209）；pprof（注意 Metal/purego 处的 CPU 剖析会误报，编辑器类热点用墙钟插桩确认）。

**Spec:** `docs/superpowers/specs/2026-12-17-signals-step2-collections-design.md` §8。前序报告：`/Users/admin/min/outputs/tango-signals-2c/report.md`「Task 6 本机实测」到「交接状态」，以及 `/Users/admin/min/outputs/tango-signals-1d/report.md` 的三端方法和「用户裁定（2026-12-17）」。

## Global Constraints

- 在 `next` 拉出的分支 `signals/2d` 上工作；提交作者 `tango <903300326@qq.com>`，不加 AI 署名；不推送、不合并、不用裸 `git stash`。
- 每个提交须通过：`gofmt -l` 为空、`go build ./...`、`go vet ./ui/... ./uihost/...`、`GOOS=windows go vet ./ui/...`、`GOOS=linux go vet ./ui/...`、`go run ./internal/cmd/apitxt -check`、`cd cmd/tan && GOWORK=off go build -mod=readonly ./...`。
- 每个任务结束跑三项全量：`go test ./ui/... -count=1 -timeout 60m`、`go test -tags tango_dev ./ui/... -count=1 -timeout 60m`（纯度报告须为空）、`go test ./examples/ui-gallery/... -count=1 -timeout 30m`。只有计时断言失败、隔离复跑三次都通过的，记为环境噪声。
- **负载门槛**：所有用于验收结论的本机计时样本，采样前、换臂时、结束时的一分钟负载都必须 ≤ 4；超过的整对作废重测，不得混入。不满足时等待，不降门槛。被拒样本与负载记录照常保存。累计等待超过 2 小时仍凑不齐时，停下报告当时的负载来源，由主会话决定。
- **对照方法**：AB/BA 交错五对，每页、每场景分别报告 P50、P95、逐对变化中位数；同时报告「各页 P50 变化中位数」和「各页 P50 之和变化」两个汇总量。门槛：两个汇总量都 ≤ +3%。
- 不改公开 API（`apitxt -check` 无差异），除非修回归必须；必须时在报告里写明原因。
- 不跑会抢前台的本机 GUI 测试；首帧类测量在 Windows 用 `xtest --gui`，macOS 沿用 1d 的父进程计时法。
- 原始样本、被拒样本、负载记录、逐页 TSV 全部保存到 `/Users/admin/min/outputs/tango-signals-2d/`，报告 `report.md` 用中文。

## 已定的规则（主会话的决定）

- **基线**：本机对照三条，A 分别取 `v0.8.4`（`7937c8cd`）、第 1 步终点 `46d56bca`、2c 起点 `f9f28fdf`，B 取待验版本。Windows 与 Linux 至少做 `v0.8.4` 和 `46d56bca` 两条。
- **何为真实回归**：某页在负载 ≤ 4 下五对 P50 仍超 +3%，且 125 ms 定向五对复现、逐对变化中位数同号，才算真实回归，必须定位；定位到本分支之外（例如与集合无关、两版源码无差异）的，写明证据后记为「非本步引入」，不强行修。
- **组件预算**：BubbleList、CodeBlock、Masonry、VirtualTree 在负载 ≤ 4 下隔离三次全通过，记噪声；仍有超限的，剖析定位并修复，不调高预算。
- **Transfer 内存**：目标是把集合入口相对旧入口的额外开销（当前 +220 B/条 HeapAlloc、+259 B/条 HeapInuse）压到与 BubbleList、Table 同一档（约 +70 B/条）或以下；不得以 O(n) 换内存（勾选、移动一条仍只处理相关行与计数）。做不到时报告能做到的最好值与剩余开销的来源。
- **Linux**：用 `xtest --linux`（win-209 上 WSL ubuntu-24.04，现已可用）；首帧在 Linux 只报告、不设门槛（Xvfb 下 GPU 选卡不代表真机）。WSL 再次不可用时，记录失败证据，其余项照做，Linux 项标「阻断」交回。
- 1d 已裁定接受的 Windows 单信号隔离构建三档比 3.44 倍，本步只复测报告，不作门槛。

## Review Focus

1. **负载混样**：高负载样本混进汇总会制造假回归（2c 的 +4.11% 就是在负载 6 以下测的）。汇总脚本须按负载记录自动剔除，报告里给出剔除数。
2. **基线夹具不一致**：A、B 两侧若夹具不同（如 Runner 清理、计时窗口），差值无意义。两侧须用同一份夹具补丁，报告列出补丁。
3. **TableVirtual、ChartPie、ChartLine 交互**：2c 最终整轮绝对变化最大的三页，须单独定向复测并给出结论。
4. **DiffView 三页**：审阅前稳定超限 +7%~+13%，最终整轮未复现；须在负载 ≤ 4 下定向复测，确认已消失或给出原因。
5. **Transfer 内存修改后的正确性**：勾选、移动、搜索、树源、失效勾选清理等 2c 回归测试全部继续通过，且 `TestTransferOfMoveOneOf100k` 的相邻行重跑计数不变。

---

### Task 1: 固定测量方法

**Files:**
- Create: `/Users/admin/min/outputs/tango-signals-2d/` 下的驱动脚本与汇总脚本（不进仓库）
- Modify（仅当夹具缺 Runner 清理或计时窗口不一致时）：两侧共用的 gallery 计时夹具补丁，作为补丁文件保存在 outputs，A 侧临时 worktree 里应用，用完即删

**Produces:** 一条命令跑完「给定 A、B、页面列表、场景」的 AB/BA 五对，输出逐页 TSV（P50、P95、逐对中位数、入选/剔除数、负载）与两个汇总量。

- [ ] **Step 1:** 写驱动：每对开始、换臂、结束读 `sysctl -n vm.loadavg`，任一读数 > 4 则整对作废并等待到 ≤ 4 再重跑；记录所有尝试。
- [ ] **Step 2:** 写汇总：读原始样本输出 TSV 与两个汇总量；对同一份数据重复汇总，结果逐字节相同。
- [ ] **Step 3:** A/A 自检：A=B=`e5ff44d9`，跑 gallery 全页五对，两个汇总量绝对值都应 ≤ 1%。超过说明方法噪声过大，先调方法（加长窗口、加对数）再继续，并在报告写明最终参数。
- [ ] **Step 4:** 报告记录：机器、Go 版本、参数、A/A 结果。此任务不提交仓库代码。

### Task 2: 本机 gallery 对照与定向复核

**Consumes:** Task 1 的驱动与汇总。

- [ ] **Step 1:** 三条本机对照（A = `v0.8.4` / `46d56bca` / `f9f28fdf`，B = 待验版本），全页 Unchanged 与 Interact。
- [ ] **Step 2:** 对每条对照里逐页 P50 超 +3% 的页，加上 Review Focus 第 3、4 条列出的页，做 125 ms 定向五对。
- [ ] **Step 3:** 按「已定的规则」判定真实回归。每个真实回归给出：剖析（CPU 与分配，编辑器类用墙钟插桩）、两版差异中可疑的改动、结论。
- [ ] **Step 4:** 产出回归清单交给 Task 3；清单为空则 Task 3 只做组件预算。

### Task 3: 修复真实回归与组件预算超限

**Files:** 依 Task 2 清单与剖析结果定位；预计在 `ui/` 的行源、高度索引、BubbleList、Masonry、VirtualTree、Table 虚拟化、图表组件附近。

- [ ] **Step 1:** 组件预算：负载 ≤ 4 下 `go test ./ui/ -run 'TestPerfBudgets' -count=1` 按组件隔离跑 BubbleList、CodeBlock、Masonry、VirtualTree 各三次。全通过的记噪声；仍超的进入下一步。
- [ ] **Step 2:** 对每个要修的项，先写能稳定复现的基准或分配断言（例如固定每轮操作数的 `testing.Benchmark` 加 `AllocsPerRun`），确认在待验版本上失败或劣化。
- [ ] **Step 3:** 修复；不调高预算，不改门槛。
- [ ] **Step 4:** 复测该项（定向五对或隔离三次）通过，三项全量通过后提交，每个回归一个提交。

### Task 4: Transfer 集合入口内存

**Files:** `ui/transfer*.go` 及其集合入口内部；测试沿用 2c 的 Transfer 回归测试与内存夹具。

- [ ] **Step 1:** 先用 2c 的内存方法（五对中位数、强制 GC 两次、10% 条目在右栏）复测基线，确认 +220 B/条 量级。
- [ ] **Step 2:** 按堆剖析拆出剩余开销的来源（集合索引、两栏 Filter 输出、目标键集合、勾选模型），逐项给出字节数。
- [ ] **Step 3:** 逐项削减。思路由实现者定，但须保持：勾选或移动一条只处理相关行与计数；两栏顺序、搜索重筛、树源行为不变；Review Focus 第 5 条的测试全部通过。
- [ ] **Step 4:** 复测并报告最终 B/条；三项全量通过后提交。

### Task 5: 三端终验

**Consumes:** Task 2–4 完成后的分支 HEAD 作为待验版本。

- [ ] **Step 1:** macOS：spec §8 全部项——随机对照测试、复杂度三档（隔离口径，≤ 2 倍）、BubbleList 流式末条（构建+算子三档比与整帧参考）、5 项债务场景进预算且 `perfTimeDebt` 为空、内存（每条额外开销；10 万条集合 + 一个 Filter + 一个 Sort 单列）、gallery 三条对照终测。
- [ ] **Step 2:** Windows（`xtest`）：三项全量、性能预算、gallery 对 `v0.8.4` 与 `46d56bca` 两条对照、首帧（`--gui`）、Windows 单信号构建三档比（只报告）。
- [ ] **Step 3:** Linux（`xtest --linux`）：同 Windows，另补第 1 步欠下的 Linux 项（gallery 对 `v0.8.4`、HoverSweep、保留内存）；首帧只报告。
- [ ] **Step 4:** 报告：每端每项「通过 / 未通过 / 阻断」及证据路径；内存表超出「同等数据存切片」两倍的项写明原因，交由用户决定（spec §8）。
- [ ] **Step 5:** 报告与原始数据齐全后，在分支上提交（如有代码改动）；工作区保持干净后回报。不合并、不推送。
