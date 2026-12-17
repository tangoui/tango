# Signals 第 2b 步：增量算子 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在 2a 的 `ui.Collection` 之上实现增量算子：`Filter`、`Map`、`Sort`、`GroupBy`、`Children`、`Flatten`、`Count`、`Sum`。处理一条源变更的开销为 O(1) 或 O(log n)（稳定排序为 O(log² n)），每个算子的输出都和全量重算逐项一致，并且能继续串接下一个算子。

**Architecture:** 引入只读视图接口 `ui.View[K, V]`，`Collection` 和每个算子的输出都实现它。算子在包级别构造一次（和 `NewComputed` 一样），在每个窗口里被读到时才实例化。每轮 `Drain` 之后，算子用上游的游标取出新变更，增量更新自己的输出。输出存放在窗口本地的可变结构里（单线程，不加锁），对读取者同样按 key、位置、条数登记依赖，并且为下游维护一份变更记录。谓词或比较函数里读了信号时，信号一变就整体重算。

**Tech Stack:** Go 1.26 泛型；2a 的 `ui/internal/reactive/collection.go`（`CollectionSource`、`Snapshot`、`Cursor`、`collectionMirror`）、`ui/internal/pcoll`。

**Spec:** `docs/superpowers/specs/2026-12-17-signals-step2-collections-design.md` §7.3（算子表和参考语义）、§7.5、§8。前序报告：`/Users/admin/min/outputs/tango-signals-2a/report.md`（「留给 2b 的接口草案」一节）。

## Global Constraints

- 在 `next` 拉出的分支上工作；提交作者为 `tango <903300326@qq.com>`，不加任何 AI 署名；不推送、不合并、不用裸 `git stash`。
- 每个提交须通过：`gofmt -l` 为空、`go build ./...`、`go vet ./ui/...`、`GOOS=windows go vet ./ui/...`、`GOOS=linux go vet ./ui/...`、`go run ./internal/cmd/apitxt -check`（先 `-w`）、`cd cmd/tan && GOWORK=off go build -mod=readonly ./...`。
- 新测试一律加 `-race` 跑。每个任务结束跑 `go test ./ui/... -count=1 -timeout 60m` 和 `go test -tags tango_dev ./ui/... -count=1 -timeout 60m`（纯度报告须为空）。高负载下只有计时断言失败、且隔离复跑三次都通过的，记为环境噪声。
- 新公开 API 保持实验级，不列入 `api/stable/ui.txt`。热路径不用反射。
- 内存目标是用户 12-17 定的「尽可能极致」：每个算子每条数据的额外字节都要报告，不设硬上限，但不得牺牲复杂度门槛、正确性和多窗口一致性。
- 复杂度门槛：1k、10k、100k 三档，按隔离口径（与全量测试错开）做配对基准，三档耗时之比 ≤ 2 倍。

## 已定的 API（主会话的决定，依据 spec §7.3）

```go
// 只读视图。Collection 和所有算子的输出都实现它。读取方法在构建中登记依赖，规则与 2a 的 Collection 相同。
type View[K comparable, V any] interface {
    Len(cx *Context) int
    At(cx *Context, i int) (K, V)
    KeyAt(cx *Context, i int) K
    Get(cx *Context, k K) (V, bool)
    IndexOf(cx *Context, k K) int
    Range(cx *Context, from, to int, fn func(i int, k K, v V) bool)
    // 未导出方法：取每个窗口的内部源，供算子串接；外部包不能实现 View
}

func Filter[K comparable, V any](src View[K, V], pred func(cx *Context, k K, v V) bool) View[K, V]
func Map[K comparable, V, W any](src View[K, V], fn func(cx *Context, k K, v V) W) View[K, W]
func Sort[K comparable, V any](src View[K, V], cmp func(cx *Context, a, b Entry[K, V]) int) View[K, V] // 稳定
type Group[G comparable, K comparable, V any] struct{ Key G; Items View[K, V] }
func GroupBy[K comparable, V any, G comparable](src View[K, V], key func(k K, v V) G, cmp func(a, b G) int) View[G, Group[G, K, V]]
func GroupByOrdered[K comparable, V any, G cmp.Ordered](src View[K, V], key func(k K, v V) G) View[G, Group[G, K, V]]
type Tree[K comparable, V any] interface {
    Roots() View[K, V]
    ChildrenOf(k K) View[K, V] // 没有子节点时返回空视图
}
func Children[K comparable, V any](src View[K, V], parent func(k K, v V) (K, bool)) Tree[K, V] // 返回 false 表示根
type FlatRow[K comparable, V any] struct{ Key K; Val V; Depth int; HasChildren bool }
func Flatten[K comparable, V any](tree Tree[K, V], expanded *Collection[K, struct{}]) View[K, FlatRow[K, V]]
func Count[K comparable, V any](src View[K, V]) *Computed[int]
func Sum[K comparable, V any, N int | int64 | float64](src View[K, V], f func(k K, v V) N) *Computed[N]
```

- `pred`、`fn`、`cmp` 接收 `cx`：在里面读了信号（比如搜索词）时，这些读取登记为「算子级」依赖，信号一变，算子整体重算一次（O(n)）。`GroupBy` 的 `key` 和 `Children` 的 `parent` 不接收 `cx`，只能依赖条目本身。
- `Flatten` 的展开集合用 `*Collection[K, struct{}]`，不用 `Signal[map]`（主会话的决定）：这样展开、收起一个节点会产生一条变更，可以增量处理，不需要对比整张表。
- 参考语义按 spec §7.3：`Sort` 是稳定排序；`GroupBy` 组按 `cmp` 排序，组内顺序跟随源；`Sum` 对整数要求完全相等，对浮点数按相对误差 1e-9 判定，每 4096 条变更全量重算一次。
- 算子只能在构建之外构造，一般是包级变量或组件的入参；在构建中每帧新建算子，开发版报告。

## Review Focus

1. **谓词读了信号，同一轮里源也有变更**：这一轮应当整体重算一次，并且不重复应用源变更，结果等于按新谓词对新数据重算。
2. **`Sort` 中某条被 `Update` 后排序位置不变**：读它位置的作用域不该重跑，只有读它值的作用域重跑。
3. **`Children` 中节点改了父 key**：整棵子树搬到新父节点下，旧父的子视图和新父的子视图都要正确。如果 `Flatten` 里新旧父都处于展开状态，行要整体移动。
4. **上游落后被迫 Reset 时**：下游链上的每个算子都整体重建，结果仍然一致，并且只重建一次。
5. **两个窗口以不同节奏读同一条算子链**：各自独立实例化，结果各自一致；一个窗口关闭后，它的算子实例被释放。

---

### Task 1: 算子框架与窗口本地输出存储

**Files:**
- Create: `ui/internal/reactive/op.go`、`ui/internal/reactive/op_store.go`、`ui/internal/reactive/op_test.go`
- Modify: `ui/internal/reactive/collection.go`（把镜像的依赖节点与标脏逻辑抽成可复用的部分，`CollectionSource` 的行为不变）

**Interfaces:**
- Consumes: 2a 的 `Cursor`、`Snapshot`、`collectionMirror` 中的依赖登记逻辑。
- Produces（内部）：
  ```go
  // 每个窗口一份的可读源：Collection 镜像和算子实例都实现它
  type viewSource[K comparable, V any] interface {
      view() viewReader[K, V]             // 本轮固定的读取：Len/At/KeyAt/Get/IndexOf/Range，不登记依赖
      track(kind readKind, key K, pos int) // 读取方登记依赖
      cursor() opCursor[K]                // 下游用：Next() ([]Change[K], reset bool)、Close()
  }
  type opStore[K comparable, V any] struct{ ... } // 窗口本地、可变、按位置 O(log n)、按 key O(1) 的有序存储，并带变更记录
  type operator[K comparable, V any] struct{ ... } // 实例化、按上游变更增量更新、按算子级依赖整体重算、无读取方时释放
  ```
- 存储由构建者选择（可变的带计数 B 树加 key→叶子定位，或复用 `pcoll.Order` 的可变模式），只要满足复杂度门槛，并报告每条字节数。

- [ ] **Step 1:** 写失败测试：
  - `TestIdentityOperatorMatchesSourceRandom`：一个不做任何变换的内部算子（直接透传），对源做 10 000 步随机混合写入，每一轮输出都要和源快照逐项相同。
  - `TestOperatorChainOfThreeIdentity`：三个透传算子串起来，结果一致；改一个 key 时，末端只有读这个 key 的观察者被标脏。
  - `TestOperatorReleasedWithoutReaders`：读取方全部释放后，算子实例和它对上游的游标一起释放。
  - `TestOperatorUpstreamResetRebuildsOnce`（Review Focus 第 4 条）。
- [ ] **Step 2:** 运行，确认失败。
- [ ] **Step 3:** 实现。
- [ ] **Step 4:** `go test -race ./ui/internal/reactive/ -count=3` 通过。
- [ ] **Step 5:** 提交 `reactive: incremental operator framework and window-local view store`。

### Task 2: `Filter` 和 `Map`

**Files:**
- Create: `ui/internal/reactive/op_filter.go`、`ui/internal/reactive/op_map.go`、对应 `_test.go`
- Create: `ui/internal/reactive/op_harness_test.go`（随机对照测试的公共工具）

**Interfaces:**
- Consumes: Task 1。
- Produces: 内部的 `newFilter`、`newMap`，签名与公开 API 对应，回调接收的 `*Graph` 由 Task 6 包装成 `*Context`。
- 公共工具 `checkOperatorRandom[K, V, W](t, steps int, build func(src) viewSource[K, W], ref func([]Entry[K, V]) []Entry[K, W])`：随机写入源，每轮把算子输出和 `ref(源全量)` 逐项比较。后续任务复用。

- [ ] **Step 1:** 写失败测试：
  - `TestFilterRandom`、`TestMapRandom`：用公共工具，各跑 10 000 步。
  - `TestFilterPredicateSignalRecomputes`：谓词读一个信号，改信号后结果等于按新谓词重算；同一轮里同时写源，结果仍然正确（Review Focus 第 1 条）。
  - `TestMapCachesPerKey`：`Update` 一条时 `fn` 只被调用一次。
- [ ] **Step 2–4:** 确认失败 → 实现 → 通过（含 `-race`）。
- [ ] **Step 5:** 提交 `reactive: incremental Filter and Map`。

### Task 3: 稳定 `Sort`

**Files:**
- Create: `ui/internal/reactive/op_sort.go`、`op_sort_test.go`

**Interfaces:**
- Consumes: Task 1、2 的公共工具。
- 一条变更的处理：从旧位置删除，再按 `cmp` 二分插入。比较相等时用源位置决胜（经源的 `IndexOf`，O(log n)）。值改了但排序位置不变时，输出只产生 `Updated`，不产生 `Moved`。

- [ ] **Step 1:** 写失败测试：
  - `TestSortRandomStable`：`ref` 用 `slices.SortStableFunc`。
  - `TestSortUpdateWithoutMoveKeepsPositionReaders`（Review Focus 第 2 条）。
  - `TestSortComparatorSignalRecomputes`。
- [ ] **Step 2–4:** 确认失败 → 实现 → 通过。
- [ ] **Step 5:** 提交 `reactive: incremental stable Sort`。

### Task 4: `GroupBy`

**Files:**
- Create: `ui/internal/reactive/op_group.go`、`op_group_test.go`

**Interfaces:**
- Consumes: Task 1–3。
- 输出是「组 key → 组」的有序视图，每个组的 `Items` 本身是一个视图，组内顺序跟随源。一条变更只影响它所在的组：改了组 key 时，从旧组移到新组；组变空时删掉这个组；出现新组 key 时插入新组。

- [ ] **Step 1:** 写失败测试：
  - `TestGroupByRandom`：`ref` 是按组 key 排序的稳定分桶。
  - `TestGroupByMoveBetweenGroups`
  - `TestGroupByEmptyGroupRemoved`
  - `TestGroupItemsViewIsIncremental`：组内改一条时，只有读这一条的观察者被标脏。
- [ ] **Step 2–4:** 确认失败 → 实现 → 通过。
- [ ] **Step 5:** 提交 `reactive: incremental GroupBy`。

### Task 5: `Children` 和 `Flatten`

**Files:**
- Create: `ui/internal/reactive/op_tree.go`、`op_flatten.go`、对应 `_test.go`

**Interfaces:**
- Consumes: Task 1–4。
- `Children`：维护「父 key → 子视图」索引，子视图里的顺序跟随源。父 key 指向不存在的节点时，这个节点当作根（主会话的决定），并且父节点后来出现时，会自动挂过去。父链出现环时，开发版报告，环上的节点当作根处理。
- `Flatten`：按 `expanded` 拍平。一个节点可见，当且仅当它的所有祖先都在 `expanded` 里。
  - 展开一个节点：插入它可见的后代，开销与插入的行数成正比。
  - 收起一个节点：删除这些行，开销同样与删除的行数成正比。
  - 普通改动：O(log n)。
  - 行内的 `Depth` 和 `HasChildren` 随结构变化同步更新。

- [ ] **Step 1:** 写失败测试：
  - `TestChildrenRandom`：随机改父 key，`ref` 是从扁平数据全量重建的树。
  - `TestChildrenReparentSubtree`（Review Focus 第 3 条）。
  - `TestChildrenOrphanAttachesWhenParentAppears`
  - `TestFlattenRandom`：随机混合写入源和写入展开集合，`ref` 是全量深度优先拍平。
  - `TestFlattenExpandCostProportional`：展开一个有 10 个可见后代的节点，内部处理的条数为 10 加常数，与总数（10 万）无关。
- [ ] **Step 2–4:** 确认失败 → 实现 → 通过。
- [ ] **Step 5:** 提交 `reactive: incremental Children and Flatten`。

### Task 6: `Count`、`Sum` 与公开 API

**Files:**
- Create: `ui/view.go`、`ui/ops.go`、`ui/ops_test.go`
- Modify: `ui/collection.go`（实现 `View`）、`api/go/ui.txt`、`api/go/ui_mobile.txt`

**Interfaces:**
- Produces: 「已定的 API」一节中的全部公开声明。`Count`、`Sum` 返回 `*Computed`，内部按变更增减；浮点 `Sum` 每 4096 条变更全量重算一次。

- [ ] **Step 1:** 写失败测试：
  - `TestSumFloatToleranceAndPeriodicRecompute`
  - `TestCountTracksInsertRemove`
  - `TestOpsInScopesRerunOnlyAffectedRows`：`ui.Comp` 显示 `Sort(Filter(coll, …))` 的可见 20 行，`Update` 一条不影响排序的数据时，只有那一行的作用域重跑。
  - `TestOpsTwoWindowsIndependent`（Review Focus 第 5 条）
  - `TestOperatorConstructedDuringBuildReported`（`tango_dev`）
- [ ] **Step 2–4:** 确认失败 → 实现 → `apitxt -w` 后 `-check` → 通过两项全量测试。
- [ ] **Step 5:** 提交 `ui: View and incremental collection operators`。

### Task 7: 基准、内存报告与收尾

**Files:**
- Create: `ui/ops_bench_test.go`、`/Users/admin/min/outputs/tango-signals-2b/report.md`、`bench.txt`

- [ ] **Step 1:** 基准，1k、10k、100k 三档，测「改一条」「追加一条」「删一条」从写入到可见作用域重跑完成的耗时：
  - `BenchmarkFilterChain`：`Filter`
  - `BenchmarkSortChain`：`Sort(Filter)`
  - `BenchmarkGroupChain`：`GroupBy`
  - `BenchmarkFlattenChain`：`Flatten(Children)`，展开约 1% 的节点
  - `BenchmarkStreamingLastItem`：`Sort(Filter)` 链上每次改最后一条（模拟 AI 流式输出）
- [ ] **Step 2:** 在低负载下隔离跑七组配对，每项三档耗时之比 ≤ 2 倍（`Sort` 按 O(log² n) 的预期判定，仍要求 ≤ 2 倍）。
- [ ] **Step 3:** 内存报告 `TestOpsMemoryReport`（受 `TANGO_MEM_REPORT=1` 控制）：10 万条，分别测 `Filter`（保留一半）、`Sort`、`GroupBy`（100 个组）、`Children` 加 `Flatten`（全部展开）的每条额外字节；另测 2 个窗口时的增量。
- [ ] **Step 4:** 写中文报告：各任务提交、Review Focus 对应的测试、基准表、内存表、偏离计划之处，以及留给 2c 的组件接入要点（各组件该用哪个算子）。
- [ ] **Step 5:** 提交 `ui: operator benchmarks and memory report`，工作区保持干净。
