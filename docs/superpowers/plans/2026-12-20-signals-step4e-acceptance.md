# Signals 第 4e 步：第 4 步验收 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在低负载、三端条件下完成第 4 步设计 §8 的全部计时、正确性与内存验收，连同 3c 挪来的两项欠账、4a–4c 留下的参考项和第 1–3 步欠下的 Linux 补测；查清并修复真实回归。

**Architecture:** 待验版本为 `next` 当前提交（`c08d7dd3`：4a 增量绘制 + 4b 图层与 GPU 保留纹理 + 4c CPU/quartz 图层 + D3D11 空绑定修复）。沿用 2d/3c 已验证的测量方法（驱动与汇总脚本在 `/Users/admin/min/outputs/tango-signals-3c/`），先 A/A 自检，再对照，再定向复核，最后三端。除修复回归外不加功能、不改公开 API。

**Tech Stack:** Go；gallery 计时夹具、4a 的 `BenchmarkPaintFrame`/`TestPaintFrameWorkIsLocal`、4b/4c 的工作量断言与扩展影子 overlay、`/Users/admin/min/tools/xtest`（Windows 直连 win-209，Linux 用 `--linux` 走 WSL；`--gui` 走 Windows 已登录桌面）。

**Spec:** `docs/superpowers/specs/2026-12-19-signals-step4-compositing-design.md` §8、§7.7、§10。前序报告：`/Users/admin/min/outputs/tango-signals-3c/report.md`（方法、两项欠账、「用户裁定」）、`tango-signals-4a/report.md` 与 `finish/report.md`、`tango-signals-4b/report.md` 与 `finish/report.md`、`tango-signals-4c/report.md` 与 `finish/report.md`（「留给 4e」）、`tango-fix-winpix/report.md`。

## Global Constraints

- 分支 `signals/4e` 从 `next` 拉出；提交作者 `tango <903300326@qq.com>`，不加 AI 署名；不推送、不合并、不用裸 `git stash`；基线用临时 worktree，用完即删。
- **机器负担（用户明确要求）**：同一时刻只运行一个测试或基准进程；编译与非计时测试 `-p 1`，独立 `GOCACHE`（用完删除）。计时样本本身不限制 `GOMAXPROCS`，但仍一次只跑一个。
- 每个提交须通过：`gofmt -l` 为空、`go build ./...`、`go vet ./ui/... ./internal/render/...`、`GOOS=windows go vet ./ui/... ./internal/render/gpu/...`、`GOOS=linux go vet ./ui/... ./internal/render/gpu/...`、`go run ./internal/cmd/apitxt -check`、`cd cmd/tan && GOWORK=off go build -mod=readonly ./...`；有代码提交时串行跑四项全量（`./ui/...`、`-tags tango_dev ./ui/...`、`./examples/ui-gallery/...`、`./internal/render/...`）。只有计时断言失败、隔离复跑三次都通过的记为环境噪声。
- **负载门槛**：本机计时样本在采样前、换臂、结束时一分钟负载都 ≤ 4，否则整对作废。累计等待超过 2 小时仍凑不齐时停下报告负载来源（`ps` 前 15 项），不要无限等。
- **对照方法**：AB/BA 交错五对；每页每场景报告 P50、P95、逐对变化中位数；汇总「各页 P50 变化中位数」「各页 P50 之和变化」，两者都 ≤ +3%。
- 不跑会抢前台的本机 GUI 测试；quartz 用无窗口 CALayer，Metal 用无窗口设备。
- 原始数据、被拒样本、负载记录、逐页 TSV、中文报告 `report.md` 放 `/Users/admin/min/outputs/tango-signals-4e/`。

## 已定的规则（主会话的决定）

- **基线**：本机 gallery 对照两条：A = `v0.8.4`（`7937c8cd`）、A = 第 3 步终点 `15a74c69`；B = 待验版本。首帧、主题切换、无交互空帧对 `15a74c69`。Windows、Linux 至少对 `v0.8.4` 与 `15a74c69`。
- **渲染器**：本机计时默认渲染路径（macOS 为 quartz 原生）跑一遍，CPU 渲染器（`TANGO_RENDERER=cpu` 或测试注入）再跑一遍 gallery Interact；Metal 保留图层只做工作量与像素验收，不做 gallery 计时。
- **两项欠账（3c 裁定，门槛不放宽）**：主题切换全页、TableSticky 滚轮，对 `15a74c69` 五对，≤ +3%。
- **真实回归**：负载 ≤ 4 下五对 P50 超 +3%，125 ms 定向五对复现且逐对中位数同号，才算真实回归，必须定位并修（剖析：CPU、分配；编辑器与 Metal/purego 处用墙钟插桩，pprof 在那里会误报）。定位到本步之外的写明证据，记「非本步引入」。
- **小视口长列表**（4c 留项）：100k 长列表小窗口在 CPU、quartz 上的五对对照；若仍慢 > 3%，实现「视口面积低于阈值时不提升滚动图层」，阈值由实测拐点定，写明数据。
- **复杂度门槛**：4a 夹具 `EditText`、`HoverButton` 三档（1k/10k/100k）列表生成加求损伤阶段中位数之比 ≤ 2（隔离口径）；整帧作参考。
- **滚动与动画**：长列表（非虚拟化，内容 1 万/10 万/100 万 px）与动画页，每帧栅格化像素数三档相等（Metal、cpuexec、CPU、quartz 的 setter 次数）；三端报告每帧耗时，Metal/D3D11 报告 GPU 时间（能取到时）。
- **内存**：报告每节点常驻字节（对 `15a74c69`）、保留图层纹理与 CPU 动画位图在典型页面和长列表下的字节、预算压满时的淘汰行为。
- **Windows**：首帧与 `--gui` 计时需 win-209 有登录用户，没有时标「阻断」；组件预算沿用 2d/3c 结论，只报告新增超限项。Iris Xe 硬件上跑 D3D11 保留图层五场景与扩展影子中的 GPU 轮次（含 c08d7dd3 修复后的回归）。
- **Linux**：WSL 已恢复（2026-12-20 实测 systemd 用户会话 running）。补齐 3c 的 Linux 项（gallery 对 v0.8.4 五对、HoverSweep、常驻内存）与本步各项；首帧只报告。WSL 再失联时记录证据、其余项照做、标「阻断」。

## Review Focus

1. **增量绘制与图层簿记拖慢全量路径**：首帧、主题切换、缩放比例切换单独对照，不被 gallery 汇总掩盖。
2. **长时间运行**：gallery 连续滚动 + 动画 10 分钟，保留纹理、动画位图、展开缓存、段表的内存不单调增长（每分钟采样一次）。
3. **负载混样**：汇总脚本按负载记录自动剔除，报告剔除数。
4. **两侧夹具一致**：A、B 用同一份夹具补丁，报告列出补丁。
5. **三端阻断**：Windows/Linux 每项都给出「通过 / 未通过 / 阻断」与证据路径，不得空缺。

---

### Task 1: 方法复用与 A/A 自检

- [ ] **Step 1:** 复制 3c 的驱动与汇总脚本到 `outputs/tango-signals-4e/`，适配新提交与 CPU 渲染器开关；夹具补丁两侧共用。
- [ ] **Step 2:** A = B = 待验版本跑 gallery 全页五对，两个汇总量绝对值 ≤ 1%；超过先调方法并写明参数。

### Task 2: 本机计时验收

- [ ] **Step 1:** 复杂度门槛（4a 夹具三档）。
- [ ] **Step 2:** gallery 两条对照（Unchanged、Interact）× 默认渲染路径；CPU 渲染器 Interact 对 `15a74c69`。
- [ ] **Step 3:** 首帧、主题切换、无交互空帧、缩放比例切换对 `15a74c69`；两项欠账五对。
- [ ] **Step 4:** 小视口长列表 CPU、quartz 五对。
- [ ] **Step 5:** 逐页超 +3% 的页做 125 ms 定向五对，按规则判定，产出回归清单。

### Task 3: 修复真实回归

- [ ] **Step 1:** 每个回归先写稳定复现（固定操作数的基准或分配/调用计数断言），确认在待验版本上劣化。
- [ ] **Step 2:** 修复；不调预算、不改门槛。复测通过、四项全量串行通过后提交，每个回归一个提交。小视口阈值若需要也在这里实现并单独提交。清单为空则跳过。

### Task 4: 滚动、动画、内存与长时间运行

- [ ] **Step 1:** 滚动与动画三档工作量（四个后端）与每帧耗时。
- [ ] **Step 2:** 内存：每节点常驻字节、图层纹理与位图字节、预算压满淘汰。
- [ ] **Step 3:** Review Focus 2 的 10 分钟长跑（无窗口），给出每分钟内存曲线。

### Task 5: Windows 与 Linux

- [ ] **Step 1:** Windows（win-209）：四项全量（SSH 会话可跑的部分）、`--gui` 下 GPU 全量与首帧、gallery 对 `v0.8.4`/`15a74c69` 五对、Iris Xe 硬件 D3D11 保留图层五场景与扩展影子 GPU 轮次。
- [ ] **Step 2:** Linux（WSL）：`./ui/...`、`./examples/ui-gallery/...`、`./internal/render/...` 全量；3c 欠的 gallery 对 v0.8.4 五对、HoverSweep、常驻内存；本步 gallery 对 `15a74c69` 五对；GL 保留图层场景能跑就跑（WSLg 不可用时标阻断）。

### Task 6: 报告

- [ ] **Step 1:** `report.md`：每条 §8 验收项与「已定的规则」的结果（通过 / 未通过 / 阻断 + 证据），两项欠账结论，回归清单与修复，小视口结论，内存与长跑曲线，三端表，剩余问题交用户裁定。
- [ ] **Step 2:** 若 Task 3 有提交，最终提交上串行复跑四项全量与提交检查。
