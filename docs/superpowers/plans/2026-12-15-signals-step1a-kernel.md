# Signals 第 1 步 · 1a：响应式内核 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在 `ui/internal/reactive` 实现与 UI 无关、可独立测试的推拉结合信号图：源（可跨 goroutine 写的信号）、派生值、观察者（供第 1b 步做重跑作用域与副作用），每窗口一张图、单线程无锁，跨线程写入经收件箱进入图。

**Architecture:** 每个 Runner 持有一个 `*reactive.Graph`，只在其 UI 线程上使用。`Source[T]` 是全局唯一的值容器（`sync.Mutex` 保护值、版本与订阅表），每张读过它的图里有一个镜像节点，镜像缓存「本图最近一次排空收件箱时」的值，保证同一轮内读到一致快照（无 glitch）。写入只把通知放进各订阅图的收件箱并唤醒；图在 `Drain()` 时把镜像标脏，沿依赖边推送 Dirty/Check 状态（推），派生值与观察者在被读取或被调度时才重算（拉，版本号比对）。

**Tech Stack:** Go 1.27，标准库（`sync`、`sync/atomic`），无新依赖。

**Spec:** `docs/superpowers/specs/2026-12-15-signals-core-design.md`（§6.2、§6.3、§6.4.1、§5、§8 正确性条目）

## 第 1 步拆分（本计划只覆盖 1a）

| 子计划 | 内容 | 何时写 |
|---|---|---|
| **1a（本计划）** | `ui/internal/reactive` 内核 + 单元测试 + 基准 | 现在 |
| 1b | `ui` 公开原语（`ui.Signal`、`UseSignal`、`Computed`、`UseEffect`、`ui.Comp`、`ui.Scope`）、保留节点树、按作用域重跑的 Runner、作用域内计数、帧全局注册表按作用域保留、纯度检查 | 1a 合入 `next` 后，依据帧全局状态盘点 |
| 1c | 机械迁移：`ui/` 全部组件、Pro、编辑器、终端、ui-gallery、Driver 测试、API 金样，删除 `Invalidate`/`Invalidator`/`DataVersion`/`ui.State` | 1b 之后 |
| 1d | 代表性组件细分作用域 + 三端性能验收 + 「只重跑受影响组件」基准 | 1c 之后 |

## Global Constraints

- 代码只借 Preact Signals / alien-signals / Vue 3.5 / Reactively 的思路，实现与命名按 Tango 风格自研，不复制任何外部源码（「不照搬」）。
- 纯运行时实现，不新增代码生成；不新增第三方依赖；`CGO_ENABLED=0` 可编译；darwin/linux/windows/ios/android 交叉编译通过。
- 包放在 `ui/internal/reactive`（内部包，不进公开 API；`go run ./internal/cmd/apitxt -check` 必须仍通过）。
- 图（`Graph`）单线程无锁：除 `Source` 的写入与 `Peek`、`Graph.Post`/收件箱入队外，所有方法只能在拥有该图的 goroutine 上调用。
- 正确性要求（spec §5、§8）：菱形依赖无 glitch；同一轮内同一派生值最多求值一次；条件依赖切换后旧依赖解除；观察者释放后不再被任何源持有；跨 goroutine 写入合并；级联收敛并有上限。
- 提交作者 `tango <903300326@qq.com>`，不加 Claude 署名；提交前 `gofmt -l ui/internal/reactive` 为空，`GOOS=windows go vet ./ui/internal/reactive` 与 `GOOS=linux go vet ./ui/internal/reactive` 通过。
- 工作区 `/Users/admin/min/tango-next`，分支 `next`；不推送（推送等用户说）。

## Review Focus

1. **同一轮内先 `Set` 再 `Read`**：图快照语义下，UI 线程 `Set` 后在同一轮立即 `Read(g)` 读到的是旧值，直到下一次 `Drain`；`Update(func(old) new)` 必须基于权威最新值，连续两次 `Update(+1)` 结果 +2。→ Task 2 测试 `TestUpdateUsesLatestValue`、`TestReadIsSnapshotUntilDrain`。
2. **观察者在运行中写自己读过的源**（`if clicked { count.Set(count+1) }` 的普遍写法）：必须在下一轮再次被调度而不是死循环或丢失；超过级联上限时停止并报告。→ Task 5 测试 `TestObserverWritesOwnDependency`、`TestCascadeLimit`。
3. **图关闭或观察者释放后仍有后台写入**：不能 panic、不能泄漏、不能唤醒已关闭的图。→ Task 6 测试 `TestWriteAfterGraphClose`、`TestDisposedObserverNotRetained`。
4. **一个源被多张图（多窗口）读**：每张图独立收到通知、各自标脏；一张图关闭不影响另一张。→ Task 6 测试 `TestTwoGraphsIndependent`。
5. **派生值函数 panic**：panic 要原样向上抛给调用 `Read` 的人，图状态保持可用（该派生值保持 Dirty，下次再读重算），追踪栈不能错位。→ Task 4 测试 `TestComputedPanicLeavesGraphUsable`。

---

## File Structure

| 文件 | 职责 |
|---|---|
| `ui/internal/reactive/doc.go` | 包注释：模型、线程规则、快照语义 |
| `ui/internal/reactive/graph.go` | `Graph`、内部节点 `node`、状态机（clean/check/dirty）、依赖边增删、追踪栈、`Drain`、`Post`、`Close` |
| `ui/internal/reactive/source.go` | `Source[T]`：权威值、版本、订阅表、`Set`/`Update`/`Peek`/`Read`，每图镜像节点 |
| `ui/internal/reactive/computed.go` | `Computed[T]`：每图一个实例的惰性派生值 |
| `ui/internal/reactive/observer.go` | `Observer`：可调度的叶子观察者（作用域与副作用的底座），`Run`、`Dispose`，脏观察者队列 |
| `ui/internal/reactive/*_test.go` | 各文件对应测试 |
| `ui/internal/reactive/bench_test.go` | 基准 |

---

### Task 1: 包骨架与 Graph 追踪栈

**Files:**
- Create: `ui/internal/reactive/doc.go`, `ui/internal/reactive/graph.go`
- Test: `ui/internal/reactive/graph_test.go`

**Interfaces:**
- Produces:
  - `type Graph struct{ ... }`
  - `func NewGraph(wake func()) *Graph` — `wake` 在收件箱从空变为非空时被调用一次（任意 goroutine），Runner 用它唤醒 UI 线程；可为 nil。
  - `func (g *Graph) Post(fn func())` — 任意 goroutine；把 `fn` 放进收件箱，图关闭后丢弃。
  - `func (g *Graph) Drain() int` — UI 线程；按入队顺序执行收件箱里的函数（执行期间新入队的也执行），返回执行个数。
  - `func (g *Graph) Close()` — UI 线程；之后 `Post` 丢弃、`wake` 不再调用，释放全部节点。
  - `func (g *Graph) Closed() bool`
  - 内部：`type node struct`（字段：`state uint8`、`version uint64`、`sources []edge`、`observers []*node`、`kind`、回调），`func (g *Graph) track(n *node)`（当前观察者登记依赖），`func (g *Graph) withObserver(n *node, fn func())`（压栈执行，`defer` 出栈，panic 时也出栈）。

- [ ] **Step 1: 写失败测试**（`graph_test.go` 顶部放全包共用的测试辅助：`func eqInt(a, b int) bool { return a == b }`、`eqBool`、`eqString` 同理）

```go
func TestPostDrainOrderAndWakeOnce(t *testing.T) {
	var wakes atomic.Int32
	g := NewGraph(func() { wakes.Add(1) })
	var got []int
	g.Post(func() { got = append(got, 1) })
	g.Post(func() { got = append(got, 2); g.Post(func() { got = append(got, 3) }) })
	if wakes.Load() != 1 { t.Fatalf("wake=%d, want 1 (only empty→non-empty)", wakes.Load()) }
	if n := g.Drain(); n != 3 { t.Fatalf("drained %d, want 3", n) }
	if !slices.Equal(got, []int{1, 2, 3}) { t.Fatalf("order %v", got) }
	g.Post(func() {})
	if wakes.Load() != 2 { t.Fatalf("wake after drain=%d, want 2", wakes.Load()) }
}

func TestPostAfterCloseDropped(t *testing.T) {
	var wakes atomic.Int32
	g := NewGraph(func() { wakes.Add(1) })
	g.Close()
	ran := false
	g.Post(func() { ran = true })
	if g.Drain() != 0 || ran || wakes.Load() != 0 { t.Fatal("post after close must be dropped without wake") }
}

func TestPostConcurrent(t *testing.T) { // -race
	g := NewGraph(nil)
	var wg sync.WaitGroup
	var n atomic.Int32
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); for j := 0; j < 1000; j++ { g.Post(func() { n.Add(1) }) } }()
	}
	wg.Wait()
	g.Drain()
	if n.Load() != 8000 { t.Fatalf("ran %d", n.Load()) }
}
```

- [ ] **Step 2: 运行确认失败**

Run: `cd /Users/admin/min/tango-next && go test ./ui/internal/reactive/ -run 'TestPost' -race`
Expected: FAIL（`undefined: NewGraph`）

- [ ] **Step 3: 实现 `graph.go` 的收件箱、`Post`/`Drain`/`Close` 与 `node`、追踪栈骨架；`doc.go` 写包注释**

收件箱用 `sync.Mutex` + 切片，`Drain` 交换切片后在锁外执行，循环直到为空；`wake` 在锁外调用。追踪栈为 `[]*node`。

- [ ] **Step 4: 运行确认通过**

Run: `go test ./ui/internal/reactive/ -run 'TestPost' -race -count=3`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add ui/internal/reactive
git -c user.name=tango -c user.email=903300326@qq.com commit -m "reactive: graph inbox and tracking stack"
```

---

### Task 2: Source（跨 goroutine 写、每图快照读）

**Files:**
- Create: `ui/internal/reactive/source.go`
- Test: `ui/internal/reactive/source_test.go`

**Interfaces:**
- Consumes: Task 1 的 `Graph`、`node`、`track`、`Post`。
- Produces:
  - `type Source[T any] struct{ ... }`
  - `func NewSource[T any](v T, equal func(a, b T) bool) *Source[T]` — `equal` 为 nil 时永不相等（每次 `Set` 都通知）；1b 对可比较类型传 `==`。
  - `func (s *Source[T]) Peek() T` — 任意 goroutine，返回权威最新值，不登记依赖。
  - `func (s *Source[T]) Set(v T)` — 任意 goroutine；`equal(old,v)` 为真时什么都不做；否则更新值、版本加一，并对每个订阅图 `Post` 一个「镜像失效」通知。
  - `func (s *Source[T]) Update(f func(old T) T)` — 任意 goroutine；在锁内以权威值调用 `f`（`f` 不得读写其他源），其余同 `Set`。
  - `func (s *Source[T]) Read(g *Graph) T` — 只在 `g` 的线程；首次在 `g` 上读时创建镜像节点并登记订阅；返回镜像缓存值；若当前有观察者则登记依赖。
  - 内部：镜像节点在 `g` 上收到失效通知时（`Drain` 中）刷新缓存值与版本、把下游标脏（Task 3 实现推送，这里先只刷新缓存）。

- [ ] **Step 1: 写失败测试**

```go
func TestSourcePeekSetFromAnyGoroutine(t *testing.T) {
	s := NewSource(0, func(a, b int) bool { return a == b })
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ { wg.Add(1); go func() { defer wg.Done(); for j := 0; j < 1000; j++ { s.Update(func(v int) int { return v + 1 }) } }() }
	wg.Wait()
	if s.Peek() != 8000 { t.Fatalf("peek=%d", s.Peek()) }
}

func TestUpdateUsesLatestValue(t *testing.T) {
	g := NewGraph(nil)
	s := NewSource(0, func(a, b int) bool { return a == b })
	_ = s.Read(g)
	s.Update(func(v int) int { return v + 1 })
	s.Update(func(v int) int { return v + 1 })
	if s.Peek() != 2 { t.Fatalf("peek=%d, want 2", s.Peek()) }
}

func TestReadIsSnapshotUntilDrain(t *testing.T) {
	g := NewGraph(nil)
	s := NewSource("a", func(a, b string) bool { return a == b })
	if s.Read(g) != "a" { t.Fatal() }
	s.Set("b")
	if got := s.Read(g); got != "a" { t.Fatalf("before drain read %q, want snapshot %q", got, "a") }
	g.Drain()
	if got := s.Read(g); got != "b" { t.Fatalf("after drain read %q, want %q", got, "b") }
}

func TestSetEqualIsNoop(t *testing.T) {
	var wakes atomic.Int32
	g := NewGraph(func() { wakes.Add(1) })
	s := NewSource(1, func(a, b int) bool { return a == b })
	_ = s.Read(g)
	s.Set(1)
	if wakes.Load() != 0 || g.Drain() != 0 { t.Fatal("equal Set must not notify") }
}

func TestManySetsOneNotificationPerDrain(t *testing.T) {
	g := NewGraph(nil)
	s := NewSource(0, func(a, b int) bool { return a == b })
	_ = s.Read(g)
	for i := 1; i <= 100; i++ { s.Set(i) }
	if n := g.Drain(); n > 1 { t.Fatalf("drained %d notifications, want coalesced to 1", n) }
	if s.Read(g) != 100 { t.Fatal() }
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/internal/reactive/ -run 'TestSource|TestUpdate|TestRead|TestSet|TestMany' -race`
Expected: FAIL（`undefined: NewSource`）

- [ ] **Step 3: 实现 `source.go`**

订阅表为 `[]sub{g *Graph; m *node; queued bool}`，在 `s.mu` 下维护；`queued` 实现每图合并（入队一次，镜像刷新时清除）。值存 `T`，在锁内读写；`Read` 读镜像缓存，不加 `s.mu`。镜像刷新时在锁内取最新值与版本。

- [ ] **Step 4: 运行确认通过**

Run: `go test ./ui/internal/reactive/ -race -count=3`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add ui/internal/reactive && git -c user.name=tango -c user.email=903300326@qq.com commit -m "reactive: cross-goroutine sources with per-graph snapshots"
```

---

### Task 3: 推送：Dirty/Check 标记与依赖边维护

**Files:**
- Modify: `ui/internal/reactive/graph.go`, `ui/internal/reactive/source.go`
- Test: `ui/internal/reactive/graph_test.go`

**Interfaces:**
- Consumes: Task 1、2。
- Produces（内部，供 Task 4/5 使用）：
  - `const (stateClean, stateCheck, stateDirty uint8)`
  - `func (g *Graph) markChanged(n *node)` — 源镜像值变化：直接下游置 Dirty，更远下游置 Check（已是 Dirty 的不降级）；遇到观察者节点调用其 `onDirty`（入队）。
  - `func (g *Graph) beginRun(n *node) runToken` / `func (g *Graph) endRun(n *node, t runToken)` — 观察者或派生值重算前后调用：期间 `track` 按读取顺序记录新依赖；`endRun` 移除本次未再读到的旧依赖（双向删边），保证条件依赖切换后旧源不再持有它。
  - `func (g *Graph) dispose(n *node)` — 删除 n 的全部入边与出边。

- [ ] **Step 1: 写失败测试**（借内部测试辅助 `testObserver(g, fn)`：最小观察者，`onDirty` 计数，供本任务验证推送；Task 5 会被正式 `Observer` 取代）

```go
func TestConditionalDependencySwitch(t *testing.T) {
	g := NewGraph(nil)
	flag := NewSource(true, eqBool)
	a := NewSource(1, eqInt)
	b := NewSource(2, eqInt)
	o := testObserver(g, func() { if flag.Read(g) { a.Read(g) } else { b.Read(g) } })
	o.run()
	flag.Set(false); g.Drain(); o.run()      // 现在依赖 flag、b
	o.dirtyCount = 0
	a.Set(10); g.Drain()
	if o.dirtyCount != 0 { t.Fatal("old dependency a must be released") }
	b.Set(20); g.Drain()
	if o.dirtyCount != 1 { t.Fatalf("dirty=%d, want 1", o.dirtyCount) }
}

func TestDisposeRemovesEdges(t *testing.T) {
	g := NewGraph(nil)
	a := NewSource(1, eqInt)
	o := testObserver(g, func() { a.Read(g) })
	o.run()
	g.dispose(o.n)
	if got := a.observerCount(g); got != 0 { t.Fatalf("source still holds %d observers", got) }
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/internal/reactive/ -run 'TestConditional|TestDispose' -race`
Expected: FAIL

- [ ] **Step 3: 实现标记推送与依赖边增删**

依赖记录用「本次读取序号 + 旧依赖切片原地复用」：重算开始时游标置 0，读到与旧依赖同位置同源则游标前进，不同则从该处起重建；结束时截断并对被截掉的源删除反向边。反向边存于源节点的 `observers` 切片，删除用交换末尾（记录下标避免 O(n) 查找）。

- [ ] **Step 4: 运行确认通过**

Run: `go test ./ui/internal/reactive/ -race -count=3`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add ui/internal/reactive && git -c user.name=tango -c user.email=903300326@qq.com commit -m "reactive: dirty/check propagation and dynamic dependency edges"
```

---

### Task 4: Computed（每图惰性派生值，拉取 + 版本比对）

**Files:**
- Create: `ui/internal/reactive/computed.go`
- Test: `ui/internal/reactive/computed_test.go`

**Interfaces:**
- Consumes: Task 1–3。
- Produces:
  - `type Computed[T any] struct{ ... }` — 句柄，可跨图共享；每张图惰性创建一个实例节点（句柄内 `sync.Mutex` 保护的 `map[*Graph]*computedNode[T]`，图 `Close` 时删除本图实例）。
  - `func NewComputed[T any](fn func(g *Graph) T, equal func(a, b T) bool) *Computed[T]` — `equal` 为 nil 时视为总是变化；重算结果与旧值 `equal` 时版本不变，下游 Check 节点因此可判定无需重算。
  - `func (c *Computed[T]) Read(g *Graph) T` — 只在 `g` 的线程；Clean 直接返回缓存；Check 时按依赖顺序逐个「确认」上游（上游是派生值则递归确认），任一上游版本变化才重算；Dirty 重算。登记当前观察者依赖。
  - `func (c *Computed[T]) Release(g *Graph)` — 释放 `g` 上的实例（1b 的 `UseComputed` 在作用域卸载时调用）。

- [ ] **Step 1: 写失败测试**

```go
func TestDiamondNoGlitchSingleEval(t *testing.T) {
	g := NewGraph(nil)
	a := NewSource(1, eqInt)
	var bRuns, cRuns, dRuns int
	b := NewComputed(func(g *Graph) int { bRuns++; return a.Read(g) * 2 }, eqInt)
	c := NewComputed(func(g *Graph) int { cRuns++; return a.Read(g) + 1 }, eqInt)
	var seen [][2]int
	d := NewComputed(func(g *Graph) int { dRuns++; x, y := b.Read(g), c.Read(g); seen = append(seen, [2]int{x, y}); return x + y }, eqInt)
	if d.Read(g) != 4 { t.Fatal() }
	a.Set(5); g.Drain()
	if d.Read(g) != 16 { t.Fatalf("d=%d, want 16", d.Read(g)) }
	if bRuns != 2 || cRuns != 2 || dRuns != 2 { t.Fatalf("runs b=%d c=%d d=%d, want 2 each", bRuns, cRuns, dRuns) }
	for _, p := range seen { if !(p == [2]int{2, 2} || p == [2]int{10, 6}) { t.Fatalf("glitch: d saw %v", p) } }
}

func TestComputedEqualStopsPropagation(t *testing.T) {
	g := NewGraph(nil)
	a := NewSource(1, eqInt)
	parity := NewComputed(func(g *Graph) int { return a.Read(g) % 2 }, eqInt)
	var runs int
	label := NewComputed(func(g *Graph) int { runs++; return parity.Read(g) }, eqInt)
	label.Read(g)
	a.Set(3); g.Drain()
	label.Read(g)
	if runs != 1 { t.Fatalf("label recomputed %d times, want 1 (parity unchanged)", runs) }
}

func TestComputedLazy(t *testing.T) {
	g := NewGraph(nil)
	a := NewSource(1, eqInt)
	var runs int
	c := NewComputed(func(g *Graph) int { runs++; return a.Read(g) }, eqInt)
	c.Read(g)
	for i := 2; i < 10; i++ { a.Set(i); g.Drain() }
	if runs != 1 { t.Fatalf("computed ran %d times without being read", runs) }
}

func TestComputedPerGraph(t *testing.T) {
	g1, g2 := NewGraph(nil), NewGraph(nil)
	a := NewSource(1, eqInt)
	c := NewComputed(func(g *Graph) int { return a.Read(g) * 10 }, eqInt)
	if c.Read(g1) != 10 || c.Read(g2) != 10 { t.Fatal() }
	a.Set(2); g1.Drain()
	if c.Read(g1) != 20 { t.Fatal("g1 drained") }
	if c.Read(g2) != 10 { t.Fatal("g2 not drained yet must keep its snapshot") }
}

func TestComputedPanicLeavesGraphUsable(t *testing.T) {
	g := NewGraph(nil)
	a := NewSource(0, eqInt)
	c := NewComputed(func(g *Graph) int { if a.Read(g) == 1 { panic("boom") }; return a.Read(g) }, eqInt)
	c.Read(g)
	a.Set(1); g.Drain()
	func() { defer func() { if recover() == nil { t.Fatal("panic must propagate") } }(); c.Read(g) }()
	a.Set(2); g.Drain()
	if c.Read(g) != 2 { t.Fatal("graph must recover after panic") }
	if g.trackingDepth() != 0 { t.Fatal("tracking stack leaked") }
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/internal/reactive/ -run 'TestDiamond|TestComputed' -race`
Expected: FAIL

- [ ] **Step 3: 实现 `computed.go`**

确认算法：节点为 Check 时，按依赖顺序对每个上游：若上游是派生值先递归确认（可能重算）；比较「记录时的上游版本」与「当前上游版本」，不同则本节点转 Dirty 并停止检查。Dirty 则在 `withObserver` 下重算，结果与旧值不等时版本加一。重算期间检测到自身再次被读（环）时 panic 并给出清楚信息。panic 时节点保持 Dirty，`withObserver` 的 defer 保证出栈。

- [ ] **Step 4: 运行确认通过**

Run: `go test ./ui/internal/reactive/ -race -count=3`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add ui/internal/reactive && git -c user.name=tango -c user.email=903300326@qq.com commit -m "reactive: lazy per-graph computed values"
```

---

### Task 5: Observer 与调度轮（作用域/副作用的底座、级联上限）

**Files:**
- Create: `ui/internal/reactive/observer.go`
- Modify: `ui/internal/reactive/graph_test.go`（删除 Task 3 的 `testObserver` 辅助，改用 `Observer`）
- Test: `ui/internal/reactive/observer_test.go`

**Interfaces:**
- Consumes: Task 1–4。
- Produces:
  - `type Observer struct{ ... }`
  - `func (g *Graph) NewObserver(depth int, run func()) *Observer` — `depth` 为树深（1b 用作用域深度，副作用用一个大于所有作用域的值），调度时按 `depth` 升序、同深度按创建顺序。
  - `func (o *Observer) Run()` — 在追踪下执行 `run`，更新依赖，清除 Dirty。
  - `func (o *Observer) Dirty() bool`
  - `func (o *Observer) MarkDirty()` — 外部（输入事件命中）手动标脏并入队。
  - `func (o *Observer) Dispose()` — 删除全部边、移出队列；之后 `Run`/`MarkDirty` 为空操作。
  - `func (g *Graph) TakeDirty() []*Observer` — 返回并清空当前脏队列（已排序、已去重、跳过已释放的）。Check 状态的观察者在这里先做确认，确认无变化的不返回。
  - `func (g *Graph) Settle(limit int, run func(o *Observer)) (rounds int, err error)` — 循环：`Drain()` → `TakeDirty()` → 对每个调用 `run`（1b 在里面决定是否跳过子树）；直到无脏观察者且收件箱为空。超过 `limit` 轮返回 `ErrCascadeLimit`，剩余脏观察者保留在队列里（下一帧继续）。
  - `var ErrCascadeLimit = errors.New("reactive: cascade did not settle")`

- [ ] **Step 1: 写失败测试**

```go
func TestObserverWritesOwnDependency(t *testing.T) {
	g := NewGraph(nil)
	count := NewSource(0, eqInt)
	clicks := 1
	var shown []int
	o := g.NewObserver(0, func() {
		shown = append(shown, count.Read(g))
		if clicks > 0 { clicks--; count.Set(count.Peek() + 1) }
	})
	o.Run()
	rounds, err := g.Settle(8, func(o *Observer) { o.Run() })
	if err != nil { t.Fatal(err) }
	if !slices.Equal(shown, []int{0, 1}) { t.Fatalf("shown %v, want [0 1]", shown) }
	if rounds != 1 { t.Fatalf("rounds=%d, want 1", rounds) }
}

func TestCascadeLimit(t *testing.T) {
	g := NewGraph(nil)
	n := NewSource(0, eqInt)
	o := g.NewObserver(0, func() { n.Set(n.Read(g) + 1) }) // 永不收敛
	o.Run()
	rounds, err := g.Settle(5, func(o *Observer) { o.Run() })
	if !errors.Is(err, ErrCascadeLimit) || rounds != 5 { t.Fatalf("rounds=%d err=%v", rounds, err) }
	if !o.Dirty() { t.Fatal("unsettled observer must stay queued for next frame") }
}

func TestDirtyOrderByDepthThenCreation(t *testing.T) {
	g := NewGraph(nil)
	s := NewSource(0, eqInt)
	var order []string
	mk := func(name string, depth int) *Observer { o := g.NewObserver(depth, func() { s.Read(g); order = append(order, name) }); o.Run(); return o }
	mk("child", 2); mk("root", 0); mk("mid-a", 1); mk("mid-b", 1)
	order = nil
	s.Set(1)
	g.Settle(4, func(o *Observer) { o.Run() })
	if !slices.Equal(order, []string{"root", "mid-a", "mid-b", "child"}) { t.Fatalf("order %v", order) }
}

func TestObserverCheckSkipsWhenComputedUnchanged(t *testing.T) {
	g := NewGraph(nil)
	a := NewSource(1, eqInt)
	parity := NewComputed(func(g *Graph) int { return a.Read(g) % 2 }, eqInt)
	runs := 0
	o := g.NewObserver(0, func() { runs++; parity.Read(g) })
	o.Run()
	a.Set(3)
	g.Settle(4, func(o *Observer) { o.Run() })
	if runs != 1 { t.Fatalf("observer ran %d times, want 1", runs) }
}

func TestMarkDirtyWithoutSourceChange(t *testing.T) {
	g := NewGraph(nil)
	runs := 0
	o := g.NewObserver(0, func() { runs++ })
	o.Run()
	o.MarkDirty()
	g.Settle(4, func(o *Observer) { o.Run() })
	if runs != 2 { t.Fatalf("runs=%d", runs) }
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/internal/reactive/ -run 'TestObserver|TestCascade|TestDirtyOrder|TestMarkDirty' -race`
Expected: FAIL

- [ ] **Step 3: 实现 `observer.go`**

脏队列为切片 + `queued` 标志去重，`TakeDirty` 时按 `(depth, seq)` 排序（`slices.SortFunc`）。观察者在运行中被再次标脏（写了自己读过的源）时，因其处于运行中，`markChanged` 只记 `queued`，运行结束后保持 Dirty 进入下一轮。

- [ ] **Step 4: 运行确认通过**

Run: `go test ./ui/internal/reactive/ -race -count=3`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add ui/internal/reactive && git -c user.name=tango -c user.email=903300326@qq.com commit -m "reactive: observers, ordered dirty queue and settle loop"
```

---

### Task 6: 生命周期、多图与泄漏

**Files:**
- Modify: `ui/internal/reactive/graph.go`, `source.go`, `computed.go`
- Test: `ui/internal/reactive/lifecycle_test.go`

**Interfaces:**
- Consumes: Task 1–5。
- Produces: `Graph.Close()` 在关闭时从它读过的每个 `Source` 订阅表中移除自己、删除每个 `Computed` 句柄里的本图实例；`Source` 写入时跳过已关闭的图。无新增公开签名。

- [ ] **Step 1: 写失败测试**

```go
func TestTwoGraphsIndependent(t *testing.T) {
	g1, g2 := NewGraph(nil), NewGraph(nil)
	s := NewSource(0, eqInt)
	r1, r2 := 0, 0
	o1 := g1.NewObserver(0, func() { r1++; s.Read(g1) }); o1.Run()
	o2 := g2.NewObserver(0, func() { r2++; s.Read(g2) }); o2.Run()
	s.Set(1)
	g1.Settle(4, func(o *Observer) { o.Run() })
	g2.Close()
	s.Set(2)
	g1.Settle(4, func(o *Observer) { o.Run() })
	if r1 != 3 || r2 != 1 { t.Fatalf("r1=%d r2=%d, want 3 and 1", r1, r2) }
	if s.subscriberCount() != 1 { t.Fatalf("closed graph still subscribed") }
}

func TestWriteAfterGraphClose(t *testing.T) {
	var wakes atomic.Int32
	g := NewGraph(func() { wakes.Add(1) })
	s := NewSource(0, eqInt)
	_ = s.Read(g)
	g.Close()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ { wg.Add(1); go func() { defer wg.Done(); for j := 0; j < 500; j++ { s.Update(func(v int) int { return v + 1 }) } }() }
	wg.Wait()
	if wakes.Load() != 0 { t.Fatal("closed graph woken") }
}

func TestDisposedObserverNotRetained(t *testing.T) {
	g := NewGraph(nil)
	s := NewSource(0, eqInt)
	var wp weak.Pointer[Observer]
	func() {
		o := g.NewObserver(0, func() { s.Read(g) })
		o.Run()
		wp = weak.Make(o)
		o.Dispose()
	}()
	runtime.GC(); runtime.GC()
	if wp.Value() != nil { t.Fatal("disposed observer still reachable from source/graph") }
}

func TestCreateDisposeManyNoGrowth(t *testing.T) {
	g := NewGraph(nil)
	s := NewSource(0, eqInt)
	for i := 0; i < 100000; i++ { o := g.NewObserver(1, func() { s.Read(g) }); o.Run(); o.Dispose() }
	if n := s.observerCount(g); n != 0 { t.Fatalf("mirror still has %d observers", n) }
	if g.nodeCount() > 16 { t.Fatalf("graph retains %d nodes", g.nodeCount()) }
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/internal/reactive/ -run 'TestTwoGraphs|TestWriteAfter|TestDisposed|TestCreateDispose' -race`
Expected: FAIL（至少 `subscriberCount`/`nodeCount` 未定义或断言失败）

- [ ] **Step 3: 实现关闭清理与镜像回收**

图记录自己创建过的镜像（`[]mirrorRef`，含源的反注册函数）与 `Computed` 实例；`Close` 时逐一反注册。镜像节点在其下游观察者数降为 0 时不必立即删除（避免抖动），但 `nodeCount` 统计只计活跃节点；空闲镜像在 `Close` 时统一回收。

- [ ] **Step 4: 运行确认通过**

Run: `go test ./ui/internal/reactive/ -race -count=3`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add ui/internal/reactive && git -c user.name=tango -c user.email=903300326@qq.com commit -m "reactive: graph close, multi-graph subscriptions and leak tests"
```

---

### Task 7: 基准与收尾检查

**Files:**
- Create: `ui/internal/reactive/bench_test.go`

**Interfaces:**
- Consumes: 全部。

- [ ] **Step 1: 写基准**

- `BenchmarkReadTracked`：一个观察者在一次运行中 `Read` 同一张图上的 1 万个不同源；报告每次 `Read` 纳秒数（目标量级：几十纳秒以内，写进报告，不设硬门槛）。
- `BenchmarkFanout10k`：一个源被 1 万个观察者依赖，`Set` + `Settle`（`run` 为空函数），报告每轮耗时与分配。
- `BenchmarkOneOfManyChanges`：1k / 10k / 100k 个观察者各依赖自己的源，只改一个源后 `Settle`；三档耗时应基本持平（这是 spec §8「构建开销与规模无关」在内核层面的前置证据）。用子基准 `b.Run("n=1000"...)`。
- `BenchmarkDiamondDepth`：深度 100 的派生值链，改根后读末端。

- [ ] **Step 2: 运行基准**

Run: `go test ./ui/internal/reactive/ -run '^$' -bench . -benchmem -count=5 | tee /Users/admin/min/outputs/tango-signals-1a/bench.txt`
Expected: 全部完成；`BenchmarkOneOfManyChanges` 三档 ns/op 差距在 2 倍以内。若超出，定位原因（通常是 `TakeDirty` 或 `Drain` 中有 O(n) 扫描）并修正后重跑。

- [ ] **Step 3: 收尾检查**

Run:
```bash
cd /Users/admin/min/tango-next
gofmt -l ui/internal/reactive
go test ./ui/internal/reactive/ -race -count=5
GOOS=windows go vet ./ui/internal/reactive && GOOS=linux go vet ./ui/internal/reactive && GOOS=android go vet ./ui/internal/reactive
go run ./internal/cmd/apitxt -check
```
Expected: `gofmt` 无输出；测试 PASS；三处 vet 无输出；apitxt 通过（内部包不进 API）。

- [ ] **Step 4: 写简短报告并提交**

报告 `/Users/admin/min/outputs/tango-signals-1a/report.md`（中文）：实现概要、各基准 P50、与 spec 正确性条目逐条对应的测试名。

```bash
git add ui/internal/reactive && git -c user.name=tango -c user.email=903300326@qq.com commit -m "reactive: benchmarks"
```
