# Tango Signals 5f：三平台验收 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在 macOS、Windows（win-209）、Linux（WSL）上完成第 5 步全部验收项，包括 5a–5d 挪到这里的墙钟计时，给出逐项通过/不通过与原因。

**Architecture:** 复用第 4 步验收（4e）的计时设施：`/Users/admin/min/outputs/tango-signals-4e/` 下 `gallery_pair.py`、`gallery-perf-next_test.go`、`gallery-perf-pages-test.go`、`frame-memory_test.go`、`build-gallery.sh`、`checks.sh`、`diagnose-remote.sh`，以及 `/Users/admin/min/tools/xtest`（包路径紧跟 `--`）。候选为当前 `next` HEAD，基线为 `15a74c69`（第 3 步终点）与 v0.8.4（`7937c8cd`）；两个基线各建临时 worktree，不用 stash。

**Tech Stack:** Go 1.27；CPU、quartz、Metal（macOS）；D3D11（win-209，含 Iris Xe）；GL（WSL llvmpipe）。

**Spec:** `docs/superpowers/specs/2026-12-21-signals-step5-components-design.md` §6.7；5a–5d 报告中「移交 5f」的条目（`/Users/admin/min/outputs/tango-signals-5{a,b,c,d}/report.md`、`tango-signals-5b-round/report.md`）。

## Global Constraints

- 门槛（设计 §6.7 原文）：
  - gallery 交互帧、空帧，对 `15a74c69` 与 v0.8.4：四种渲染器（CPU、quartz、D3D11、GL；Metal 抽查）两个汇总量（逐页 P50 中位变化、P50 之和变化）都 ≤ +3%，AB/BA 五对。
  - 首帧、主题切换、缩放切换 ≤ +3%。
  - TableVirtual、TableFixed 单页 ≤ +3%，对两个基线、四种渲染器（WSL GL 为 llvmpipe，照样计入）。
  - 复杂度（改一处、悬停一处，三档）≤ 2 倍（沿用第 3、4 步夹具）。
  - 规模无关检查 323 页全过；影子校验、像素对照全过（CPU 逐字节）。
  - 内存：对第 4 步终点（`3dc5afc5`）每节点不增加超过 5%；10 分钟长跑无增长。
  - 扫描测试、文档代码块编译通过；三端全量（macOS、win-209 含桌面 GPU 全量与 Iris Xe 专项、WSL）通过。
- 计时条件：每对开始、换臂、结束时一分钟负载 ≤ 4；本机计时放在 01:00–07:00 Tango 独占时段，开始前用 agent-progress 声明；远端同一时刻只跑一个任务。
- 5b-round 遗留：D3D11、GL 的 `RoundedLayerClip` 当前关闭；本步在 win-209/WSL 真机读回验证（与 CPU/平面帧对照，在渲染器现有容差内）后开启，单独提交。
- 只验收与报告；发现不达标先分段定位，能在验收范围内修的小问题单独提交，结构性问题停下回报由用户裁定。
- 提交作者 `tango <903300326@qq.com>`，不加 AI 署名；不推送、不合入，交主会话核对。

## Review Focus

1. 基线与候选用不同 Go 版本或构建标签 → 三方二进制记录 `go version -m`，不一致则作废重测（Task 1）。
2. win-209 中途断线导致一臂缺样本 → 该对作废重采，不用不成对数据（Task 3）。
3. Iris Xe 与桌面 GPU 结果分开报，不混合（Task 3）。
4. 内存长跑在 Arco 并行开发期间 → 只用 `next` 固定提交测，不跟随新提交（Task 5）。
5. 圆角图层在 D3D11/GL 开启后 gallery 像素与影子仍全过（Task 4）。

---

### Task 1: 准备

- [ ] 建基线 worktree：`15a74c69`、`7937c8cd`、第 4 步终点 `3dc5afc5`（内存基线），记录到报告。
- [ ] 复制 4e 计时设施到 `/Users/admin/min/outputs/tango-signals-5f/tools/`，按当前 API 修正编译（不改测量口径）；三方构建 gallery 计时二进制，记录 `go version -m`。
- [ ] 确认 win-209（`ssh admin@192.168.3.209`）、WSL 可用；xtest 冒烟一次。

### Task 2: macOS（CPU、quartz、Metal 抽查）

- [ ] gallery 交互帧、空帧五对 AB/BA，对两个基线；首帧、主题切换、缩放切换；TableVirtual、TableFixed 单页。
- [ ] 5a/5c/5d 报告中移交的计时项逐条补测并对表（Task 4 小页面退回策略、Task 5 表格分阶段、5c Quartz 五对、5d gallery 计时）。
- [ ] 复杂度三档、规模无关 323 页、影子与像素对照。

### Task 3: Windows win-209（D3D11 桌面 GPU 全量 + Iris Xe 专项）与 Linux WSL（GL）

- [ ] 三端四项全量（render、ui、`tango_dev` ui、gallery）。
- [ ] D3D11、GL 的 gallery 五对、首帧/主题/缩放、两张表格页，对两个基线；Iris Xe 单独成表。

### Task 4: 开启 D3D11/GL 圆角图层

- [ ] 在 win-209、WSL 跑 `TestRoundedScrollViewportLayer` 的 GPU 读回版本（半径 4/8/12，DPI 1/1.25/1.5/2，整数与 0.5 像素偏移，LTR/RTL），差异在渲染器现有容差内后把能力位改为 true，单独提交；重跑该后端 gallery 像素与影子。

### Task 5: 内存

- [ ] 对 `3dc5afc5` 每节点内存（双 GC 后首帧、尺寸变化后）≤ +5%；10 分钟长跑（gallery 循环交互）堆与进程占用无增长趋势。

### Task 6: 报告

- [ ] `/Users/admin/min/outputs/tango-signals-5f/report.md`：逐项门槛表（通过/不通过、数值、原始数据链接）、不通过项分段与原因、开启的能力位提交、三端全量退出码。
