# Signals 第 2a 步：集合与变更记录 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 实现 `ui.Collection[K, V]`：任何 goroutine 都能按 key 增删改移；每个窗口每轮固定读一个版本；读取按 key、按位置、按条数分别登记依赖；变更记录供 2b 的增量算子消费。

**Architecture:** 底层是 `ui/internal/pcoll` 中的持久化（路径复制）有序树和持久化 key 索引，每次写入 O(log n)，各版本之间共享未改动的部分。`ui/internal/reactive` 在其上加集合源：写入加锁，产生新版本和变更记录，像 `Source` 一样把刷新任务投递给订阅它的窗口图。每个窗口有一份镜像，在 `Drain` 时固定到最新版本，并按新变更把对应的依赖节点标脏。`ui/collection.go` 提供公开 API。

**Tech Stack:** Go 1.26 泛型，`ui/internal/reactive`（1a 内核：`node`、`track`、`markChanged`、`enqueue`）。

**Spec:** `docs/superpowers/specs/2026-12-17-signals-step2-collections-design.md`（§7.1、§7.2、§7.5、§8）。前序：`docs/superpowers/specs/2026-12-15-signals-core-design.md`、`ui/internal/reactive/source.go`、`ui/signal.go`。

## Global Constraints

- 在 `next` 拉出的分支上工作；提交作者为 `tango <903300326@qq.com>`，不加任何 AI 署名；不推送、不合并、不用裸 `git stash`。
- 每个提交须通过：`gofmt -l` 为空、`go build ./...`、`go vet ./ui/...`、`GOOS=windows go vet ./ui/...`、`GOOS=linux go vet ./ui/...`、`go run ./internal/cmd/apitxt -check`（先 `-w`）、`cd cmd/tan && GOWORK=off go build -mod=readonly ./...`。
- 新代码的测试一律加 `-race` 跑；任务结束时跑 `go test ./ui/... -count=1 -timeout 60m` 和 `go test -tags tango_dev ./ui/... -count=1 -timeout 60m`。高负载下只有计时断言失败、且隔离复跑三次都通过的，记为环境噪声。
- 新公开 API（`Collection`、`Entry`、`Batch`、`Change`、`ChangeKind`）在 `api/stable/ui.txt` 中**不**列入，保持实验级。
- 热路径不用反射。key 的类型约束为 `comparable`。

## Review Focus

1. **一个窗口在构建中途，另一 goroutine 写入**：本轮读到的必须全是固定的那个版本，`Len` 和 `At` 不能相互矛盾。
2. **在开头插入一条**：所有位置读取者的「第 i 条」都变了，要全部重跑；只读了某个 key 的作用域不该重跑。
3. **同一轮里对同一个 key 先插入再删除**：读取方看到的净效果是「没变」，变更记录仍须让算子能正确重放。
4. **作用域卸载后**：它登记过的 key、位置依赖节点要释放，10 万条滚动一遍之后，节点数不能一直增长。
5. **读取方长时间不读**（比如窗口最小化）：变更记录不能无限增长；它恢复后按 Reset 整体重建一次。

---

### Task 1: 持久化有序树 `pcoll.Seq`

**Files:**
- Create: `ui/internal/pcoll/seq.go`、`ui/internal/pcoll/seq_test.go`、`ui/internal/pcoll/bench_test.go`

**Interfaces:**
- Produces（全部不可变，修改返回新值）：
  ```go
  type Seq[T any] struct{ ... } // 零值是空序列
  func (s Seq[T]) Len() int
  func (s Seq[T]) At(i int) T                   // O(log n)
  func (s Seq[T]) Insert(i int, v T) Seq[T]     // O(log n)，路径复制
  func (s Seq[T]) Delete(i int) Seq[T]
  func (s Seq[T]) Set(i int, v T) Seq[T]
  func (s Seq[T]) Range(from, to int, fn func(i int, v T) bool)
  func FromSlice[T any](v []T) Seq[T]           // O(n) 批量构建
  ```
- 结构：B+ 树，内部节点存子树条数，叶子容量 32~64（由构建者基准选定）。

- [ ] **Step 1:** 写 `TestSeqMatchesSliceRandom`：固定种子，随机执行 Insert、Delete、Set 共 20 000 步，每 100 步把 `Range` 的结果和参考切片逐项比较。另写 `TestSeqOldVersionsUnchanged`：保留 50 个历史版本，最后逐个核对内容没被后续修改影响。
- [ ] **Step 2:** 运行，确认失败。
- [ ] **Step 3:** 实现。
- [ ] **Step 4:** 测试通过；`BenchmarkSeqInsertMiddle`、`BenchmarkSeqAt` 在 1k、10k、100k 三档，单次耗时之比 ≤ 2 倍，并记录每次写入的分配字节数。
- [ ] **Step 5:** 提交 `pcoll: persistent order-statistic sequence`。

### Task 2: 持久化 key 索引 `pcoll.Map` 和位置反查

**Files:**
- Create: `ui/internal/pcoll/map.go`、`ui/internal/pcoll/map_test.go`
- Modify: `ui/internal/pcoll/seq.go`（加位置反查需要的标签）

**Interfaces:**
- Produces：
  ```go
  type Map[K comparable, V any] struct{ ... } // 持久化哈希映射（HAMT），零值为空
  func (m Map[K, V]) Get(k K) (V, bool)
  func (m Map[K, V]) Set(k K, v V) Map[K, V]
  func (m Map[K, V]) Delete(k K) Map[K, V]
  func (m Map[K, V]) Len() int
  ```
- key 的哈希用 `hash/maphash.Comparable`（Go 1.24+），不用反射。
- **位置反查**（`IndexOf(k)` 必须是 O(log n)，而持久化树没有父指针）：`Seq` 的每个元素带一个 `uint64` 顺序标签，树同时按标签有序。插入时取前后两个邻居标签的中点；某段的间隙用完时，对这一小段（不是整棵树）重新等距分配标签，摊销 O(log n)。`Map` 存 key → 标签和值。`Seq` 增加：
  ```go
  func (s Seq[T]) RankOfLabel(label uint64) (int, bool) // O(log n)
  func (s Seq[T]) LabelAt(i int) uint64
  ```

- [ ] **Step 1:** 写 `TestMapMatchesBuiltinRandom`（与内置 map 对照，含历史版本不变）和 `TestRankOfLabelAfterDenseInserts`：连续在同一位置插入 100 000 次，逼出标签重排，每 1 000 次核对所有标签都能反查到正确的位置。
- [ ] **Step 2:** 运行，确认失败。
- [ ] **Step 3:** 实现。
- [ ] **Step 4:** 测试通过。基准 `BenchmarkIndexOf` 三档耗时之比 ≤ 2 倍；同位置反复插入的摊销耗时也要报告。
- [ ] **Step 5:** 提交 `pcoll: persistent hash map and label ranks`。

### Task 3: 集合源：写入、版本与变更记录

**Files:**
- Create: `ui/internal/reactive/collection.go`、`ui/internal/reactive/collection_test.go`

**Interfaces:**
- Consumes: Task 1、2；`Graph.enqueue`、`signalWakes`。
- Produces：
  ```go
  type ChangeKind uint8 // Inserted, Updated, Removed, Moved, Reset
  type Change[K comparable] struct {
      Kind     ChangeKind
      Key      K
      From, To int // 位置：Inserted 只用 To，Removed 只用 From，Moved 两个都用；Updated 两个都是当前位置；Reset 都为 -1
  }
  type Snapshot[K comparable, V any] struct{ ... } // 某个版本：Len、At、KeyAt、Get、IndexOf、Range，都是 O(log n) 或更好
  type CollectionSource[K comparable, V any] struct{ ... }
  func NewCollectionSource[K comparable, V any](items []K, vals []V) *CollectionSource[K, V]
  func (s *CollectionSource[K, V]) Insert(at int, k K, v V) // at=-1 追加；key 已存在时 panic
  func (s *CollectionSource[K, V]) Update(k K, v V)          // key 不存在时 panic
  func (s *CollectionSource[K, V]) Patch(k K, f func(V) V)   // f 在锁内运行，不得读写任何源
  func (s *CollectionSource[K, V]) Remove(k K)
  func (s *CollectionSource[K, V]) Move(k K, to int)
  func (s *CollectionSource[K, V]) Reset(keys []K, vals []V)
  func (s *CollectionSource[K, V]) Batch(f func(b *CollectionBatch[K, V])) // b 提供同名的五个方法，整批一个版本
  func (s *CollectionSource[K, V]) Latest() Snapshot[K, V]
  ```
- 每次写入（或每个 Batch）把版本号加一，并在记录里追加变更。记录以环形缓冲保存。读取方各自登记游标；所有读取方都读过的部分就回收。某个读取方落后超过 `max(4096, Len/4)` 条时，把它标记为需要 Reset。

- [ ] **Step 1:** 写失败测试：
  - `TestCollectionReplayMatchesSnapshot`：随机混合五种写入和 Batch，共 10 000 步。把变更记录逐条重放到一个参考切片上，每一步都要和 `Latest()` 一致。这一条也覆盖 Review Focus 第 3 条。
  - `TestCollectionConcurrentWriters`：8 个 goroutine 并发写（`-race`），最终快照的条数和内容等于所有写入的合成结果。
  - `TestCollectionLogCompaction`：两个读取方，一个跟上、一个停住；停住的那个落后超过阈值后被标记 Reset，日志长度有上限。
- [ ] **Step 2:** 运行，确认失败。
- [ ] **Step 3:** 实现。
- [ ] **Step 4:** `go test -race ./ui/internal/reactive/ -count=3` 通过。
- [ ] **Step 5:** 提交 `reactive: collection source with versions and change log`。

### Task 4: 窗口镜像与按 key、按位置、按条数的依赖

**Files:**
- Modify: `ui/internal/reactive/collection.go`
- Create: `ui/internal/reactive/collection_graph_test.go`

**Interfaces:**
- Consumes: Task 3；`Graph.track`、`markChanged`、`dispose`、镜像注册（仿 `sourceMirror`）。
- Produces，每个窗口图一份镜像。以下读取方法在跟踪中时登记依赖：
  ```go
  func (s *CollectionSource[K, V]) View(g *Graph) Snapshot[K, V]   // 本轮固定的版本，不登记依赖
  func (s *CollectionSource[K, V]) ReadLen(g *Graph) int            // 依赖「条数」
  func (s *CollectionSource[K, V]) ReadKey(g *Graph, k K) (V, bool) // 依赖「这个 key」
  func (s *CollectionSource[K, V]) ReadAt(g *Graph, i int) (K, V)   // 依赖「第 i 个位置是谁」以及那个 key 的值
  func (s *CollectionSource[K, V]) ReadIndexOf(g *Graph, k K) int   // 依赖「这个 key 的位置」
  func (s *CollectionSource[K, V]) NewCursor(g *Graph) *Cursor[K]   // 供 2b 算子：Next() 返回自上次以来的变更，或报告需要 Reset
  ```
- 每个依赖节点只在被读到时创建。key 节点按 key 放在 map 里；位置节点存放在一个按下标有序的小结构里（只有可见行会读，数量很少）。节点没有观察者时立即释放。
- 刷新任务在 `Drain` 时运行：把镜像固定到最新版本，遍历新变更并标脏受影响的节点。
  - Updated：只标这个 key 的节点。
  - Inserted、Removed：标条数节点；下标 ≥ 插入或删除位置的位置节点；位置会变的 key 的「位置」节点。
  - Moved：标两个位置之间的位置节点。
  - Reset：全部标脏。
- 标脏的开销与「受影响的已登记节点数」成正比，与总条数无关。

- [ ] **Step 1:** 写失败测试：
  - `TestUpdateMarksOnlyKeyReaders`
  - `TestAppendMarksOnlyLenReaders`：追加一条时，读第 0~9 个位置的观察者不被标脏。
  - `TestInsertAtFrontMarksShiftedPositions`：覆盖 Review Focus 第 2 条。
  - `TestGraphReadsPinnedVersionDuringRun`：观察者运行到一半时，另一个 goroutine 写入，本次运行内的 `ReadLen` 和 `ReadAt` 仍来自固定版本；下一轮才看到新数据（Review Focus 第 1 条）。
  - `TestReaderNodesReleasedWithObservers`：1 万个观察者各读一个 key，全部 dispose 后，镜像里的节点数为 0（Review Focus 第 4 条）。
  - `TestCursorResetAfterLag`：游标落后超过阈值后，`Next()` 报告需要 Reset（Review Focus 第 5 条）。
  - `TestTwoGraphsIndependentVersions`：两个图以不同节奏 Drain，各自读到的都是一致的版本。
- [ ] **Step 2:** 运行，确认失败。
- [ ] **Step 3:** 实现。
- [ ] **Step 4:** `-race` 连跑 3 遍通过。
- [ ] **Step 5:** 提交 `reactive: per-window collection mirrors with key, position and length dependencies`。

### Task 5: 公开 API `ui.Collection` 和 `Signal.Notify`

**Files:**
- Create: `ui/collection.go`、`ui/collection_test.go`
- Modify: `ui/signal.go`（`Notify`）、`ui/internal/reactive/source.go`（强制通知）
- Modify: `api/go/ui.txt`、`api/go/ui_mobile.txt`（`apitxt -w`）

**Interfaces:**
- Produces：
  ```go
  type Entry[K comparable, V any] struct{ Key K; Val V }
  type Collection[K comparable, V any] struct{ ... }
  func NewCollection[K comparable, V any](items ...Entry[K, V]) *Collection[K, V]
  // 写入，任何 goroutine 都能调用
  func (c *Collection[K, V]) Insert(at int, k K, v V)
  func (c *Collection[K, V]) Update(k K, v V)
  func (c *Collection[K, V]) Patch(k K, f func(old V) V)
  func (c *Collection[K, V]) Remove(k K)
  func (c *Collection[K, V]) Move(k K, to int)
  func (c *Collection[K, V]) Reset(items []Entry[K, V])
  func (c *Collection[K, V]) Batch(f func(b *Batch[K, V]))
  func (c *Collection[K, V]) Peek() []Entry[K, V] // 最新数据的拷贝，O(n)，任何 goroutine
  // 读取，UI 线程，登记依赖
  func (c *Collection[K, V]) Len(cx *Context) int
  func (c *Collection[K, V]) At(cx *Context, i int) (K, V)
  func (c *Collection[K, V]) KeyAt(cx *Context, i int) K
  func (c *Collection[K, V]) Get(cx *Context, k K) (V, bool)
  func (c *Collection[K, V]) IndexOf(cx *Context, k K) int // 不存在返回 -1
  func (c *Collection[K, V]) Range(cx *Context, from, to int, fn func(i int, k K, v V) bool)
  // 信号
  func (s *Signal[T]) Notify() // 值没换、被原地修改时调用，让读取方重跑；任何 goroutine
  ```
- `Range` 对范围内每个位置都登记依赖（等同于逐个调用 `At`）。
- 读取时检查线程（`cx.checkThread()`）；在 `UseEffect` 回调这类非构建上下文中读取，不登记依赖。

- [ ] **Step 1:** 写失败测试：
  - `TestCollectionRowScopeRerunsOnlyForItsKey`：一个 `ui.Comp` 显示 1 000 行，每行一个 `ui.Scope` 读 `At(i)`。`Update` 一个 key 后，只有那一行的作用域重跑。
  - `TestCollectionAppendFromGoroutineShowsNewRow`
  - `TestCollectionPatchIncrementsAtomically`：8 个 goroutine 各 `Patch` 1 000 次「加一」，最终值为 8 000。
  - `TestSignalNotifyRerunsReaders`：原地修改切片内容后调用 `Notify()`，读取方重跑并看到新内容。
  - `TestCollectionScopeUnmountReleasesNodes`：滚动一个 10 万条的虚拟列表（每帧换一批可见行）1 000 帧，镜像节点数始终不超过「可见行数 × 常数」。
- [ ] **Step 2:** 运行，确认失败。
- [ ] **Step 3:** 实现；`apitxt -w` 后再 `-check`。
- [ ] **Step 4:** 跑两项全量测试（发布版、开发版纯度）。
- [ ] **Step 5:** 提交 `ui: Collection and Signal.Notify`。

### Task 6: 基准、内存报告与收尾

**Files:**
- Create: `ui/collection_bench_test.go`
- Create: `/Users/admin/min/outputs/tango-signals-2a/report.md`、`bench.txt`

- [ ] **Step 1:** 写以下基准，各取 1k、10k、100k 三档：
  - `BenchmarkCollectionUpdateOne`：写入一条，到读取方作用域重跑完成。
  - `BenchmarkCollectionAppend`
  - `BenchmarkCollectionInsertFront`：可见区为 20 行。
  - `BenchmarkCollectionRemove`
  - `BenchmarkCollectionMove`
- [ ] **Step 2:** 在本机跑五对，每个操作三档耗时之比 ≤ 2 倍（隔离口径）。`InsertFront` 会让可见的 20 行全部重跑，按「与可见行数成正比、与总数无关」判定。
- [ ] **Step 3:** 写内存报告 `TestCollectionMemoryReport`（受 `TANGO_MEM_REPORT=1` 控制）：10 万条 `Collection[string, struct{A, B int}]`，强制 GC 后的 `HeapInuse`，和同样数据存成 `[]struct{K string; A, B int}` 对比；再报告 2 个、4 个窗口各自读取后的增量。按 spec §8，超过切片两倍时写明原因，停下交统筹会话。
- [ ] **Step 4:** 写中文报告：各任务提交、Review Focus 对应的测试、基准表、内存表、偏离计划之处、留给 2b 的接口说明（`Cursor` 用法）。
- [ ] **Step 5:** 提交 `ui: collection benchmarks and memory report`，工作区保持干净。
