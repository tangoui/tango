# Signals 第 2c 步：组件接入集合、删除 DataVersion Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让大数据组件直接读取 `ui.View`（集合及算子输出），按可见行只依赖各自的 key；删除 `ui/` 中全部 `DataVersion`；第 1 步留下的 5 项结构性性能债（AvatarGroup、BubbleList、Masonry、Transfer、TreeSelect 的 Large100k）在推荐写法下进入预算并从债务表删除。

**Architecture:** 新增组件内部共用的两件设施：一是「视图行源」，把 `View` 或旧的按下标回调统一成「条数 + 第 i 行的 key + 按 key 取值」，每一行在自己的作用域里只订阅自己的 key；二是「按 key 的高度索引」，用带计数的树维护前缀和，给不定高的虚拟列表用。大数据组件新增 `XxxOf` 入口接收 `View`；原有切片或按下标的入口保留，数据变化时为 O(n)。树形组件改为在内部用 2b 的 `Children` 和 `Flatten`。小数据组件保留切片参数，只删除 `DataVersion`。

**Tech Stack:** Go 1.26；2a/2b 的 `ui.Collection`、`ui.View`、`ui.Filter/Sort/Children/Flatten/TreeView`、`Signal.Notify`；现有性能夹具 `ui/perf_*_test.go`。

**Spec:** `docs/superpowers/specs/2026-12-17-signals-step2-collections-design.md` §7.4、§8。前序报告：`/Users/admin/min/outputs/tango-signals-2b/report.md`（「偏离计划与 2c 交接」一节）。

## Global Constraints

- 在 `next` 拉出的分支上工作；提交作者为 `tango <903300326@qq.com>`，不加任何 AI 署名；不推送、不合并、不用裸 `git stash`。
- 每个提交须通过：`gofmt -l` 为空、`go build ./...`、`go vet ./ui/... ./uihost/...`、`GOOS=windows go vet ./ui/...`、`GOOS=linux go vet ./ui/...`、`go run ./internal/cmd/apitxt -check`（先 `-w`）、`cd cmd/tan && GOWORK=off go build -mod=readonly ./...`。
- 每个任务结束跑三项全量：`go test ./ui/... -count=1 -timeout 60m`、`go test -tags tango_dev ./ui/... -count=1 -timeout 60m`（纯度报告须为空）、`go test ./examples/ui-gallery/... -count=1 -timeout 30m`。高负载下只有计时断言失败、且隔离复跑三次都通过的，记为环境噪声。
- 删除 `DataVersion`、`AppendFrom` 属于已批准的 v1.0 不兼容改动；被删的符号如果在 `api/stable/ui.txt` 里，要同步移除。新增的 `XxxOf` 入口保持实验级。
- 性能门槛：`ui/perf_*` 的现有预算全部继续通过；gallery 全页与 `next` 当前提交做配对对照，帧耗时变慢不超过 3%。三端对照放在 2d。
- 内存：大数据组件改用集合后，按「尽可能极致」逐项报告每条额外字节。

## 已定的规则（主会话的决定）

- **命名**：接收视图的入口一律叫 `XxxOf`，比如 `BubbleListOf`、`TreeOf`。泛型参数只放在构造函数上，返回的 `*XxxW` 不带泛型（内部用接口适配）。
- **哪些组件加 `XxxOf`**（spec §7.4）：Table、List、Listy、BubbleList、Masonry、AvatarGroup（`ItemsOf`）、VirtualSelect、Transfer、Tree、VirtualTree、TreeSelect。树形组件的 `XxxOf` 接收 `TreeView[string, 节点类型]` 和展开集合 `*Collection[string, struct{}]`，节点类型复用现有的 `TreeNode`、`TreeSelectNode`，其中 `Children` 字段被忽略。
- **小数据组件**（Select、MultiSelect、AutoComplete、Mentions、Command、Cascader、CascaderPanel、JSONView 的列表部分）：切片参数不变，只删除 `DataVersion`。它们只在所在作用域重跑时才扫描切片；数据放在信号里时，作用域只在数据变化时重跑，满足 spec §7.4 的要求，不另加入口。
- **`Image`、`JSONView`**：新增 `ImageOf(c, img *Signal[image.Image])`、`JSONViewOf(c, v *Signal[any])`。以信号版本作为内容版本：原地修改像素或值树后调用 `Notify()`。
- **性能夹具**：`LargeVersioned` 场景改名为 `LargeCollection`，内容改为用 `XxxOf` 加集合。按 spec §8，5 项债务组件（AvatarGroup、BubbleList、Masonry、Transfer、TreeSelect）的 `Large100k` 场景改为推荐写法（`XxxOf` 加集合），必须进入预算，并从 `perfTimeDebt` 删除对应条目。裸写法变化时为 O(n)，这一点写进组件文档注释，不再单独设场景。

## Review Focus

1. **流式更新最后一条消息、并且高度变了**：BubbleList 只重跑这一行，高度索引更新为 O(log n)，贴底跟随照常生效。
2. **在虚拟列表的可见区之前插入一条**：滚动位置按 key 锚定，画面不跳。
3. **树里展开一个节点，同时它的一个子节点被删除**：可见行等于按最终数据拍平的结果。
4. **Transfer 在 10 万条中勾选或移动一条**：只重跑相关的行和计数，不扫描全部 key。
5. **同一个集合同时被两个组件显示**（比如 Table 和统计卡片）：改一条时两边都只更新那一条。

---

### Task 1: 视图行源、高度索引与夹具改名

**Files:**
- Create: `ui/view_rows.go`、`ui/view_rows_test.go`、`ui/height_index.go`、`ui/height_index_test.go`
- Modify: `ui/perf_harness_test.go`、`ui/perf_bench_test.go`、`ui/perf_check_test.go`（`LargeVersioned` → `LargeCollection`）

**Interfaces:**
- Produces（内部）：
  ```go
  type rowSource interface {
      len(c *Context) int
      keyAt(c *Context, i int) any  // 稳定 key
      build(c *Context, i int)      // 在该行自己的作用域里构建；视图来源时只订阅该 key
  }
  func viewRows[K comparable, V any](v View[K, V], item func(k K, val V)) rowSource
  func indexRows(n int, key func(i int) string, item func(i int)) rowSource // 旧入口
  type heightIndex struct{ ... } // 按 key 记录高度，带计数的树维护前缀和
  func (h *heightIndex) set(key any, at int, height float32)
  func (h *heightIndex) offsetOf(i int) float32 // O(log n)
  func (h *heightIndex) indexAt(y float32) int  // O(log n)
  func (h *heightIndex) insert(at int, key any, est float32)
  func (h *heightIndex) remove(at int)
  ```
- 行作用域：`viewRows` 的每一行包在以 key 为身份的 `ui.Scope` 里，只调用 `View.Get(c, k)`。

- [ ] **Step 1:** 写失败测试：
  - `TestViewRowsRerunOnlyChangedKey`
  - `TestHeightIndexMatchesPrefixSumRandom`：随机 set、insert、remove，与切片前缀和逐项对照。
  - `TestHeightIndexScalesLog`：基准，三档耗时之比 ≤ 2 倍。
- [ ] **Step 2–4:** 确认失败 → 实现 → 通过，同时完成夹具改名，现有场景照常通过。
- [ ] **Step 5:** 提交 `ui: view row source, keyed height index, LargeCollection scenes`。

### Task 2: 列表类组件：BubbleList、Listy、Masonry、List、Table

**Files:**
- Modify: `ui/chat_bubble_list.go`、`ui/fill_listy.go`、`ui/fill_masonry.go`、`ui/data_list.go`、`ui/table.go`，以及对应测试与 `ui/perf_fx_*_test.go`
- Create: 各组件的 `*_of_test.go`

**Interfaces:**
- Produces：
  ```go
  func BubbleListOf[K comparable, V any](c *Context, v View[K, V], item func(k K, val V), opts ...layout.Option) *BubbleListW
  func ListyOf[K comparable, V any](c *Context, v View[K, V], item func(k K, val V)) *ListyW
  func MasonryOf[K comparable, V any](c *Context, v View[K, V], render func(k K, val V)) *MasonryW
  func ListOf[K comparable, V any](c *Context, v View[K, V], item func(k K, val V)) *ListW
  func TableOf[K comparable, V any](c *Context, cols []TableColumn, v View[K, V]) *TableW // 单元格回调通过新方法取 (k, val)
  ```
  `TableW` 新增 `CellOf(func(col int, k any, val any))` 一类的取值方式由构建者定，前提是不破坏现有 `Table` 入口。
- 删除 `BubbleListW.DataVersion`、`AppendFrom`，以及 `ListyW`、`MasonryW` 的 `DataVersion`。
- BubbleList 和 Listy 改用 `heightIndex`。Masonry 保持「放进最短的一列」（spec §7.4）：
  - 第 i 项高度变化时，第 i 项之后重新分列，开销 O(n−i)；
  - 追加一项是 O(1)；
  - 数据不变时的滚动不调用 `ItemHeight`。

- [ ] **Step 1:** 写失败测试：
  - `TestBubbleListOfStreamingLastItem`（Review Focus 第 1 条）
  - `TestListyOfInsertBeforeViewportKeepsAnchor`（Review Focus 第 2 条）
  - `TestMasonryOfScrollDoesNotCallItemHeight`
  - `TestTableOfUpdateRerunsOnlyRow`
  - `TestSameCollectionInTwoWidgets`（Review Focus 第 5 条）
  - 性能夹具：BubbleList 和 Masonry 的 `LargeCollection100k` 进入预算。
- [ ] **Step 2–4:** 确认失败 → 实现 → 通过三项全量。
- [ ] **Step 5:** 提交 `ui: list widgets read collection views`。

### Task 3: 树形组件：Tree、VirtualTree、TreeSelect

**Files:**
- Modify: `ui/data_tree.go`、`ui/data_tree_cache.go`、`ui/fill_virtual_tree.go`、`ui/entry_treeselect.go`、`ui/data_treeselect_cache.go`，以及对应测试与夹具

**Interfaces:**
- Produces：
  ```go
  func TreeOf(c *Context, t TreeView[string, TreeNode], expanded *Collection[string, struct{}]) *TreeW
  func VirtualTreeOf(c *Context, t TreeView[string, TreeNode], expanded *Collection[string, struct{}]) *VirtualTreeW
  func TreeSelectOf(c *Context, val *Signal[string], t TreeView[string, TreeSelectNode], expanded *Collection[string, struct{}]) *TreeSelectW
  ```
  `expanded` 为 nil 时由组件自己持有一份展开集合。组件内部用 `Flatten` 得到可见行。原来嵌套切片的入口在内部转成扁平集合，只在切片内容变化时转换（数据放在信号里时）；裸切片每次构建都转换，O(n)。
- 删除这三个组件的 `DataVersion`。选中项的标签直接用 `Get(value)` 取，不再遍历整棵树。

- [ ] **Step 1:** 写失败测试：
  - `TestTreeOfExpandWhileChildRemoved`（Review Focus 第 3 条）
  - `TestTreeSelectOfLabelWithoutWalk`：10 万个节点时，取选中标签的开销与总数无关。
  - `TestVirtualTreeOfExpandCost`
  - 性能夹具：TreeSelect 的 `LargeCollection100k` 进入预算。
- [ ] **Step 2–4:** 确认失败 → 实现 → 通过三项全量。
- [ ] **Step 5:** 提交 `ui: tree widgets read flattened tree views`。

### Task 4: Transfer、VirtualSelect、AvatarGroup

**Files:**
- Modify: `ui/entry_transfer.go`、`ui/data_transfer_cache.go`、`ui/p2b_transfer.go`、`ui/fill_virtual_select.go`、`ui/data_badge.go`，以及对应测试与夹具

**Interfaces:**
- Produces：
  ```go
  func TransferOf(c *Context, items View[string, TransferItem], target *Collection[string, struct{}]) *TransferW
  func VirtualSelectOf(c *Context, val *Signal[string], opts View[string, Option]) *VirtualSelectW
  func (w *AvatarGroupW) ItemsOf(v View[string, AvatarItem]) *AvatarGroupW // AvatarItem 为现有 Items 入口所用的元素类型；类型名不同时按实际名称
  ```
- Transfer 的目标集合改用 `*Collection[string, struct{}]`，左右两栏分别是 `Filter(items, 在/不在目标集合中)`。勾选状态按 key 存储，计数用 `Count`。删除 `DataVersion`。
- `AvatarGroup` 的 `ItemsOf` 只构建显示出来的头像，折叠数用 `Len`。

- [ ] **Step 1:** 写失败测试：
  - `TestTransferOfMoveOneOf100k`（Review Focus 第 4 条）
  - `TestVirtualSelectOfFilterIncremental`
  - `TestAvatarGroupItemsOfBuildsOnlyShown`
  - 性能夹具：Transfer 和 AvatarGroup 的 `LargeCollection100k` 进入预算。
- [ ] **Step 2–4:** 确认失败 → 实现 → 通过三项全量。
- [ ] **Step 5:** 提交 `ui: transfer, virtual select and avatar group read collection views`。

### Task 5: 小数据组件、Image、JSONView，删净 DataVersion

**Files:**
- Modify: `ui/p2b_select.go`、`ui/entry_multiselect.go`、`ui/entry_autocomplete.go`、`ui/entry_mentions.go`、`ui/shad_command.go`、`ui/entry_cascader.go`、`ui/entry_cascader_panel.go`、`ui/jsonview.go`、`ui/data_image.go`、`ui/fill_util.go`，以及调用这些 API 的测试、`examples/`、`site/tools/playground`
- Modify: `site/components/*.md`、`site/guide/ui.md` 中提到 `DataVersion` 的段落，改为介绍 `XxxOf` 加集合，或者「数据放进信号」（最小改动，完整文档留到第 5 步）
- Modify: `ui/perf_debt_test.go`
- Create: `ui/migration_gate_test.go` 中新增 `TestNoDataVersion`

**Interfaces:**
- Produces: `ImageOf`、`JSONViewOf`（见「已定的规则」）。
- `TestNoDataVersion`：AST 扫描 `ui/`、`examples/`、`site/tools/`，不得出现 `DataVersion` 和 `AppendFrom` 的声明或调用。
- `perfTimeDebt` 中的 5 条删除（场景已在 Task 2–4 改为推荐写法并进入预算）；各组件旧入口的文档注释写明「数据变化时为 O(n)，大数据用 `XxxOf`」。

- [ ] **Step 1:** 写失败测试：`TestNoDataVersion`、`TestImageOfNotifyRedraws`、`TestJSONViewOfNotifyRebuilds`。
- [ ] **Step 2–4:** 确认失败 → 实现、删除、迁移调用方 → 通过三项全量。
- [ ] **Step 5:** 提交 `ui: remove DataVersion`。

### Task 6: 对照、内存报告与收尾

**Files:**
- Create: `/Users/admin/min/outputs/tango-signals-2c/report.md`、`bench.txt`

- [ ] **Step 1:** 跑现有性能门槛测试（入口见 `ui/perf_check_test.go`、`ui/perf_debt_test.go`），所有组件的 Mount、Interact、Large、LargeCollection 场景都进入预算，`perfTimeDebt` 里没有剩下计为超预算的条目。
- [ ] **Step 2:** 在低负载下，对 gallery 全页 Unchanged 和 Interact，与 `next` 的起点提交做五对配对，帧耗时变慢不超过 3%。
- [ ] **Step 3:** 内存：10 万条下，BubbleList、Table、Tree（全部展开和 1% 展开）、Transfer 用 `XxxOf` 加集合，和用旧切片入口相比，每条额外字节分别是多少。
- [ ] **Step 4:** 写中文报告：各任务提交、Review Focus 对应的测试、新增入口清单、性能债前后对比、配对表、内存表、偏离计划之处、留给 2d 的三端验收要点。
- [ ] **Step 5:** 提交 `ui: step 2c report fixtures`（如有夹具改动），工作区保持干净。
