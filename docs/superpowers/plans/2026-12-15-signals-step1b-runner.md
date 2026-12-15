# Signals 第 1 步 · 1b：公开原语与按作用域重跑的 Runner Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在 `ui` 包上线公开的信号原语（`Signal`、`Computed`、`UseSignal`、`UseComputed`、`UseEffect`）与显式作用域（`ui.Comp`、`ui.Scope`），把 Runner 从「每帧整棵重建」改为「按作用域重跑、其余保留」，同时保证不使用新原语的现有代码行为与 v0.8.4 完全一致。

**Architecture:** 每个 Runner 持有一张 `reactive.Graph`（1a 内核）。页面函数是根作用域；`ui.Comp`/`ui.Scope` 产生子作用域，每个作用域是一个 `reactive.Observer`，拥有自己的 ID 命名空间、出现次序计数、节点复用池、直接挂到宿主节点下的顶层节点区段、入口环境快照，以及「帧全局注册记录」（弹层、Esc 栈、焦点陷阱……）。每一轮按树序遍历作用域树（walk）：脏的作用域重跑，干净的作用域把上次的注册记录原样重放、节点子树原样保留。输入事件只标脏「拥有相关节点」或「上次读过该类输入」的作用域。旧式写法（指针绑定、`Invalidate`、`c.invalid`）一律退化为「全部作用域标脏」，与今天的整树重建等价，直到 1c 删除它们。

**Tech Stack:** Go 1.27，`ui/internal/reactive`（1a），标准库。

**Spec:** `docs/superpowers/specs/2026-12-15-signals-core-design.md`；1a 计划 `docs/superpowers/plans/2026-12-15-signals-step1a-kernel.md`；帧全局状态盘点要点 `/Users/admin/min/outputs/tango-signals-1a/1b-audit-notes.md`。

## 本计划相对设计文档的排期选择（不改需求，只定先后）

- **容器子内容闭包作为隐式作用域**（spec §6.4）放到 1d：1b 只有 `ui.Comp`、`ui.Scope` 和根作用域三种作用域。闭包作用域只影响性能粒度，不影响正确性；先把显式作用域做对，1d 在代表性组件上加闭包作用域并验收。
- **内置组件纯视觉状态在绘制阶段解析**（spec §6.4.2）放到 1d/第 5 步：现在 163 处 `interact` 在构建时取悬停/按下快照，1b 先用「悬停/按下/焦点变化时标脏新旧节点的所属作用域」保证正确；1d 在代表性组件上改为绘制阶段解析，第 5 步推广。
- **组件里直接读 `c.focus`/`c.hot`/`c.active`/`c.pointer` 字段**（共约 280 处）在 1b 不改，1c 机械地改成会登记依赖的访问器。1b 期间只有使用了 `ui.Comp`/`ui.Scope` 的新代码才可能受影响，开发版纯度检查（Task 9）兜底。
- 应用级 `ui.Effect` 不做：副作用一律 `ui.UseEffect`，应用级副作用写在根作用域里（spec §6.2 列了 `ui.Effect`，因其必须绑定某个 UI 线程，根作用域里的 `UseEffect` 已覆盖该用途）。

## Global Constraints

- 每个任务结束时：`go test ./ui/... -count=1` 全部通过，`go vet ./ui/...` 通过；不使用新原语的现有页面、组件、Driver 测试行为不变（这是 spec §3「`next` 每一步结束时整仓必须能编译、`go vet` 与 CI 通过」在 1b 的落实）。
- 公开 API 不暴露 `ui/internal/reactive` 的任何类型；改了公开 API 后运行 `go run ./internal/cmd/apitxt -w` 并把 `api/go` 变化一起提交，`go run ./internal/cmd/apitxt -check` 必须通过。
- 读信号登记依赖必须传 `c`：`s.Get(c)`；`Peek()`、`Set`、`Update` 不需要 `c`，可在任意 goroutine 调用（1a 汇报时已告知用户）。
- 快照语义：`Get(c)` 返回「本窗口最近一次排空收件箱时」的值；某信号在本窗口**首次**被读时，取读时的共享值（1a 内核行为，预检确认）。因此同一轮内对已读过的信号 `Set` 后再 `Get(c)` 读到旧值；读改写用 `Update`。
- 值相等判断（`Signal`、`Computed`、`Comp` 入参通用）：静态类型 `Comparable()` 为真时用 `any(a) == any(b)`，并用 `recover` 兜住动态值不可比较的 panic（如 `struct{ V any }` 里装着切片），panic 一律按「已变化」处理；静态类型不可比较时总按已变化处理。
- **帧起因判定（预检后定稿）**：一帧只有在「起因全部已知且都是定向的」时才走定向模式（只跑脏作用域）——定向起因只有两种：信号唤醒（`sigPending`）和作用域自己安排的动画/定时唤醒（`schedPending`，Task 7 引入）。其余任何情况（有输入事件以外的未知起因、主动调用 `Frame` 却没有任何起因、`Invalidate`、`c.invalid`、环境变化）一律 `markAllDirty()`，与今天「每次 `Frame` 都整树构建」等价。很多现有测试直接改普通变量后调用 `d.Frame()`，依赖的正是这条。输入事件由 Task 6 改为定向标脏；Task 6 之前也按 `markAllDirty()` 处理。
- **输入帧的第二轮（预检后定稿）**：现在一帧处理了输入后，即使 `c.invalid` 为假也会再构建一次（清空输入后），旧页面靠它在点击帧就显示新文字。新循环保留这条：某一轮消费了输入，则下一轮把本轮运行过的作用域再标脏一次（输入已清空）。只有根作用域时与现在完全一致。
- Graph 的 wake 回调只设原子标记并调用 `Window.Invalidate()`，不得用 `Runner.Post`（无头模式下 `Post` 在调用方同步执行，见 1a 注意点）。
- 级联上限：每帧最多 3 轮（与现在「最多 build 3 次」一致）；超过时剩余脏作用域留到下一帧，开发版（`tango_dev`）打印一次报告。
- 只借 Compose/Vue/Solid/Preact 思路，实现按 Tango 风格自研。
- 提交作者 `tango <903300326@qq.com>`，不加 Claude 署名；每任务提交前 `gofmt -l ui` 为空；最后一个任务额外跑 `GOOS=windows go vet ./ui/...`、`GOOS=linux go vet ./ui/...`、`GOOS=android go vet ./ui/...`、`cd cmd/tan && GOWORK=off go build -mod=readonly ./...`。
- 不推送；工作在从 `next` 拉出的分支上，完成后由主会话合入 `next`。

## Review Focus

1. **作用域被条件移除后再加回来**：应视为重新挂载，`UseSignal` 回到初值、`UseEffect` 先清理再重新执行；不能复活旧状态，也不能漏清理。→ Task 3 `TestScopeRemountResetsState`，Task 8 `TestUseEffectCleanupOnUnmount`。
2. **列表里用带 key 的 `ui.Scope` 并重排**：key 相同的行保留各自状态；不带 key 的按出现次序认身份（与今天 `ui.Key` 之外的行为一致）。→ Task 3 `TestKeyedScopeKeepsStateOnReorder`。
3. **作用域内打开的弹窗/下拉在该作用域长期不重跑时**：弹层仍显示、Esc 仍关闭最上层、焦点陷阱仍生效、原生视图不被移除。→ Task 5 `TestOverlayInSkippedScopeStaysLive` 等。
4. **后台 goroutine 在一帧构建进行中 `Set`**：本轮看到的是一致快照，新值在下一轮/下一帧出现，绝不出现一半新一半旧。→ Task 2 `TestBackgroundSetDuringBuildIsSnapshot`。
5. **切换主题、改窗口大小、改缩放**：所有作用域（含入参未变、未标脏的 `ui.Comp`）都按新环境重建。→ Task 4 `TestEnvChangeRebuildsSkippedComp`。

---

## File Structure

| 文件 | 职责 |
|---|---|
| `ui/signal.go` | 公开 `Signal[T]`、`NewSignal`、`Computed[T]`、`NewComputed`；graph↔Context 映射；相等判断 |
| `ui/scope.go` | 内部 `rscope` 类型、作用域运行（内联/单独）、walk 遍历、卸载、宿主区段 `scopeSlot` |
| `ui/comp.go` | 公开 `Comp`、`Scope`；入参安全比较；环境快照 |
| `ui/scope_log.go` | 帧全局注册记录与重放 |
| `ui/scope_input.go` | 输入事件到作用域的标脏规则、输入读取登记 |
| `ui/hooks.go` | 公开 `UseSignal`、`UseComputed`、`UseEffect`；按调用次序的槽位 |
| `ui/purity_dev.go` / `ui/purity_release.go` | 纯度检查（`tango_dev` 构建标签）与发布版空实现 |
| `ui/runner.go`、`ui/context.go`、`ui/node_reuse.go`、`ui/choice.go`（lazy）、`ui/overlay.go`、`ui/layers.go`、`ui/focus.go`、`ui/a11y_tree.go`、`ui/native_view.go`、`ui/titlebar.go`、`ui/input_hook.go`、`ui/tab_capture.go`、`ui/escape_claim.go`、`ui/textstate.go`、`ui/hotkey_input.go`、`ui/back.go`、`ui/anim.go` | 接入作用域（见各任务） |
| `ui/internal/reactive/source.go` | 新增导出 `Release(g)`（释放某图上的镜像） |
| 测试：`ui/signal_test.go`、`ui/scope_test.go`、`ui/comp_test.go`、`ui/scope_log_test.go`、`ui/scope_input_test.go`、`ui/hooks_test.go`、`ui/purity_dev_test.go`、`ui/scope_bench_test.go` | |

---

### Task 1: 根作用域与按轮驱动的帧循环

**Files:**
- Create: `ui/scope.go`
- Modify: `ui/runner.go`（`NewRunner`、`Frame` 的构建循环 :339-349、`build` :655、`Close`、`Invalidate`）、`ui/context.go`（`Context` 增字段）、`ui/node_reuse.go`、`ui/internal/reactive/graph.go`（拆出 `Stop()`）、`ui/internal/reactive/source.go`（通知时移除已停止图的订阅）
- Test: `ui/scope_test.go`

**Interfaces:**
- Consumes: `reactive.NewGraph`、`Graph.Drain`、`Graph.TakeDirty`、`Graph.NewObserver`、`Observer.Run/MarkDirty/Dirty/Dispose`、`Graph.Close`。
- Produces（内部）：
  - `type rscope struct`，至少含：`obs *reactive.Observer`、`parent *rscope`、`kids []*rscope`、`kidByID map[ID]*rscope`、`ns ID`、`host *node`、`tops []*node`、`counters map[ID]int`、`nodes, nextNodes map[ID]*node`（本作用域节点复用池）、`entry scopeEntry`、`depth int`、`runs uint64`、`body func()`、`disposed bool`。
  - `Context` 新字段：`graph *reactive.Graph`、`rs *rscope`（当前作用域）、`rootScope *rscope`。
  - `func (r *Runner) markAllDirty()` — 所有存活作用域 `MarkDirty`。
  - `func (r *Runner) walkRound() (ran bool)` — 执行一轮：`Drain` → `TakeDirty` → 若有脏作用域则做本轮重置（即现 `build()` 开头那批重置，见 :657-685）→ `walk(root)` → 跑 `deferred` → `renderGlobals` → 再跑 `deferred` → `checkShown`。无脏作用域返回 false 且不做任何重置。
  - `Runner` 新字段：`sigPending atomic.Bool`（wake 回调设置）。

- [ ] **Step 1: 写失败测试**

```go
func TestRootSkipsBuildWhenOnlySignalsWoke(t *testing.T) {
	builds := 0
	d := NewDriver(func(c *Context) { builds++; Text(c, "x") }, DriverOptions{})
	d.Frame()
	d.Runner().sigPending.Store(true) // 模拟一次只来自信号的唤醒，且没有作用域读过该信号
	d.Frame()
	if builds != 1 { t.Fatalf("builds=%d, want 1 (no scope read s)", builds) }
	if _, ok := d.FindText("x"); !ok { t.Fatal("retained tree must still paint") }
}

func TestInvalidateRebuildsEverything(t *testing.T) {
	builds := 0
	d := NewDriver(func(c *Context) { builds++; Text(c, "x") }, DriverOptions{})
	d.Frame()
	d.Runner().Invalidate()
	d.Frame()
	if builds != 2 { t.Fatalf("builds=%d, want 2", builds) }
}

func TestEventFrameRebuildsRootTwice(t *testing.T) { // 等价性：旧式页面在点击帧就显示新文字
	clicks, builds := 0, 0
	d := NewDriver(func(c *Context) {
		builds++
		Text(c, fmt.Sprintf("n=%d", clicks)) // 先画状态
		if Button(c, "b").Clicked() { clicks++ } // 后改普通变量
	}, DriverOptions{})
	d.Frame()
	builds = 0
	r, _ := d.Find("b")
	d.Click(r.Center()) // Click 内部会跑帧；若不跑，再调用一次 d.Frame()
	if clicks != 1 { t.Fatalf("clicks=%d", clicks) }
	if _, ok := d.FindText("n=1"); !ok { t.Fatal("click frame must already show n=1 (second pass)") }
}

func TestExplicitFrameWithoutCauseRebuilds(t *testing.T) { // 现有测试改普通变量后直接 Frame
	v := "a"
	d := NewDriver(func(c *Context) { Text(c, v) }, DriverOptions{})
	d.Frame()
	v = "b"
	d.Frame()
	if _, ok := d.FindText("b"); !ok { t.Fatal("frame without a known cause must rebuild everything") }
}

func TestCloseReleasesGraphWithoutFurtherFrames(t *testing.T) {
	shared := NewSignal(1) // Task 2 之前用内核 reactive.NewSource 直接构造并在页面里 Read(c.graph)；Task 2 完成后改成公开 API
	sq := NewComputed(func(c *Context) int { return shared.Get(c) * 2 })
	d := NewDriver(func(c *Context) { _ = shared.Get(c); _ = sq.Get(c) }, DriverOptions{})
	d.Frame()
	g := d.Runner().c.graph
	wg := weak.Make(g)
	done := make(chan struct{})
	go func() { d.Runner().Close(); close(done) }() // 之后不再 Frame、不再写信号
	<-done
	if n := shared.src.SubscriberCount(); n != 0 { t.Fatalf("source still subscribed by %d graphs", n) }
	if n := sq.instanceCount(); n != 0 { t.Fatalf("computed keeps %d per-graph instances", n) }
	g, d = nil, nil
	runtime.GC(); runtime.GC()
	if wg.Value() != nil { t.Fatal("closed runner's graph still reachable") }
}

func TestCloseDuringBuildCleansUpWhenFrameExits(t *testing.T) { // -race
	shared := NewSignal(1)
	inBuild, release := make(chan struct{}), make(chan struct{})
	first := true
	d := NewDriver(func(c *Context) {
		_ = shared.Get(c)
		if first { first = false; return }
		close(inBuild); <-release // 第二帧停在构建中
	}, DriverOptions{})
	d.Frame()
	g := d.Runner().c.graph
	frameDone := make(chan struct{})
	go func() { d.Runner().Invalidate(); d.Frame(); close(frameDone) }()
	<-inBuild
	d.Runner().Close() // 帧还在构建：不得等待、不得立即释放图
	if g.Closed() { t.Fatal("graph closed while a frame was still building") }
	close(release); <-frameDone
	if !g.Closed() { t.Fatal("frame exit must run the pending graph close") }
	if n := shared.src.SubscriberCount(); n != 0 { t.Fatalf("still subscribed: %d", n) }
}

func TestInvalidFlagCascadeCappedAtThreeRounds(t *testing.T) {
	builds := 0
	d := NewDriver(func(c *Context) { builds++; c.invalid = true }, DriverOptions{})
	d.Frame()
	if builds != 3 { t.Fatalf("builds=%d, want 3 (same cap as before)", builds) }
}
```

（`TestCloseReleasesGraphWithoutFurtherFrames` 依赖 Task 2 的公开 `NewSignal`/`NewComputed`：可以把它放在 Task 2 里写并通过，Task 1 先用内核类型写一个等价的版本；`SubscriberCount`、`instanceCount` 是测试专用只读计数。）

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/ -run 'TestRootSkips|TestInvalidateRebuilds|TestEventFrame|TestExplicitFrame|TestCloseReleases|TestCloseDuringBuild|TestInvalidFlag' -count=1`
Expected: FAIL（`sigPending` 未定义）

- [ ] **Step 3: 实现**

- `NewRunner` 建图：`reactive.NewGraph(func(){ if r.closed.Load() { return }; r.sigPending.Store(true); if w := r.win; w != nil { w.Invalidate() } })`；建根作用域（depth 0，body 为 `r.page(c)`）。
- **关闭（第三次预检后定稿：帧准入与关闭交接）**：`Runner.Close` 仍可从任意 goroutine 调用，且**不等待**正在运行的页面（避免页面等待关闭返回时死锁）。
  - `Runner` 增加 `life sync.Mutex`、`inUI int`、`closePending bool`、`graphClosed bool`。
  - 所有会读写图的 UI 线程入口（`Frame`，以及 `Post` 投递的任务执行体）都用 `enterUI()/exitUI()` 包住：`enterUI` 加锁，若已关闭则返回 false（调用方直接返回，但若图尚未清理且 `inUI == 0` 则由它执行清理），否则 `inUI++`；`exitUI` 加锁 `inUI--`，若 `inUI == 0 && closePending` 则取走标记，解锁后执行 `closeGraph()`。
  - `Close`：先 `Graph.Stop()`（任意 goroutine：停止接收 `Post`、丢弃收件箱、不再唤醒；从 1a `Close` 中把加锁那段拆出来）。`Stop` 后 `Graph.Stopped()` 为真，`Graph.Closed()` 只在 `Close()` 完成全部释放后才为真（调整 1a 中 `Closed()` 的含义，相应更新内核测试），再加锁：若 `inUI > 0` 置 `closePending = true` 后返回（由正在运行的帧在退出时清理）；否则标记 `graphClosed` 后解锁，在调用方直接执行 `closeGraph()`。
  - `closeGraph()`：`Graph.Close()` + 从「图→Context」映射删除本图；由上面的锁保证只执行一次、且不与任何 UI 入口重叠。
  - 不再依赖 UI 线程投递或 `UIPoster`（`Thread.Stop` 后仍可能在跑最后一帧、宿主 closing 后 `PostUI` 会丢弃，二者都不能作为清理入口）。
  - 跨图共享的结构（`Source` 订阅表、`Computed` 每图实例表）有自己的锁，`Graph.Close` 释放它们线程安全。
- `Frame` 中把 `for pass := 0; ; pass++ { build ... }` 换成：按 Global Constraints 的「帧起因判定」决定定向还是 `markAllDirty()`（`targeted := (sigPending || schedPending) && !invalidated && !had && !animatingAtStart && 尺寸/缩放/安全区/键盘遮挡/主题与上一帧相同`；本任务还没有 `schedPending`，按 false）。然后最多 3 轮 `walkRound()`；第 2 轮起先 `clearFrameInput()`；按「输入帧的第二轮」规则，消费过输入的那一轮之后把其运行过的作用域再标脏；本轮内 `c.invalid` 被置位则 `markAllDirty()`。
- `build()` 拆成「本轮重置」与「walk」两半；`c.pass++` 每轮一次。归属要分清：根节点与构建游标的重置（:662-671 的 `counters`、`resetRootEnv`、节点复用、`c.root`/`c.cur`/`c.scope`）属于**根作用域运行**，只在根作用域重跑时做；注册表类重置（:672-685 的 `overlays`、`escNext`/`escPending`、`backNext`、`shortcutCaptureNext`、`wantText`、`ime.want`/`imagePaste`、`traps`、`semOver`、`deferred`，以及 :657 的终端 handler）属于**本轮重置**，有脏作用域的每一轮都做。
- `node_reuse.go`：节点复用池改为挂在 `c.rs` 上（`beginNodeReuse` 在作用域开始运行时做，`takeNode` 查 `c.rs.nodes`）。本任务只有根作用域，行为不变。

- [ ] **Step 4: 运行确认通过并跑全量**

Run: `go test ./ui/ -run 'TestRootSkips|TestInvalidateRebuilds|TestEventFrame|TestExplicitFrame|TestCloseReleases|TestCloseDuringBuild|TestInvalidFlag' -count=1 && go test ./ui/... -count=1 && go test ./ui/internal/reactive/ -race -count=3`
Expected: PASS（全量无回归）

- [ ] **Step 5: 提交**

```bash
git add ui && git -c user.name=tango -c user.email=903300326@qq.com commit -m "ui: root reactive scope and round-based frame loop"
```

---

### Task 2: 公开 Signal / Computed，读取登记依赖

**Files:**
- Create: `ui/signal.go`
- Test: `ui/signal_test.go`

**Interfaces:**
- Consumes: `reactive.NewSource`、`Source.Read/Peek/Set/Update`、`reactive.NewComputed`、`Computed.Read`；Task 1 的 `c.graph`。
- Produces（公开）：
  - `type Signal[T any] struct{ /* 未导出 */ }`
  - `func NewSignal[T any](v T) *Signal[T]`
  - `func (s *Signal[T]) Get(c *Context) T` — UI 线程；当前作用域登记依赖；非 UI 线程调用时开发版报告（复用 `c.checkThread`）。
  - `func (s *Signal[T]) Peek() T`、`func (s *Signal[T]) Set(v T)`、`func (s *Signal[T]) Update(f func(old T) T)` — 任意 goroutine。
  - `type Computed[T any] struct{ /* 未导出 */ }`
  - `func NewComputed[T any](fn func(c *Context) T) *Computed[T]` — 每窗口各算一份。
  - `func (m *Computed[T]) Get(c *Context) T`
- 相等判断：按 Global Constraints 的「值相等判断」，与 Task 4 的 `propsEqual` 共用同一个函数。
- graph→Context：包级 `sync.Map`（`*reactive.Graph` → `*Context`），Runner 建图时登记、关闭时删除；`NewComputed` 的包装函数据此把 `fn(g)` 转成 `fn(c)`。

- [ ] **Step 1: 写失败测试**

```go
func TestSignalSetFromBackgroundRequestsFrameAndRebuilds(t *testing.T) {
	s := NewSignal("a")
	d := NewDriver(func(c *Context) { Text(c, s.Get(c)) }, DriverOptions{})
	d.Frame()
	done := make(chan struct{})
	go func() { s.Set("b"); close(done) }()
	<-done
	if !d.NeedsFrame() { t.Fatal("background Set must request a frame") }
	d.Frame()
	if _, ok := d.FindText("b"); !ok { t.Fatal("new value not shown") }
}

func TestSignalEqualSetNoWake(t *testing.T) {
	s := NewSignal(1)
	d := NewDriver(func(c *Context) { Text(c, fmt.Sprint(s.Get(c))) }, DriverOptions{})
	d.Frame()
	s.Set(1)
	if d.NeedsFrame() { t.Fatal("equal Set must not request a frame") }
}

type anyBox struct{ V any }

func TestDynamicUncomparableValueNoPanic(t *testing.T) {
	s := NewSignal(anyBox{V: []int{1}})
	d := NewDriver(func(c *Context) { _ = s.Get(c) }, DriverOptions{})
	d.Frame()
	s.Set(anyBox{V: []int{1}}) // 不得 panic，按已变化处理
	if !d.NeedsFrame() { t.Fatal("uncomparable dynamic value must count as changed") }
}

func TestSliceSignalAlwaysNotifies(t *testing.T) {
	s := NewSignal([]int{1})
	builds := 0
	d := NewDriver(func(c *Context) { builds++; _ = s.Get(c) }, DriverOptions{})
	d.Frame()
	s.Set([]int{1})
	if !d.NeedsFrame() { t.Fatal("non-comparable types must always notify") }
	d.Frame()
	if builds != 2 { t.Fatalf("builds=%d", builds) }
}

func TestBackgroundSetDuringBuildIsSnapshot(t *testing.T) {
	a := NewSignal(0)
	var seen [][2]int
	d := NewDriver(func(c *Context) {
		x := a.Get(c)
		a.Set(x + 100) // 模拟构建中途的并发写（同线程写同样只在下一轮可见）
		seen = append(seen, [2]int{x, a.Get(c)})
	}, DriverOptions{})
	d.Frame()
	for _, p := range seen { if p[0] != p[1] { t.Fatalf("read changed within one round: %v", p) } }
}

func TestComputedPerWindow(t *testing.T) {
	n := NewSignal(2)
	sq := NewComputed(func(c *Context) int { return n.Get(c) * n.Get(c) })
	d1 := NewDriver(func(c *Context) { Text(c, fmt.Sprint(sq.Get(c))) }, DriverOptions{})
	d2 := NewDriver(func(c *Context) { Text(c, fmt.Sprint(sq.Get(c))) }, DriverOptions{})
	d1.Frame(); d2.Frame()
	n.Set(3)
	d1.Frame(); d2.Frame()
	if _, ok := d1.FindText("9"); !ok { t.Fatal("d1") }
	if _, ok := d2.FindText("9"); !ok { t.Fatal("d2") }
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/ -run 'TestSignal|TestSlice|TestDynamic|TestBackgroundSet|TestComputedPerWindow' -count=1`
Expected: FAIL（`undefined: NewSignal`）

- [ ] **Step 3: 实现 `ui/signal.go`**（读取在 `c.rs` 的观察者下进行由内核追踪栈保证；walk 运行作用域时用 `Observer.Run` 包住 body）

- [ ] **Step 4: 运行确认通过 + 全量 + API 金样**

Run: `go test ./ui/... -count=1 && go run ./internal/cmd/apitxt -w && go run ./internal/cmd/apitxt -check`
Expected: PASS；`api/go` 出现新增符号

- [ ] **Step 5: 提交**

```bash
git add ui api && git -c user.name=tango -c user.email=903300326@qq.com commit -m "ui: public Signal and Computed"
```

---

### Task 3: `ui.Scope` 子作用域：独立重跑、宿主区段、卸载

**Files:**
- Create: `ui/comp.go`（本任务只放 `Scope`）
- Modify: `ui/scope.go`、`ui/context.go`（`add` 记录 `node.rs`；`newID` 用 `c.rs.counters`；`node` 增 `rs *rscope`、`slots []scopeSlot`）、`ui/choice.go`（`lazy` 捕获并恢复 `c.rs`）
- Test: `ui/scope_test.go`

**Interfaces:**
- Consumes: Task 1、2。
- Produces:
  - 公开 `func Scope(c *Context, key any, fn func())` — 以 `hashID(c.scope, "scope", fmt.Sprint(key))` 为身份；进入后 `c.scope` 为该作用域的 `ns`，因此其内部节点 ID 与父级、兄弟互不共享计数。父作用域重跑时 `Scope` 总是随之重跑（闭包可能捕获父级局部变量）；它带来的好处是：只有它读到的信号变化时，可以**单独**重跑而不连带父级。
  - `type scopeSlot struct{ at int; s *rscope }` — 宿主节点 `N.kids[at : at+len(s.tops)]` 属于子作用域 `s`。
  - `type scopeEntry struct` — 单独重跑所需的入口快照：`env *env`、`th *theme.Theme`、`rtl bool`、`disabledDepth int`、`itemStatus`（同 `Context.itemStatus` 类型）、`avatarOverflow`（同 `Context.avatarOverflow` 类型）、`overlay *node`（所在弹层根，nil 为主层）、`navCfg navConfig`、`hasNavCfg bool`。
  - `func (c *Context) runScope(s *rscope, inline bool)` — `inline`：由父级在调用处执行，记录 `host = c.cur`、入口快照与在宿主中的 `slot`；非 `inline`（walk 中单独重跑）：按 `entry` 恢复 Context（`curOverlay` 由 `entry.overlay` 在当前 `c.overlays` 中查下标），在 `Observer.Run` 下执行 body，结束后用新 `tops` 替换宿主 `kids` 中旧区段，并平移该宿主后续 `slots[i].at`、修正后续兄弟 `ordinal`。
  - 卸载：父作用域运行结束时，本次未再产出的子作用域递归 `dispose`（观察者 `Dispose`、从 `kidByID` 删除、释放其节点池）。

- [ ] **Step 1: 写失败测试**

```go
func TestScopeRerunsAlone(t *testing.T) {
	a, b := NewSignal(0), NewSignal(0)
	var root, ra, rb int
	d := NewDriver(func(c *Context) {
		root++
		Column(c, func() {
			Scope(c, "a", func() { ra++; Text(c, fmt.Sprintf("a=%d", a.Get(c))) })
			Text(c, "middle")
			Scope(c, "b", func() { rb++; Text(c, fmt.Sprintf("b=%d", b.Get(c))) })
		})
	}, DriverOptions{})
	d.Frame()
	a.Set(1)
	d.Frame()
	if root != 1 || ra != 2 || rb != 1 { t.Fatalf("root=%d a=%d b=%d", root, ra, rb) }
	for _, s := range []string{"a=1", "middle", "b=0"} { if _, ok := d.FindText(s); !ok { t.Fatalf("missing %q", s) } }
	ra0, _ := d.FindText("a=1"); m, _ := d.FindText("middle")
	if !(ra0.Y < m.Y) { t.Fatal("scope output must stay in its slot before 'middle'") }
}

func TestScopeGrowsAndShrinksInPlace(t *testing.T) {
	n := NewSignal(1)
	d := NewDriver(func(c *Context) {
		Column(c, func() {
			Text(c, "top")
			Scope(c, "list", func() { for i := 0; i < n.Get(c); i++ { Text(c, fmt.Sprintf("row%d", i)) } })
			Text(c, "bottom")
		})
	}, DriverOptions{})
	d.Frame()
	n.Set(3); d.Frame()
	r2, _ := d.FindText("row2"); bt, _ := d.FindText("bottom")
	if !(r2.Y < bt.Y) { t.Fatal("grown rows must sit before bottom") }
	n.Set(0); d.Frame()
	if _, ok := d.FindText("row0"); ok { t.Fatal("rows must be removed") }
	n.Set(2); d.Frame() // 空区段之后再长出来，仍在 top 与 bottom 之间
	r1, _ := d.FindText("row1"); tp, _ := d.FindText("top"); bt, _ = d.FindText("bottom")
	if !(tp.Y < r1.Y && r1.Y < bt.Y) { t.Fatal("regrown rows out of place") }
}

func TestScopeRemountResetsState(t *testing.T) {
	show := NewSignal(true)
	d := NewDriver(func(c *Context) {
		if show.Get(c) { Scope(c, "x", func() { Text(c, "x") }) }
	}, DriverOptions{})
	d.Frame()
	s := d.Runner().c.rootScope.kidByID
	if len(s) != 1 { t.Fatal("scope not mounted") }
	show.Set(false); d.Frame()
	if len(d.Runner().c.rootScope.kidByID) != 0 { t.Fatal("scope not unmounted") }
	if d.Runner().c.graph.ObserverCount() != 1 { t.Fatal("observer leaked") } // 需在 reactive 增加只读计数方法，测试专用
}

func TestKeyedScopeKeepsStateOnReorder(t *testing.T) {
	order := NewSignal([]string{"a", "b"})
	d := NewDriver(func(c *Context) {
		for _, k := range order.Get(c) {
			Scope(c, k, func() {
				st := State[int](c, hashID(c.scope, "n"), func() int { return 10 })
				if k == "b" && *st == 10 { *st = 99 } // 只有 b 的状态被改过
				Text(c, fmt.Sprintf("%s:%d", k, *st))
			})
		}
	}, DriverOptions{})
	d.Frame()
	order.Set([]string{"b", "a"}); d.Frame()
	for _, want := range []string{"b:99", "a:10"} { if _, ok := d.FindText(want); !ok { t.Fatalf("keyed state lost on reorder: missing %q", want) } }
}
```

（`ObserverCount`、`MirrorCount` 是给测试用的只读计数，加在 `reactive.Graph` 上。）

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/ -run 'TestScope|TestKeyedScope' -count=1`
Expected: FAIL（`undefined: Scope`）

- [ ] **Step 3: 实现**（`ui.Key` 保持原样，1c 再决定是否并入 `Scope`）

- [ ] **Step 4: 运行确认通过 + 全量 + API 金样**

Run: `go test ./ui/... -count=1 && go run ./internal/cmd/apitxt -w && go run ./internal/cmd/apitxt -check`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add ui api && git -c user.name=tango -c user.email=903300326@qq.com commit -m "ui: ui.Scope child scopes with in-place rerun and unmount"
```

---

### Task 4: `ui.Comp`：入参与环境未变时整块跳过

**Files:**
- Modify: `ui/comp.go`、`ui/scope.go`
- Test: `ui/comp_test.go`

**Interfaces:**
- Consumes: Task 3 的 `runScope`、`scopeEntry`、`scopeSlot`。
- Produces（公开）：`func Comp[P comparable](c *Context, fn func(c *Context, p P), p P)`
  - 身份：`base = hashID(c.scope, "comp", reflect.ValueOf(fn).Pointer())`，再按父作用域计数取出现次序（与节点 ID 同规则）。
  - 跳过条件（全部满足）：子作用域未脏；`fn` 指针相同；`propsEqual(old, p)`；当前入口快照与上次 `entry` 相等（`env` 指针、`th` 指针、`rtl`、`disabledDepth > 0`、`itemStatus`、`avatarOverflow`、`overlay`、`navCfg`）。
  - 跳过时：把上次的 `tops` 追加到 `c.cur.kids` 并登记 `slot`（节点子树原样保留，不 reset），注册记录由 Task 5 的重放处理。
  - `func propsEqual(a, b any) (eq bool)` — `defer recover()`：比较 panic（接口里装着函数/切片/map）时返回 false，开发版按调用位置报告一次。

- [ ] **Step 1: 写失败测试**

```go
type labelProps struct{ Text string }

func TestCompSkipsWhenPropsUnchanged(t *testing.T) {
	other := NewSignal(0)
	runs := 0
	card := func(c *Context, p labelProps) { runs++; Text(c, p.Text) }
	d := NewDriver(func(c *Context) {
		Text(c, fmt.Sprint(other.Get(c))) // 根读 other → 根重跑
		Comp(c, card, labelProps{"hello"})
	}, DriverOptions{})
	d.Frame()
	other.Set(1); d.Frame()
	if runs != 1 { t.Fatalf("card ran %d times, want 1 (props equal)", runs) }
	if _, ok := d.FindText("hello"); !ok { t.Fatal("skipped comp output must remain") }
}

func TestCompRerunsWhenPropsChange(t *testing.T) {
	txt := NewSignal("a")
	runs := 0
	card := func(c *Context, p labelProps) { runs++; Text(c, p.Text) }
	d := NewDriver(func(c *Context) { Comp(c, card, labelProps{txt.Get(c)}) }, DriverOptions{})
	d.Frame()
	txt.Set("b"); d.Frame()
	if runs != 2 { t.Fatalf("runs=%d", runs) }
	if _, ok := d.FindText("b"); !ok { t.Fatal() }
}

func TestCompRerunsAloneOnOwnSignal(t *testing.T) {
	inner := NewSignal(0)
	root := 0
	card := func(c *Context, _ struct{}) { Text(c, fmt.Sprint(inner.Get(c))) }
	d := NewDriver(func(c *Context) { root++; Comp(c, card, struct{}{}) }, DriverOptions{})
	d.Frame()
	inner.Set(5); d.Frame()
	if root != 1 { t.Fatalf("root reran %d", root) }
	if _, ok := d.FindText("5"); !ok { t.Fatal() }
}

func TestCompDisabledWrapperNotSkipped(t *testing.T) {
	dis := NewSignal(false)
	var sawDisabled []bool
	card := func(c *Context, _ struct{}) { b := Button(c, "x"); sawDisabled = append(sawDisabled, b.n.disabled) }
	d := NewDriver(func(c *Context) {
		Disabled(c, dis.Get(c), func() { Comp(c, card, struct{}{}) })
	}, DriverOptions{})
	d.Frame()
	dis.Set(true); d.Frame()
	if len(sawDisabled) != 2 || !sawDisabled[1] { t.Fatalf("Disabled change must rerun comp: %v", sawDisabled) }
}

func TestEnvChangeRebuildsSkippedComp(t *testing.T) {
	runs := 0
	card := func(c *Context, _ struct{}) { runs++; Text(c, "t") }
	d := NewDriver(func(c *Context) { Comp(c, card, struct{}{}) }, DriverOptions{})
	d.Frame()
	d.SetTheme(theme.ElementPlus())
	d.Frame()
	d.Resize(800, 600)
	d.Frame()
	d.Runner().SetUIScale(1.25)
	d.Frame()
	if runs != 4 { t.Fatalf("runs=%d, theme, size and UI scale changes must rebuild all scopes", runs) }
}

type fnProps struct{ OnClick any }

func TestUncomparablePropsTreatedAsChanged(t *testing.T) {
	other := NewSignal(0)
	runs := 0
	card := func(c *Context, p fnProps) { runs++ }
	d := NewDriver(func(c *Context) { _ = other.Get(c); Comp(c, card, fnProps{OnClick: func() {}}) }, DriverOptions{})
	d.Frame()
	other.Set(1); d.Frame() // 不得 panic
	if runs != 2 { t.Fatalf("runs=%d", runs) }
}
```

（签名 `Disabled(c, on, fn)`，见 context.go:471。）

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/ -run 'TestComp|TestEnvChange|TestUncomparable' -count=1`
Expected: FAIL（`undefined: Comp`）

- [ ] **Step 3: 实现**

- [ ] **Step 4: 运行确认通过 + 全量 + API 金样**

Run: `go test ./ui/... -count=1 && go run ./internal/cmd/apitxt -w && go run ./internal/cmd/apitxt -check`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add ui api && git -c user.name=tango -c user.email=903300326@qq.com commit -m "ui: ui.Comp skips subtrees whose props and environment are unchanged"
```

---

### Task 5: 帧全局注册记录与重放

**Files:**
- Create: `ui/scope_log.go`
- Modify: `ui/scope.go`（walk）、`ui/overlay.go`、`ui/layers.go`（`escapeAt`/`EscapeAt`）、`ui/back.go`、`ui/hotkey_input.go`、`ui/context.go`（`WantTextInput`）、`ui/textstate.go`、`ui/focus.go`（`TrapFocus`）、`ui/a11y_tree.go`（`Semantics`）、`ui/native_view.go`、`ui/titlebar.go`（dragBars）、`ui/input_hook.go`（`TerminalFocus` handlers）、`ui/tab_capture.go`、`ui/escape_claim.go`
- Test: `ui/scope_log_test.go`

**Interfaces:**
- Consumes: Task 3、4。
- Produces:
  - `type scopeLog struct{ entries []logEntry }`，`logEntry` 为带种类的小结构，覆盖以下**持久注册**（每轮重建，作用域被跳过时必须重放）：弹层（`overlay` 值）、Esc 层登记（`escPending` 的 id / `escNext`）、`ClaimBack`、`shortcutCaptureNext`、`wantText`+`textCaret`、`ime.want`/`ime.st`/`ime.imagePaste`、`traps`、`semOver` 条目、原生视图登记、拖拽条登记、终端焦点 handler、`CaptureTab`、`ClaimEscape`，以及**子作用域占位**（`logEntry{child: s}`）。
  - 写入点改为「写 Context（与现在相同）+ `c.rs.log.add(...)`」。
  - **一次性**的不记录、不重放：`announce`、`Damage`/`declared`、`ScrollShift`/`shifts`、`unshown`。
- walk 算法（每轮、仅在有脏作用域时）：

```
walk(s):
  if s 在本轮要运行（Dirty）: runScope(s, inline=false 或由父级内联)    // 运行时清空并重写 s.log；子作用域在调用处内联处理
  else:                                                                 // 重放
    for e in s.log.entries:
      if e.child != nil: walk(e.child)                                  // 子作用域在其原位置被重放或单独重跑
      else: e.apply(c)                                                  // 把注册重新写进 Context
```

  - **延迟构建阶段的注册单独记录**：`lazy`（67 处，choice.go:56）在整页构建之后才运行，其中产生的注册（例如 Select 下拉在 lazy 里打开的弹层）在整树重建时排在所有页面阶段注册之后。因此每个作用域另有 `deferLog`，记录其 lazy 运行期间的注册及其在 `deferred` 队列中的先后。walk 之后的延迟阶段按 `deferred` 队列原有顺序执行：运行过的作用域执行自己本轮登记的 lazy，被跳过的作用域在相同位置重放 `deferLog`。嵌套 lazy（lazy 里再登记 lazy）按现在的「追加到队尾」规则排序。最终注册顺序必须与整树重建逐项一致（弹层顺序就是叠放顺序）。

  根作用域每轮从 `walk(root)` 开始；本轮重置（Task 1）之后注册表为空，因此「运行的写新的、跳过的重放旧的」按树序合成出与整树重建相同的注册表，弹层下标、Esc 层次随之一致。重放弹层时把 `c.curOverlay` 设为该弹层下标，使其内部子作用域的 `entry.overlay` 能查到下标。

- [ ] **Step 1: 写失败测试**

```go
func TestOverlayInSkippedScopeStaysLive(t *testing.T) {
	tick := NewSignal(0)
	open := true
	d := NewDriver(func(c *Context) {
		Scope(c, "ticker", func() { Text(c, fmt.Sprint(tick.Get(c))) })
		Scope(c, "dialog", func() { Modal(c, &open, "Hello").Body(func() { Text(c, "inside") }).Show() })
	}, DriverOptions{})
	d.Settle()
	for i := 1; i <= 5; i++ { tick.Set(i); d.Frame() } // 只有 ticker 重跑
	if _, ok := d.FindText("inside"); !ok { t.Fatal("modal from skipped scope disappeared") }
	d.Key(input.KeyEscape, 0); d.Settle()
	if open { t.Fatal("Escape must still close the modal owned by a skipped scope") }
}

func TestFocusTrapInSkippedScope(t *testing.T) {
	tick := NewSignal(0)
	open := true
	var a, b string
	d := NewDriver(func(c *Context) {
		Scope(c, "ticker", func() { Text(c, fmt.Sprint(tick.Get(c))) })
		Input(c, new(string)) // 弹窗外的输入框
		Scope(c, "dialog", func() { Modal(c, &open, "T").Body(func() { Input(c, &a); Input(c, &b) }).Show() })
	}, DriverOptions{})
	d.Settle()
	tick.Set(1); d.Frame()
	for i := 0; i < 4; i++ { d.Key(input.KeyTab, 0); d.Frame() }
	// 断言：d.Runner().c.focus 必须是弹窗内两个输入框之一（实现者在构建时把两者的节点 id 记到局部变量里比较）
}

func TestRegistriesMatchFullRebuild(t *testing.T) {
	// 同一页面：A 路径只改 ticker（部分重跑），B 路径每帧 Invalidate（整树重建）；比较两边帧末注册表
	page := func(tick *Signal[int], open *bool) func(*Context) { /* 同上：ticker + 含 Modal、Dropdown、TrapFocus、ClaimBack 的 dialog 作用域 */ }
	// 断言：c.overlays 的根节点数量与顺序、escTop、traps、tabCap.cur、escClaim.cur、backNext、wantText 两边一致
}
```

（`TestRegistriesMatchFullRebuild` 的页面体由实现者按注释写；该测试是本任务的主断言，必须覆盖上面列出的每一种持久注册，并且必须包含：前一个作用域里由 lazy 打开的弹层（如打开状态的 Select 下拉）加后一个兄弟作用域里的普通弹层，用来验证延迟阶段注册的顺序。）

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/ -run 'TestOverlayInSkipped|TestFocusTrapInSkipped|TestRegistriesMatch' -count=1`
Expected: FAIL（弹层消失）

- [ ] **Step 3: 实现**

- [ ] **Step 4: 运行确认通过 + 全量**

Run: `go test ./ui/... -count=1`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add ui && git -c user.name=tango -c user.email=903300326@qq.com commit -m "ui: retain and replay frame-global registrations of skipped scopes"
```

---

### Task 6: 输入事件按作用域标脏

**Files:**
- Create: `ui/scope_input.go`
- Modify: `ui/runner.go`（`processEvents` :465、`afterFrame` 中 hot/focus 变化处 :959-979）、`ui/context.go`（`interact`、`hovered`、`KeysFor`、`TextFor`、`TextEditsFor`）、`ui/layers.go`（`Escape`/`EscapeAt`）、`ui/hover.go`（`pointerOver`）、`ui/scroll.go`（读滚动偏移的访问器）
- Test: `ui/scope_input_test.go`

**Interfaces:**
- Consumes: Task 3 的 `node.rs`。
- Produces:
  - `c.owner map[ID]*rscope`：`add` 时写入；作用域卸载时删除其节点 id。
  - `type inputReads uint8`，位：`readKeys`、`readText`、`readEscape`、`readPointers`、`readPointerPos`、`readScroll`。作用域运行中调用相应访问器即置位；运行结束时更新 `c.readers[bit]`（`map[*rscope]struct{}`）。
  - `func (r *Runner) dirtyForEvent(e input.Event)`，规则：
    - 指针按下/抬起/点击：`owner(hit)`、`owner(active 旧值)`、`owner(active 新值)`，加上 `readers[readPointers]`。
    - 指针移动：若 `hot` 变化 → `owner(旧 hot)`、`owner(新 hot)`；若 `active != 0`（拖拽）→ `owner(active)`；加上 `readers[readPointerPos]`。
    - 键盘、文字、输入法：`owner(focus)`，加上 `readers[readKeys]`/`readers[readText]`；Esc 另加 `readers[readEscape]`。
    - 滚轮：消费该滚轮的滚动容器节点的 `owner`，加上 `readers[readScroll]`。
    - `focus`/`focusVisible` 变化（Tab、点击、`updateFocus`）：新旧焦点节点的 `owner`。
  - `afterFrame` 里「hot 变化 → `c.animating = true`」与「focus 移动 → `c.animating = true`」改为标脏新旧 owner 并请求下一帧（设 `sigPending` 并 `Invalidate` 窗口，不触发 `markAllDirty`）。
  - Task 1 中「有事件则 `markAllDirty()`」改为调用 `dirtyForEvent`；`c.invalid`、`Runner.Invalidate`、环境变化仍 `markAllDirty()`。
  - **事件到达不得再置 `invalidated`**：`HandleEvent`（runner.go:230）与终端事件路径（:225）现在调用 `r.Invalidate()`，会把每个事件帧变成「未知起因」帧而整树重建。改为只唤醒窗口（`r.win.Invalidate()`），事件本身作为已知起因由 `had` 与 `dirtyForEvent` 处理；终端事件回调返回 true 时标脏 `owner(focus)`。其他 `r.Invalidate()` 调用点（主题、缩放、安全区、键盘、无障碍开关、拖放等）保持不变，它们属于环境变化，应整树重建。

- [ ] **Step 1: 写失败测试**

```go
func TestClickInScopeRerunsOnlyThatScope(t *testing.T) {
	var ra, rb, clicks int
	d := NewDriver(func(c *Context) {
		Scope(c, "a", func() { ra++; if Button(c, "A").Clicked() { clicks++ } })
		Scope(c, "b", func() { rb++; Button(c, "B") })
	}, DriverOptions{})
	d.Frame()
	if err := d.ClickLabel("A"); err != nil { t.Fatal(err) }
	d.Settle()
	if clicks != 1 { t.Fatalf("clicks=%d", clicks) }
	if rb != 1 { t.Fatalf("scope b reran %d times on a click in a", rb-1) }
}

func TestTypingInScopeRerunsOnlyThatScope(t *testing.T) {
	var txt string
	var rb int
	d := NewDriver(func(c *Context) {
		Scope(c, "a", func() { Input(c, &txt).Placeholder("type") })
		Scope(c, "b", func() { rb++; Text(c, "b") })
	}, DriverOptions{})
	d.Frame()
	r, _ := d.Find("type") // 若 Find 不匹配占位文字，改用 a11y 名称定位
	d.Click(r.Center()); d.Type("hi"); d.Settle()
	if txt != "hi" { t.Fatalf("txt=%q", txt) }
	if rb != 1 { t.Fatalf("b reran %d", rb-1) }
}

func TestHoverRerunsOwnerNotSibling(t *testing.T) {
	var rb int
	d := NewDriver(func(c *Context) {
		Scope(c, "a", func() { Button(c, "A") })
		Scope(c, "b", func() { rb++; Button(c, "B") })
	}, DriverOptions{})
	d.Frame()
	ra, _ := d.Find("A")
	d.Move(ra.Center()); d.Settle()
	if rb != 1 { t.Fatalf("hover over A reran b %d times", rb-1) }
}

func TestRootShortcutStillFiresWhenFocusInScope(t *testing.T) {
	var fired int
	var txt string
	d := NewDriver(func(c *Context) {
		for _, k := range c.KeysFor(0) { if k.Key == input.KeyS && k.Mods&input.ModShortcut != 0 { fired++ } } // 根作用域登记 readKeys
		Scope(c, "a", func() { Input(c, &txt).Placeholder("type") })
	}, DriverOptions{})
	d.Frame()
	r, _ := d.Find("type")
	d.Click(r.Center()); d.Settle()
	d.Key(input.KeyS, input.ModShortcut); d.Settle()
	if fired != 1 { t.Fatalf("fired=%d", fired) }
}
```

（`KeysFor(0)` 的全局含义、`input.ModShortcut` 名称以仓库现有定义为准；若根级快捷键另有 API，用那个。）

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/ -run 'TestClickInScope|TestTypingInScope|TestHoverReruns|TestRootShortcut' -count=1`
Expected: FAIL（兄弟作用域被重跑）

- [ ] **Step 3: 实现**

- [ ] **Step 4: 运行确认通过 + 全量**

Run: `go test ./ui/... -count=1`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add ui && git -c user.name=tango -c user.email=903300326@qq.com commit -m "ui: route input events to the scopes that own or read them"
```

---

### Task 7: 状态、动画与唤醒按作用域

**Files:**
- Modify: `ui/context.go`（`State`、`stateEntry`、`WakeAt`）、`ui/anim.go`、`ui/runner.go`（`afterFrame` GC :1000-1015、`Frame` 开头动画判定）、`ui/scope.go`
- Test: `ui/scope_test.go`

**Interfaces:**
- Consumes: Task 3。
- Produces:
  - `stateEntry`、动画条目增 `owner *rscope`、`seenRun uint64`；GC 规则改为：`owner.disposed` 则删；否则 `owner.runs - seenRun > 300` 则删（只按其所属作用域自己的运行次数计，跳过的作用域状态不再被误删）。
  - 每个作用域运行前保存并清零 `c.animating`、`c.transitioning`、`c.wakeAt`，运行后把结果记到 `s.animating`、`s.wakeAt`，再与保存值合并（或、取最小）。
  - 帧开始：`s.animating` 为真的作用域、`s.wakeAt <= now` 的作用域标脏；Task 1 里「帧开始时在动画中 → `markAllDirty`」删除。
  - `Runner` 新字段 `schedPending atomic.Bool`：`afterFrame` 因动画（作用域动画、绘制阶段过渡）或作用域定时唤醒而调用 `InvalidateAt` 时置位（`Driver.Settle` 在 `Animating()` 为真时连续跑帧，这些帧必须是定向帧，否则每帧整树重建）；它是 Global Constraints「帧起因判定」里的第二种定向起因，使这些帧不触发 `markAllDirty()`。帧开始时与 `sigPending` 一起清零。绘制阶段 `Anim`（如按钮悬停渐变，button.go:447）设置的 `transitioning` 只请求下一帧，不标脏任何作用域。

- [ ] **Step 1: 写失败测试**

```go
func TestStateInSkippedScopeSurvives(t *testing.T) {
	tick := NewSignal(0)
	var got int
	d := NewDriver(func(c *Context) {
		Scope(c, "ticker", func() { Text(c, fmt.Sprint(tick.Get(c))) })
		Scope(c, "keeper", func() { p := State[int](c, hashID(c.scope, "k"), func() int { return 42 }); got = *p; *p = 7 })
	}, DriverOptions{})
	d.Frame()
	for i := 1; i <= 400; i++ { tick.Set(i); d.Frame() }
	d.Runner().Invalidate(); d.Frame()
	if got != 7 { t.Fatalf("state of skipped scope was collected: got %d", got) }
}

func TestAnimatingScopeRerunsAloneEachFrame(t *testing.T) {
	var ra, rb int
	d := NewDriver(func(c *Context) {
		Scope(c, "spin", func() { ra++; c.animating = true })
		Scope(c, "still", func() { rb++ })
	}, DriverOptions{})
	d.Frame()
	for i := 0; i < 5; i++ { d.Advance(16 * time.Millisecond); d.Frame() }
	if ra != 6 || rb != 1 { t.Fatalf("spin=%d still=%d", ra, rb) }
}

func TestWakeAtInScope(t *testing.T) {
	var ra int
	d := NewDriver(func(c *Context) {
		Scope(c, "timer", func() { ra++; if ra == 1 { c.WakeAt(c.Now().Add(time.Second)) } })
	}, DriverOptions{})
	d.Frame()
	d.Advance(500 * time.Millisecond); d.Frame()
	if ra != 1 { t.Fatalf("ran early: %d", ra) }
	d.Advance(600 * time.Millisecond); d.Frame()
	if ra != 2 { t.Fatalf("ra=%d, want rerun after wake time", ra) }
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/ -run 'TestStateInSkipped|TestAnimatingScope|TestWakeAtInScope' -count=1`
Expected: FAIL

- [ ] **Step 3: 实现**

- [ ] **Step 4: 运行确认通过 + 全量**

Run: `go test ./ui/... -count=1`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add ui && git -c user.name=tango -c user.email=903300326@qq.com commit -m "ui: scope-owned state, animation and wake times"
```

---

### Task 8: `UseSignal` / `UseComputed` / `UseEffect`

**Files:**
- Create: `ui/hooks.go`
- Modify: `ui/scope.go`（卸载时释放槽位）、`ui/internal/reactive/source.go`（导出 `func (s *Source[T]) Release(g *Graph)`，释放该图上的镜像与订阅）、`ui/runner.go`（帧末执行副作用）
- Test: `ui/hooks_test.go`，`ui/internal/reactive/source_test.go`（`TestSourceRelease`）

**Interfaces:**
- Consumes: Task 2、3。
- Produces（公开）：
  - `func UseSignal[T any](c *Context, init T) *Signal[T]`
  - `func UseComputed[T any](c *Context, fn func(c *Context) T) *Computed[T]`
  - `func UseEffect(c *Context, fn func(c *Context) (cleanup func()))`
  - 身份：`rscope.hooks []hookSlot`，按本作用域本次运行中的调用次序取槽（`c.hookIdx` 每次运行归零）。槽类型与上次不同、或本次调用数与上次不同时：开发版报告调用位置（一次），发布版按新类型重建该槽。
  - 卸载：`UseSignal` 槽调用 `Source.Release(c.graph)`；`UseComputed` 槽调用 `Computed.Release`；`UseEffect` 槽先执行 cleanup 再 `Dispose` 观察者。
  - 副作用：每个 `UseEffect` 是一个深度为 `1<<30` 的观察者；walk 中 `TakeDirty` 取到的副作用不在构建中执行，而是放入帧末队列，在 `afterFrame` 之后、`Frame` 返回前于 UI 线程执行（先 cleanup 再执行）；首次挂载后在本帧帧末执行一次。副作用里 `Set` 的信号在下一帧生效。

- [ ] **Step 1: 写失败测试**

```go
func TestUseSignalLocalAndRerunsOwnScope(t *testing.T) {
	var root int
	d := NewDriver(func(c *Context) {
		root++
		Scope(c, "counter", func() {
			n := UseSignal(c, 0)
			Text(c, fmt.Sprintf("n=%d", n.Get(c)))
			if Button(c, "inc").Clicked() { n.Update(func(v int) int { return v + 1 }) }
		})
	}, DriverOptions{})
	d.Frame()
	d.ClickLabel("inc"); d.Settle()
	if _, ok := d.FindText("n=1"); !ok { t.Fatal("n=1 not shown") }
	if root != 1 { t.Fatalf("root reran %d", root-1) }
}

func TestUseEffectRunsAfterFrameAndOnDepChange(t *testing.T) {
	q := NewSignal("a")
	var log []string
	d := NewDriver(func(c *Context) {
		UseEffect(c, func(c *Context) func() {
			v := q.Get(c); log = append(log, "run "+v)
			return func() { log = append(log, "clean "+v) }
		})
	}, DriverOptions{})
	d.Frame()
	q.Set("b"); d.Frame()
	if !slices.Equal(log, []string{"run a", "clean a", "run b"}) { t.Fatalf("%v", log) }
}

func TestUseEffectCleanupOnUnmount(t *testing.T) {
	show := NewSignal(true)
	var cleaned int
	d := NewDriver(func(c *Context) {
		if show.Get(c) { Scope(c, "x", func() { UseEffect(c, func(*Context) func() { return func() { cleaned++ } }) }) }
	}, DriverOptions{})
	d.Frame()
	show.Set(false); d.Frame()
	if cleaned != 1 { t.Fatalf("cleaned=%d", cleaned) }
}

func TestHookOrderMismatchDoesNotPanicInRelease(t *testing.T) {
	flip := NewSignal(false)
	d := NewDriver(func(c *Context) {
		if flip.Get(c) { _ = UseSignal(c, "s") } else { _ = UseSignal(c, 1) }
	}, DriverOptions{})
	d.Frame()
	flip.Set(true); d.Frame() // 发布版：重建槽，不 panic
}

func TestScopeUnmountReleasesMirrors(t *testing.T) {
	show := NewSignal(true)
	d := NewDriver(func(c *Context) { if show.Get(c) { Scope(c, "x", func() { s := UseSignal(c, 0); _ = s.Get(c) }) } }, DriverOptions{})
	d.Frame()
	before := d.Runner().c.graph.MirrorCount() // 测试专用只读计数
	show.Set(false); d.Frame()
	if after := d.Runner().c.graph.MirrorCount(); after >= before { t.Fatalf("mirrors %d -> %d", before, after) }
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/ -run 'TestUse|TestHookOrder|TestScopeUnmountReleases' -count=1 && go test ./ui/internal/reactive/ -run TestSourceRelease -race`
Expected: FAIL（`undefined: UseSignal`）

- [ ] **Step 3: 实现**

- [ ] **Step 4: 运行确认通过 + 全量 + API 金样**

Run: `go test ./ui/... -count=1 && go test ./ui/internal/reactive/ -race -count=3 && go run ./internal/cmd/apitxt -w && go run ./internal/cmd/apitxt -check`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add ui api && git -c user.name=tango -c user.email=903300326@qq.com commit -m "ui: UseSignal, UseComputed and UseEffect"
```

---

### Task 9: 开发版纯度检查

**Files:**
- Create: `ui/purity_dev.go`（`//go:build tango_dev`）、`ui/purity_release.go`（`//go:build !tango_dev`，空实现）
- Modify: `ui/scope.go`（开发版记录作用域创建位置 `runtime.Caller`）、`ui/runner.go`
- Test: `ui/purity_dev_test.go`（`//go:build tango_dev`）

**Interfaces:**
- Consumes: Task 3–7。
- Produces:
  - `func (r *Runner) purityProbe()` — 开发版：**不主动请求帧**（否则开发版应用会每秒被唤醒，也会让 `Driver.NeedsFrame` 一类断言失效），只搭乘本来就要发生的定向帧（非 `markAllDirty` 帧；整树重建的帧里所有作用域都重跑了，无需探测）。按时钟每约 1 秒最多探测一次，轮转选一个本帧未脏的作用域强制重跑，比较重跑前后其子树的结构签名（节点 id、kind、label 文本、子节点顺序）。只改颜色等绘制细节而结构与文本不变的不纯读取，1b 不保证能抓到（报告里注明）；不同即按创建位置报告一次（`log.Printf("tango: scope at %s read state outside signals", site)`），同一位置只报一次。
  - 发布版 `purityProbe` 为空函数，不分配。
  - `var purityReport func(site string)` — 测试钩子，默认打印日志。

- [ ] **Step 1: 写失败测试**

```go
var plainGlobal = "x"

func TestPurityProbeCatchesPlainGlobalRead(t *testing.T) {
	var reported []string
	purityReport = func(site string) { reported = append(reported, site) }
	defer func() { purityReport = nil }()
	tick := NewSignal(0)
	d := NewDriver(func(c *Context) {
		Scope(c, "tick", func() { _ = tick.Get(c) }) // 让后续帧成为定向帧
		Scope(c, "bad", func() { Text(c, plainGlobal) })
	}, DriverOptions{})
	d.Frame()
	plainGlobal = "y" // 非信号写入，框架不知道
	for i := 1; i <= 120 && len(reported) == 0; i++ { d.Advance(20 * time.Millisecond); tick.Set(i); d.Frame() }
	if len(reported) != 1 || !strings.Contains(reported[0], "purity_dev_test.go") { t.Fatalf("reported %v", reported) }
}

func TestPurityProbeQuietForPureScope(t *testing.T) {
	var reported []string
	purityReport = func(site string) { reported = append(reported, site) }
	defer func() { purityReport = nil }()
	s, tick := NewSignal("x"), NewSignal(0)
	d := NewDriver(func(c *Context) {
		Scope(c, "tick", func() { _ = tick.Get(c) })
		Scope(c, "ok", func() { Text(c, s.Get(c)) })
	}, DriverOptions{})
	d.Frame()
	for i := 1; i <= 120; i++ { d.Advance(20 * time.Millisecond); tick.Set(i); d.Frame() }
	if len(reported) != 0 { t.Fatalf("false positive %v", reported) }
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test -tags tango_dev ./ui/ -run TestPurityProbe -count=1`
Expected: FAIL

- [ ] **Step 3: 实现**

- [ ] **Step 4: 运行确认通过 + 两种构建全量**

Run: `go test -tags tango_dev ./ui/... -count=1 && go test ./ui/... -count=1`
Expected: PASS（开发版全量测试中纯度检查不得对现有组件误报；若有报告，查明是组件读了非信号状态还是检查本身误报，前者记入报告留给 1c，后者修正检查）

- [ ] **Step 5: 提交**

```bash
git add ui && git -c user.name=tango -c user.email=903300326@qq.com commit -m "ui: dev-build purity probe for scopes"
```

---

### Task 10: 基准、等价性回归与收尾

**Files:**
- Create: `ui/scope_bench_test.go`
- Test: 全仓

**Interfaces:**
- Consumes: 全部。

- [ ] **Step 1: 写基准**

- `BenchmarkScopeOneOfMany`：子基准 `n=1000/10000/100000` 个文本节点，均匀分在 100 个 `ui.Comp` 里（每个 Comp 读自己的信号）；每次迭代改一个 Comp 的信号并跑一帧，用 `Runner` 的构建阶段计时（walk 耗时，不含布局绘制）报告 `build-ns/op`。三档应基本持平（spec §8）；同时报告整帧 ns/op 作参考（第 1 步布局绘制仍整树，整帧随规模增长属预期）。
- `BenchmarkFullRebuildBaseline`：同样页面每帧 `Invalidate`，作为对照。
- `BenchmarkLegacyPageFrame`：取 ui-gallery 里一个不使用新原语的现有大页面（或现有 `fpBenchPage`），比较本分支与 `next` 基线（`git worktree` 建基线）的帧耗时与分配，至少 5 对 AB/BA，本机负载 < 6 时测。

- [ ] **Step 2: 运行基准并记录**

Run: `go test ./ui/ -run '^$' -bench 'Scope|FullRebuild|LegacyPage' -benchmem -count=5 | tee /Users/admin/min/outputs/tango-signals-1b/bench.txt`
Expected: `BenchmarkScopeOneOfMany` 三档 build-ns/op 最大/最小 < 2；`BenchmarkLegacyPageFrame` 相对基线 P50 不慢于 3%（超出则定位并修正，或在报告里说明并交主会话决定）。

- [ ] **Step 3: 收尾检查**

Run:
```bash
gofmt -l ui
go test ./ui/... -count=1 && go test -tags tango_dev ./ui/... -count=1 && go test -race ./ui/ -run 'Scope|Signal|Comp|Use|Purity' -count=1
GOOS=windows go vet ./ui/... && GOOS=linux go vet ./ui/... && GOOS=android go vet ./ui/...
go run ./internal/cmd/apitxt -check
(cd cmd/tan && GOWORK=off go build -mod=readonly ./...)
go build ./... 
```
Expected: 全部通过；`go build ./...` 确认仓库其他包（ui-gallery、编辑器、终端等）仍能编译。

- [ ] **Step 4: 报告并提交**

报告 `/Users/admin/min/outputs/tango-signals-1b/report.md`（中文）：实现概要；每个 Review Focus 条目对应的测试；基准表；纯度检查在开发版全量测试中的报告清单（留给 1c）；偏离计划之处。

```bash
git add ui && git -c user.name=tango -c user.email=903300326@qq.com commit -m "ui: scope benchmarks"
```
