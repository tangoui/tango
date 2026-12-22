# Tango Signals 5e：文档、技能、模板、示例 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 文档、技能、模板、示例全部只用 Signals 新写法，新增 v1 迁移指南，并用扫描测试与代码块编译防止旧写法回流。

**Architecture:** 先写防回退扫描与文档代码块编译测试（红），再按目录分批改写到绿。迁移指南汇总 1c 迁移、5c/5d 新 API、一页办公试点 P1–P3 与滚动剖析（`outputs/tango-pilot-scroll/report.md`「试点侧建议」）得到的规则。

**Tech Stack:** Go 1.27、VitePress（`site/`）、`skills/tango`、`cmd/tan/templates`。

**Spec:** `docs/superpowers/specs/2026-12-21-signals-step5-components-design.md` §6.6、§7.5、§7.8。

## Global Constraints

- 范围只限 Signals 删掉的旧写法：`ui.State`、指针绑定（`&value` 传给组件）、`DataVersion`、`AppendFrom`，以及「改普通字段后 `Invalidate()`」的旧刷新方式。antd 6 改名留下的 `Deprecated` 别名不删、不扫描。
- `Runner.Invalidate()` 只在两种情况下保留：宿主层/外部数据唤醒（如 `hybrid` 模板、托盘回调改非信号状态），旁边注释说明理由；扫描测试用白名单表登记，白名单外出现即失败。
- 中英文档同步改；英文页与中文页结构一致。
- 文档里的 Go 代码块要能编译（片段可用约定的包裹注释标明省略的上下文）。
- `examples/` 全部编译、测试通过，只用新写法。
- 不改框架源码（`ui/` 等）；发现框架问题停下回报。
- 提交作者 `tango <903300326@qq.com>`，不加 AI 署名；本机同一时刻一个 Go 测试进程，`-p 1`，私有 GOCACHE。
- 单提交门禁：gofmt、`go build -p 1 ./...`、`apitxt -check`、`cmd/tan` 独立编译、扫描测试、代码块编译测试；最后跑一次 `examples/...` 全部测试与 gallery 全量。

## Review Focus

1. 文档片段只给了组件调用、省略了 `c`/信号声明 → 编译测试要支持约定的前置上下文，不能因为片段不完整就整体跳过（Task 1 断言跳过数为 0，除非显式标 `<!-- no-compile -->` 并登记原因）。
2. 英文页漏改、中文页已改 → 扫描同时覆盖 `site/en`（Task 1）。
3. `tan init` 生成的新项目能直接编译运行 → Task 4 对每个模板生成到临时目录并 `go build`。
4. 迁移指南里的「旧写法」示例本身会被扫描命中 → 指南中旧写法块用 `<!-- legacy -->` 标记豁免，且只允许出现在 `migrate-v1.md`（Task 1 断言）。
5. 技能文档被 AI 照抄 → `skills/tango` 的每个反例都配正例，且正例代码块参与编译（Task 3）。

---

### Task 1: 扫描测试与代码块编译（先红）

**Files:**
- Create: `internal/doccheck/scan_test.go`、`internal/doccheck/blocks.go`、`internal/doccheck/blocks_test.go`

**Interfaces:**
- Produces: `func ExtractGoBlocks(md []byte) []Block`（`Block{Line int; Code string; Mode string}`，Mode 来自紧邻的 HTML 注释：`""`、`"no-compile"`、`"legacy"`、`"snippet"`）；`snippet` 块包进固定前置（`package main; import "github.com/tangoui/tango/ui"; func _(c *ui.Context) { … }`）再编译。

- [ ] **Step 1：写测试** `TestNoRemovedAPIs`：扫描 `site`（含 `site/en`）、`skills`、`cmd/tan/templates`、`examples` 中的 `.md`/`.go`/模板文件，正则覆盖 `ui\.State\b`、`DataVersion\(`、`AppendFrom\(`、组件调用传 `&ident` 绑定；`Invalidate\(\)` 只允许出现在白名单表 `invalidateAllowed`（文件 → 理由）；`legacy` 块只允许在 `site/guide/migrate-v1.md` 与英文对应页。
- [ ] **Step 2：写测试** `TestDocGoBlocksCompile`：抽取全部 Go 代码块，写到临时模块（`replace` 指向仓库根）并 `go build`；`no-compile` 块必须登记在 `noCompileAllowed`（文件:行 → 理由），表外跳过即失败。
- [ ] **Step 3：运行**，记录红灯清单到 `outputs/tango-signals-5e/before.tsv`（这就是后续 Task 的工作清单）。
- [ ] **Step 4：提交**（测试先以 `t.Skip` 加环境变量 `TANGO_DOCCHECK=1` 开启，避免中途 CI 红；Task 5 移除 Skip）`test(doccheck): scan docs for removed Signals APIs and compile Go blocks`

### Task 2: site 指南与组件文档

**Files:**
- Modify: `site/guide/*.md`、`site/en/guide/*.md`、`site/components/*.md`、`site/en/components/*.md`（以 Task 1 清单为准）
- Create: `site/guide/migrate-v1.md`、`site/en/guide/migrate-v1.md`；修改 VitePress 侧栏配置加入口

**Interfaces:**
- Consumes: Task 1 的扫描与编译测试

- [ ] **Step 1：改指南**：`ui.md` 讲信号、`Field`、`Watch`、`Scope`/`Comp`、集合（`ui.Collection` 系）、`Post` 语义；删 `ui.State`、指针绑定、`DataVersion`、`AppendFrom` 的说明。
- [ ] **Step 2：改组件文档**：每页示例改新写法；大数据组件统一讲集合。
- [ ] **Step 3：写迁移指南**：旧→新对照表；常见陷阱（构建中写信号、闭包捕获、大数据用集合、`Field` 父信号用值类型、切片/map 原地改后显式发布、`Post` 回调改非信号状态需 `Invalidate`）；试点经验（高频视口状态拆独立信号、缩放独立信号、功能区独立作用域、不要用整窗 revision 广播）；逐步迁移顺序；每条配正例代码块（参与编译）。
- [ ] **Step 4：运行** 两个 doccheck 测试，`site` 部分归零；`cd site && npm run build`（若本地有依赖）确认站点能构建，无依赖则在报告注明。
- [ ] **Step 5：提交**（指南、组件文档、迁移指南分开提交）

### Task 3: skills/tango

**Files:**
- Modify: `skills/tango/SKILL.md`、`skills/tango/references/*.md`、`skills/tango/examples/*`

- [ ] **Step 1：** 全部改新写法；`ui-native.md` 加 `Field`/`Watch`/集合要点；`pitfalls.md` 加上述陷阱，每个反例配正例。
- [ ] **Step 2：运行** doccheck，`skills` 归零；`skills/tango/examples` 下示例 `go build`。
- [ ] **Step 3：提交** `docs(skills): teach Signals APIs and pitfalls`

### Task 4: cmd/tan 模板与 examples

**Files:**
- Modify: `cmd/tan/templates/**`、`examples/**`（以清单为准）
- Test: `cmd/tan` 现有模板测试；新增 `TestTemplatesBuild`（若已有等价测试则复用）

- [ ] **Step 1：** 模板改新写法；`hybrid` 的 `runner.Invalidate()` 若属外部数据唤醒则保留并注释、登记白名单。
- [ ] **Step 2：写/复用测试**：每个 Go 类模板 `tan init` 到临时目录（`replace` 指向仓库）后 `go build ./...`。
- [ ] **Step 3：** `examples/` 逐个改；`go test -p 1 ./examples/...` 全过。
- [ ] **Step 4：提交**（模板与示例分开）

### Task 5: 打开门禁与验收

- [ ] **Step 1：** 移除 doccheck 的 `t.Skip`，两个测试默认运行且通过；白名单表每项有理由。
- [ ] **Step 2：运行** 单提交门禁 + `go test -p 1 ./examples/...` + gallery 全量 + `cmd/tan` 测试（`GOWORK=off`）。
- [ ] **Step 3：** 写 `outputs/tango-signals-5e/report.md`：清单前后对比、白名单、迁移指南目录、站点构建结果、全量退出码。
- [ ] **Step 4：提交** `test(doccheck): enforce Signals-only docs`
