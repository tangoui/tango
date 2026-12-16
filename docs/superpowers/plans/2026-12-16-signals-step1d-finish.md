# Signals 第 1d 步（第 1 步收尾）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让第 1 步的增量构建在真实页面上生效：无起因的帧不再重建；窗口尺寸变化只重跑读了尺寸的作用域；悬停、按下、键盘焦点环不再让内置组件重建；容器闭包自动成为作用域；内核传播改循环；最后在 macOS、Windows、Linux 三端对照 v0.8.4 验收。

**Architecture:** 1b/1c 已让 Runner 按作用域重跑，但现有页面几乎没有子作用域，而且三类帧仍然整树重建：无起因的帧、环境变化帧、没有子作用域时的输入帧。1d 有三步：第一，把帧起因的判断收紧；第二，把 `Interaction` 的视觉状态改成按节点登记依赖的方法，在绘制阶段读取时只取值、不登记；第三，让 `c.body` 以及所有类似 Body 的 API 为闭包建立隐式作用域，闭包里没读任何信号时不保留观察者。

**Tech Stack:** Go 1.26，`ui/internal/reactive`，`ui` Runner/Context，`internal/cmd/uiperf`，`/Users/admin/min/tools/xtest`。

**Spec:** `docs/superpowers/specs/2026-12-15-signals-core-design.md`（§6 已定设计中的「容器子内容闭包」「内置组件的纯视觉状态不触发重建」两条，§8 验收）。前序计划：`2026-12-15-signals-step1b-runner.md`、`2026-12-16-signals-step1c-migration.md`；前序报告：`/Users/admin/min/outputs/tango-signals-1b/report.md`、`/Users/admin/min/outputs/tango-signals-1c/report.md`。

## Global Constraints

- 在 `next` 拉出的分支上工作。提交作者为 `tango <903300326@qq.com>`，不加任何 AI 署名或 Co-Authored-By。
- 不用裸 `git stash`，不推送，不合并到 `next`（由统筹会话核对后合并）。
- 每个提交须通过：`gofmt -l` 为空、`go build ./...`、`go vet ./ui/... ./uihost/...`、`GOOS=windows go vet ./ui/...`、`GOOS=linux go vet ./ui/...`、`go run ./internal/cmd/apitxt -check`（API 变化后先 `-w` 再 check），以及 `cd cmd/tan && GOWORK=off go build -mod=readonly ./...`。
- 每个任务结束须通过：`go test ./ui/... -count=1 -timeout 60m`、`go test -tags tango_dev ./ui/... -count=1 -timeout 60m`（纯度报告须为空），以及 `go test ./examples/ui-gallery/... -count=1 -timeout 30m`。高负载下只有计时断言失败时，隔离复跑三次都通过就算环境噪声，记进报告；功能性失败一律阻塞。
- 公开 API 的不兼容改动属于已批准的 v1.0 范围（本计划只有一处：`Interaction` 的视觉字段改为方法），`next` 相对 main 的 apidiff 报告在预期内。
- 不跑会抢前台的 GUI 测试；Windows 只通过 `xtest` 运行，桌面基准用 `xtest --gui`。
- 性能门槛：所有对照都与 v0.8.4（标签 `v0.8.4`）做配对基准，至少五对 AB/BA，取 P50 和逐对变化中位数。

## Review Focus

1. **只改普通变量再调 `Frame()` 的旧测试或示例**：无起因帧不再重建后，界面不会更新。期望是这类地方都已改用信号；不能为了让测试通过而保留「无起因整树重建」。
2. **一个节点的绘制依赖另一个节点的悬停**（表格行悬停、菜单项高亮整行、Tabs 悬停下划线）：不重建时，损伤区域必须盖住所有变化的像素。期望结果和整树重建逐像素一致。
3. **闭包捕获了父级局部变量，而父级重跑时这些变量变了**：闭包作用域必须拿到新闭包，不能继续执行旧闭包。
4. **闭包作用域里注册的弹层、Esc、焦点陷阱，在闭包被跳过时**：必须按 1b 的日志照常重放。
5. **窗口缩放时，读了 `c.Size()` 的组件和只靠布局自适应的组件**：前者重跑，后者不重跑，但布局要正确更新。

---

### Task 1: 内核脏标记传播改为循环

**Files:**
- Modify: `ui/internal/reactive/graph.go`（`invalidate`）
- Test: `ui/internal/reactive/graph_test.go`、`ui/internal/reactive/bench_test.go`

**Interfaces:**
- Consumes: 1a 的 `node`、`stateCheck`/`stateDirty`、`onDirty`。
- Produces: 行为不变；`invalidate(n *node, state uint8)` 内部使用 `Graph` 持有的复用栈，不递归。

- [ ] **Step 1:** 写 `TestDeepChainPropagationIterative`：100 000 级 `Computed` 链头部改一次，尾部观察者被标脏一次，读取得到新值。另写 `BenchmarkDeepChain` 测 1k / 10k / 100k 级链。
- [ ] **Step 2:** 运行，确认现状通过或很慢，记录基线数字。
- [ ] **Step 3:** 把 `invalidate` 改成显式栈。语义和递归版完全一致：先标当前节点，有 `onDirty` 就调用它并停止往下；节点原本是 Clean 时，下游标成 Check。复用的栈切片挂在 `Graph` 上，避免每次分配。
- [ ] **Step 4:** `go test -race ./ui/internal/reactive/ -count=3` 全部通过；基准与 1a 的 `BenchmarkOneOfManyChanges` 和 `BenchmarkDiamondDepth` 对照，不得变慢超过 3%。
- [ ] **Step 5:** 提交 `reactive: iterative dirty propagation`。

### Task 2: 帧起因收紧，环境量登记依赖

**Files:**
- Modify: `ui/runner.go`（Frame 中 `envChanged` / `fullBuild` 的判断）、`ui/context.go`（`Size`、`PixelScale`）、`ui/safearea.go`、`ui/keyboard.go`、`ui/events_for.go`（`WindowFocused`）、`ui/scope_input.go`（读取位）
- Test: 新建 `ui/frame_cause_test.go`；按需修改依赖旧行为的测试和示例

**Interfaces:**
- Consumes: 1b 的 `readInput`/`inputReads` 机制、`markAllDirty`、`sigPending`/`scheduled`。
- Produces: 新读取位 `readSize`、`readScale`、`readSafeArea`、`readKeyboard`、`readWindowFocus`。`Context.Size()`、`PixelScale()`、`SafeArea()`、`KeyboardInset()`、`KeyboardCover()`、`WindowFocused()` 在构建时登记对应读取位，在绘制时只取值。

规则（替换 1b 的「其余一律整树」）：

| 帧起因 | 重跑 |
|---|---|
| 无任何起因（裸 `Frame()`、宿主 expose/vsync） | 不构建；只在需要时布局、绘制 |
| `Runner.Invalidate()` | 整树（宿主级显式请求，保留） |
| 尺寸、缩放、安全区、软键盘、窗口焦点变化 | 只重跑登记了对应读取位的作用域，布局照常重算 |
| 主题、RTL、语言变化 | 整树（几乎所有组件都读取，保持简单） |
| 动画中但没有作用域登记调度 | 不构建（删掉 `animatingAtStart && !scheduled` 这条整树分支） |
| 输入，且没有子作用域 | 只重跑根作用域（等价于整树，保留） |

- [ ] **Step 1:** 写失败测试：
  - `TestCauselessFrameDoesNotBuild`：首帧之后再调 `Frame()`，根作用域的重跑次数不变。
  - `TestRunnerInvalidateStillRebuildsAll`
  - `TestResizeRerunsOnlySizeReaders`：两个 `ui.Scope`，一个读 `c.Size()`、一个不读；改窗口尺寸后只有前者重跑，两者的布局矩形都随新尺寸更新。
  - `TestThemeChangeRebuildsAll`
  - `TestWindowFocusRerunsOnlyReaders`
- [ ] **Step 2:** 运行，确认失败。
- [ ] **Step 3:** 实现上表的规则和读取位。
- [ ] **Step 4:** 跑全量测试。凡是因「只改普通变量再调 `Frame()`」而失败的测试和示例，把那个状态改成信号。不得改回整树重建；每处改动都在报告里按文件列出。
- [ ] **Step 5:** 三项全量测试和每次提交的检查都通过后，提交 `ui: frames rebuild only for causes, environment reads are tracked`。

### Task 3: `Interaction` 视觉状态改为按节点登记的方法

**Files:**
- Modify: `ui/context.go`（`Interaction`、`interact`、`Box.Interact`、`Box.Hovered`）、`ui/scope_input.go`（按节点的读者表、路由）、`ui/damage.go`（只在需要时补充）
- Modify（机械）: 所有 `ia.Hovered`、`ia.Pressed`、`ia.Focused`、`ia.FocusVisible` 读取处改为方法调用，范围包括 `ui/` 下约 420 处以上（`Hovered` 239、`Pressed` 37、`FocusVisible` 145，外加 `Focused`）和 `examples/` 中的 3 处
- Test: 新建 `ui/visual_state_test.go`

**Interfaces:**
- Consumes: Task 2 的读取位机制。
- Produces:
  - `Interaction` 保留 `ID`、`Clicked`、`Clicks`、`PressedNow` 三个事件字段；`Hovered()`、`Pressed()`、`Focused()`、`FocusVisible()` 改为方法，返回调用那一刻的实时状态。
  - 在作用域构建中调用这些方法，会为当前作用域登记「对这个节点这种状态的依赖」：`c.nodeReaders[kind][ID]` 记录作用域集合，作用域重跑或卸载时清理。在绘制阶段调用，只取值、不登记。
  - 悬停、按下、焦点、焦点环发生变化时，只标脏登记过对应节点的作用域；点击等事件照旧路由给所属作用域。

- [ ] **Step 1:** 写失败测试，都放在 `ui.Comp` 里：
  - `TestHoverReadInPaintDoesNotRerun`：自定义 Box 只在 paint 里调用 `ia.Hovered()`。指针移入后作用域重跑次数为 0，绘制列表出现悬停色。
  - `TestHoverReadInBuildReruns`：在构建时调用 `ia.Hovered()`，指针移入后只有该作用域重跑一次。
  - `TestHoverOnOtherNodeDoesNotRerunReader`：作用域只依赖节点 A 的悬停时，悬停节点 B 不重跑它。
  - `TestClickStillRoutesToOwner`
- [ ] **Step 2:** 运行，确认失败。
- [ ] **Step 3:** 实现方法、读者表和路由，然后把全部读取处机械改成方法调用。写在 paint 闭包里的读取会自动变成实时、不登记依赖。
- [ ] **Step 4:** `go run ./internal/cmd/apitxt -w`，再 `-check`。稳定清单不用改，因为 `Interaction` 那一行已经覆盖它的方法。三项全量测试都通过。
- [ ] **Step 5:** 提交 `ui: interaction visual state is read per node, live at paint`。

### Task 4: 内置组件的视觉状态移到绘制阶段

**Files:**
- Modify: 读取视觉状态只是为了选颜色、阴影、边框、透明度、焦点环的内置组件。按 `rg -n 'Hovered\(\)|Pressed\(\)|FocusVisible\(\)' ui --glob '!*_test.go'` 逐处判断：只影响绘制外观的，挪进该节点的 paint 函数；会改变节点结构或布局的（比如悬停才出现关闭按钮、悬停展开），保留在构建阶段。
- Test: 新建 `ui/visual_gate_test.go`；`examples/ui-gallery` 新增 `hover_sweep_test.go`

**Interfaces:**
- Consumes: Task 3 的方法和按节点登记。
- Produces:
  - `visualRebuildDebt map[string]string`：允许悬停时重建的组件，键为 `组件名/原因`，每一条都要写明是结构性原因。
  - gallery 辅助函数 `hoverSweep(r *ui.Runner) (reruns int)`：让指针依次经过页面上所有可交互节点的中心点，统计由视觉状态引起的作用域重跑次数。

- [ ] **Step 1:** 写失败测试：
  - `TestBuiltinVisualStateDoesNotRebuild`（gallery）：对每个非变体页面执行 `hoverSweep`，并按 Tab 走一遍键盘焦点。凡是不在 `visualRebuildDebt` 里的组件，重跑次数必须为 0。下列核心组件一律不得进入债务表：Button、Link、Checkbox、Radio、Switch、Input 边框、Select 触发器、Menu 项、Tabs 项、Table 行、List 项、Tree 节点、Pagination、Tag、Card 悬停阴影。
  - `TestVisualFramesMatchFullRebuild`（gallery）：每个页面上，指针停在若干节点、按下、Tab 聚焦之后，当前帧的绘制列表与强制 `Runner.Invalidate()` 整树重建的结果逐项相等。不相等时还要逐像素比较损伤区域，覆盖 Review Focus 第 2 条。
- [ ] **Step 2:** 运行，记录初始违规清单。
- [ ] **Step 3:** 逐个组件族修改：数据录入、反馈导航展示、表格和 Pro、编辑器和终端。每一族单独提交，提交前该族的门槛测试和 `TestVisualFramesMatchFullRebuild` 都要通过。
- [ ] **Step 4:** 三项全量测试都通过；报告列出 `visualRebuildDebt` 的最终内容和每条的原因。
- [ ] **Step 5:** 最后一个提交 `ui: built-in visual states resolve at paint`。

### Task 5: 容器闭包成为隐式作用域

**Files:**
- Modify: `ui/context.go`（`body`）、`ui/scope.go`（新增 `closureScope`）；48 个公开 `Body(fn func())` 以及其他接收子内容闭包的 API（`Trigger`、`Content`、`Header`、`Footer`、`Extra`、`Render` 一类），凡是直接调用 `fn()` 的，都改为经 `c.body` 或 `c.closureScope`
- Test: 新建 `ui/closure_scope_test.go`、在 `ui/migration_gate_test.go` 加门槛

**Interfaces:**
- Consumes: 1b 的 `childScope`、`mountScope`、`scopeEntry`、注册日志重放。
- Produces:
  - `func (c *Context) closureScope(n *node, fn func())`：以 `n.id` 作为作用域身份，在 `n` 下以内联方式运行 `fn`。父级每次重跑都换成新的 `fn`，并且一定执行它。
  - 闭包运行完后如果没有登记任何依赖（信号、交互、环境读取位、模型唤醒、调度），就不保留观察者：节点照常挂在父作用域下，不计入 `ObserverCount`。

- [ ] **Step 1:** 写失败测试：
  - `TestBodyClosureRerunsAlone`：页面里有一个 `Column().Body(func(){ Text(sig.Get(c)) })`，改 `sig` 后只有闭包作用域重跑，根作用域不重跑。
  - `TestBodyClosureWithoutReadsKeepsNoObserver`：一万个不读信号的 Body，`ObserverCount` 不随数量增长。
  - `TestBodyClosureSeesNewParentLocals`：父级重跑并改了闭包捕获的局部变量后，输出使用新值。
  - `TestSkippedClosureReplaysRegistrations`：闭包里打开弹窗、注册 Esc，闭包被跳过时弹窗照常显示，Esc 照常能关。
  - `TestInputInsideClosureRerunsClosure`：点击闭包里的按钮，只重跑闭包作用域。
  - `TestGalleryScopedFramesMatchFullRebuild`（gallery）：每个页面先执行一次 `galleryInteract`，让闭包作用域局部重跑；之后的节点树、无障碍树和绘制列表，都要和强制整树重建的结果逐项一致（spec §8 的正确性验收）。
  - 门槛 `TestChildContentAPIsUseClosureScope`：用 AST 扫描 `ui/` 下所有导出方法和函数，凡参数含 `func()` 且会执行它的，必须经 `c.body` 或 `c.closureScope`。例外写进白名单，并注明原因。
- [ ] **Step 2:** 运行，确认失败。
- [ ] **Step 3:** 实现 `closureScope`，让 `body` 改用它，然后逐个迁移直接调用 `fn()` 的 API。
- [ ] **Step 4:** 三项全量测试都通过。跑 `BenchmarkLegacyPageFrame`、`BenchmarkFingerprint/frame-nohints` 和 1b 的 `BenchmarkScopeOneOfMany`，对照 Task 4 末尾做五对配对，帧耗时变慢不得超过 3%。
- [ ] **Step 5:** 提交 `ui: container closures are implicit scopes`。

### Task 6: 三端性能验收与报告

**Files:**
- Create: `examples/ui-gallery/memory_report_test.go`（受 `TANGO_MEM_REPORT=1` 控制）、`ui/scope_bench_test.go` 追加基准
- Create: `/Users/admin/min/outputs/tango-signals-1d/report.md`、`bench-<os>.txt`

**Interfaces:**
- Consumes: 现有 `BenchmarkGalleryPages`（`Unchanged`/`Interact`），v0.8.4 和 next 两边都有，可以直接对照；`internal/cmd/uiperf ab`；`internal/cmd/startupprobe`。
- Produces:
  - `BenchmarkHoverSweep`：一个 gallery 大页面，指针来回扫过。
  - `BenchmarkOneSignalInBodyList`：Body 闭包里 1k / 10k / 100k 行，只改一行的信号。
  - `TestGalleryRetainedMemoryReport`：每个页面跑 100 帧后，记录 `HeapInuse` 和对象数。

- [ ] **Step 1:** 用 `git worktree add` 在临时目录检出 `v0.8.4` 作为 A，当前分支作为 B。
- [ ] **Step 2:** 在 macOS 本机运行：`BenchmarkGalleryPages` 每页的 Unchanged 和 Interact 做五对 AB/BA，加上首帧（startupprobe）和内存报告。负载高于 6 时等待，或在报告里标出。
- [ ] **Step 3:** Windows 用 `xtest -- ./examples/ui-gallery/ -run '^$' -bench ... -count 5`（A、B 各在自己的 worktree 里运行）；Linux 用 `xtest --linux` 跑同一组。
- [ ] **Step 4:** 按 spec §8 判定：
  - 每页 Interact 和 Unchanged 的 P50，三端都不得比 v0.8.4 慢 3% 以上。
  - 首帧不得变慢超过 3%。
  - 内存增量单独列出。
  - 新基准中，只改一个信号时三档耗时比 ≤ 2 倍（隔离构建口径），帧内口径作为参考一并给出。
  - 不达标时：先定位原因，能修就在本任务里修好再复测；属于结构性原因（例如内存必然变多）的，写清楚原因和数字后停下，交统筹会话由用户决定。
- [ ] **Step 5:** 写报告，包含：各任务的提交、门槛测试清单、三端前后数据表、`visualRebuildDebt` 最终内容、偏离计划之处、留给第 2–5 步的事项。
- [ ] **Step 6:** 提交 `ui: step 1 acceptance benchmarks`，工作区保持干净。
