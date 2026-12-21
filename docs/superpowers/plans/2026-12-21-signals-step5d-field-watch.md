# Signals 5d：ui.Field、ui.Watch 与 Runner.Post Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 新增公开 API `ui.Field`、`ui.Watch`（及其接口 `ui.Watchable`），并让 `Runner.Post` 不再触发整树重建；以一页办公 Signals 试点的真实写法验证。

**Architecture:** `Field` 返回一个「透镜」信号：仍是 `*Signal[F]`（组件签名不变），内部以不导出的透镜变体读写 parent，读时只在字段值变化时通知。`Watch` 是基于现有 effect 机制的钩子，按源的版本号判断变化。`Post` 执行回调后只请求一帧，不再置 `invalidated`；回调里写的信号自行标脏。

**Tech Stack:** Go；`ui/signal.go`、`ui/hooks.go`、`ui/runner.go`（只动 `Post`）、`ui/internal/reactive`（如需）。

**Spec:** `docs/superpowers/specs/2026-12-21-signals-step5-components-design.md`（§6.5、§7.2、§7.3、§7.7）。`Runner.Post` 一项为主会话 2026-12-21 追加（来自一页办公试点报告 `/Users/admin/min/outputs/office-product/reports/signals-pilot/p0/report.md`）。

## Global Constraints

- 提交作者 `tango <903300326@qq.com>`（`git -c user.name=tango -c user.email=903300326@qq.com commit`），不加任何 AI 署名或 Co-Authored-By。
- 公开 API 只新增 `ui.Field`、`ui.Watch`、`ui.Watchable`；`go run ./internal/cmd/apitxt -check` 的金样按此更新（`api/stable/` 中只多这三项）。
- **并行约束**：5a 在 `signals/5a` 改 `ui/runner.go` 的绘制部分与 `ui/paint_*`，5c 在 `signals/5c` 改组件文件。本计划在 `ui/runner.go` 只改 `Post` 函数体，不碰其他行；不改组件文件，除 Task 1 Step 5 列出的 `.src` 直读点（如与 5c 冲突，停下报告）。
- 每个提交：`gofmt -l ui internal/render` 为空；`go build -p 1 ./...`；`go vet -p 1 ./ui/... ./uihost/... ./internal/render/...`；`GOOS=windows`、`GOOS=linux` 各 `go vet -p 1 ./ui/... ./internal/render/gpu/...`；`cd cmd/tan && GOWORK=off go build -p 1 -mod=readonly ./...`；四项全量 `go test -p 1 ./internal/render/... -count=1`、`go test -p 1 ./ui/... -count=1`、`go test -p 1 -tags tango_dev ./ui/... -count=1`（纯度与影子报告为空）、`go test -p 1 ./examples/ui-gallery/... -count=1`。
- 同一时刻只跑一个测试或基准进程，`-p 1`，独立 `GOCACHE`（用完删）。5a、5c 同时在本机跑测试，先确认负载与测试时段。
- 不改一页办公源码（试点由另一会话负责）。

## Review Focus

1. 两个组件分别绑同一结构体的两个字段，改其中一个：另一个组件的作用域不重跑（Task 1 测试）。
2. 应用 helper 通过 `parent.Update` 改字段后又调用自己的 `apply()`（一页办公 `shell/pdfright.go:167,178` 的模式）：绑定该字段的组件显示新值，且不重复触发（Task 1 测试）。
3. 同一个 `Field` 信号既被应用读（决定自己的模态标记）又被 Tango 控件写回关闭（`widget/dialog.go:58` 的模式）：关闭后应用读到 false，同帧内一致（Task 1 测试）。
4. 不可比较字段（切片、映射）：父值变化即通知，行为与文档一致，不 panic（Task 1 测试）。
5. `Post` 回调只改普通字段、不写信号：下一帧不会更新；文档写明改用信号或显式 `Invalidate`。开发版给出一次性诊断（Task 3）。

---

### Task 1：`ui.Field`

**Files:**
- Modify: `ui/signal.go`
- Create: `ui/field.go`、`ui/field_test.go`

**Interfaces:**
- Produces：`func Field[S, F any](parent *Signal[S], field func(*S) *F) *Signal[F]`。同一 parent、同一字段（字段偏移 + 字段类型）多次调用返回同一个 `*Signal[F]`。`field` 返回的指针不在 `*S` 内部时 panic，消息含类型名。

- [ ] **Step 1：写测试**（`ui/field_test.go`）：
  - `TestFieldIdentity`：同字段两次调用指针相等；不同字段不等；嵌套字段 `&s.Inner.Name` 可用。
  - `TestFieldReadWrite`：`Field(form, name).Set("x")` 后 `form.Peek().Name == "x"`，其他字段不变；`form.Set(...)` 后 `Field(...).Peek()` 读到新值。
  - `TestFieldNotifiesOnlyOnFieldChange`（Review Focus 1）：两个作用域分别读 `Name`、`Age` 字段信号，改 `Name` 后只有读 `Name` 的作用域重跑。
  - `TestFieldHelperUpdateThenApply`（Review Focus 2）、`TestFieldSharedOpenFlag`（Review Focus 3）：按试点报告中两处写法写成最小复现。
  - `TestFieldUncomparable`（Review Focus 4）：`[]string` 字段，父值任意变化都通知。
  - `TestFieldPanicsOutsideStruct`：`field` 返回外部变量地址时 panic。
  - 组件级：`Input(c, Field(form, …))`、`Checkbox`、`Select` 编辑后 parent 对应字段更新。
- [ ] **Step 2：运行确认失败**（`go test -p 1 ./ui/ -run TestField -count=1`，未定义）。
- [ ] **Step 3：实现**：`Signal[T]` 增加不导出的透镜变体（`Get`/`Peek`/`Set`/`Update`/`Notify` 及框架内部读写入口都经它分派）；透镜读 = 对 parent 的派生值（可比较字段按 `==` 判等），写 = `parent.Update(复制并改字段)`；缓存挂在 parent 上（并发安全）。
- [ ] **Step 4：审计 `.src` 直读**：`grep -n '\.src\b' ui/*.go` 中属于 `*Signal` 的直读（排除集合、JSONView 等自有 `src` 字段），全部改经分派入口，否则透镜信号传给这些组件会失效。逐个列在报告里。
- [ ] **Step 5：运行** `go test -p 1 ./ui/ -run 'TestField|Signal' -count=1` 通过。
- [ ] **Step 6：全部门禁后提交** `ui: add Field for binding struct fields`。

### Task 2：`ui.Watch`

**Files:**
- Modify: `ui/hooks.go`、`ui/signal.go`
- Create: `ui/watch_test.go`

**Interfaces:**
- Produces：
  ```go
  type Watchable[T any] interface { Get(*Context) T; watchVersion(*Context) uint64 }
  func Watch[T any](c *Context, src Watchable[T], fn func(newV, oldV T))
  ```
  `*Signal[T]`（含 `Field` 返回值）、`*Computed[T]` 实现 `Watchable`。`fn` 在帧提交后调用（与 `UseEffect` 同一时机），首次构建不调用；版本号变化即调用（`T` 不必可比较）；旧值为上次调用时（首次为首次构建时）的值。作用域卸载后不再调用。

- [ ] **Step 1：写测试**：`TestWatchSkipsFirst`、`TestWatchNewOld`（连续两次 Set，回调两次，新旧值正确）、`TestWatchCoalescesInFrame`（同帧两次 Set 只回调一次，旧值为帧前值）、`TestWatchComputedAndField`、`TestWatchStopsOnUnmount`、`TestWatchSliceValue`。
- [ ] **Step 2：运行确认失败。**
- [ ] **Step 3：实现**（基于现有 effect 观察者；版本号来自 `Source`/`Computed` 的版本）。
- [ ] **Step 4：运行通过，全部门禁后提交** `ui: add Watch for value change callbacks`。

### Task 3：`Runner.Post` 不再整树重建

**Files:**
- Modify: `ui/runner.go`（只改 `Post` 中 `fn()` 之后的 `r.Invalidate()`）
- Create: `ui/post_test.go`

- [ ] **Step 1：写测试**：`TestPostWritesSignalRebuildsReaderOnly`：1000 个作用域的页面，`Post` 回调里写一个只被一个作用域读的信号，下一帧只重跑该作用域、不是整树构建（断言重跑数 = 1，`fullBuild` 为假）。`TestPostWakesFrame`：回调不写信号也会请求一帧（窗口收到 `Invalidate`），但不重建。
- [ ] **Step 2：运行确认失败**（当前每次 `Post` 后整树构建）。
- [ ] **Step 3：实现**：`fn()` 后改为只请求一帧（与 `wakeSignals` 相同的唤醒方式），不置 `invalidated`。更新 `Post` 的注释：回调中改的状态须通过信号，宿主层变化显式调用 `Invalidate`。
- [ ] **Step 4：开发版诊断**（Review Focus 5）：`tango_dev` 下，`Post` 回调结束后若本帧既无脏作用域也无显式 `Invalidate`，记录一次诊断（同一调用点只记一次），文字提示改用信号。加 `TestPostDevDiagnostic`（`//go:build tango_dev`）。
- [ ] **Step 5：排查框架内与仓库内依赖旧行为的调用**（`ui/scope_touch.go`、`examples/`、`uihost/`），需要整树更新的改为显式 `Invalidate`，列在报告。
- [ ] **Step 6：全部门禁后提交** `ui: Post requests a frame without a full rebuild`。

### Task 4：文档与报告

- [ ] **Step 1：** `ui/AUTHORING.md` 与 `site/guide`（中英）中信号章节各加 `Field`、`Watch` 小节与 `Post` 语义说明（5e 会统一改写文档，这里只加这三项，避免与 5e 冲突；如 5e 已动同一文件，停下报告）。
- [ ] **Step 2：本机 gallery quartz 五对**（交互帧、空帧）对起点，两个汇总量 ≤ +3%。
- [ ] **Step 3：写报告** `/Users/admin/min/outputs/tango-signals-5d/report.md`（中文）：API、`.src` 审计清单、`Post` 调用排查清单、计时结果。
