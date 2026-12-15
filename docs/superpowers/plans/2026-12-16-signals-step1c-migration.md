# Signals 第 1 步 · 1c：全部组件机械迁移到新写法 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让 `ui/` 全部组件、Pro、编辑器、终端，以及仓库里所有调用方（ui-gallery、示例、测试）改用信号写法：组件绑定的状态改为 `*ui.Signal[T]`，删除 `c.invalid` 写法、`c.Invalidate()`、`c.Invalidator()` 与公开 `ui.State`，组件里直接读交互字段的地方改为会登记依赖的访问器。完成后，组件在 `ui.Comp`/`ui.Scope` 里交互时不再触发整树重建。

**Architecture:** 规则先行、分族推进。先补三样内部设施：标脏当前作用域的 `c.touch()`；后台安全的 `c.wakeScope()`；会登记读取的交互访问器。然后按组件族把「值绑定」改为信号，调用方随同一提交改完，保证每个提交都能编译、全量测试通过。「模型对象」（DockLayout、编辑器、终端等）保留指针，改为在变化时唤醒所属作用域。最后删除旧机制，用 grep 门槛确认没有残留。

**Tech Stack:** Go 1.27；`ui` 包（1b 已有 `Signal`、`UseSignal`、`Comp`、`Scope`、作用域读取登记 `inputReads`）。

**Spec:** `docs/superpowers/specs/2026-12-15-signals-core-design.md`（§3 第 1 步机械迁移、§6.2、§6.4.2）；1b 计划 `docs/superpowers/plans/2026-12-15-signals-step1b-runner.md`；1b 报告 `/Users/admin/min/outputs/tango-signals-1b/report.md`。

## 本计划相对设计文档的取舍（主会话决定，交付时请用户过目）

1. **内置组件的内部状态不改成 `UseSignal`，改为「按节点 ID 取的内部状态 + 写后标脏所属作用域」。** spec §6.4.2 写的是「统一迁到作用域局部信号（`UseSignal` 语义）」。但 `UseSignal` 按调用次序认身份，而内置组件经常在条件分支、循环里被调用，按次序认身份会错位。内部状态只被拥有它的组件读，而这个组件就在所属作用域里，「写后 `c.touch()`」与信号通知效果相同。开发版纯度检查照样能发现漏标脏。公开的 `ui.State` 照计划删除；应用代码改用 `UseSignal` 或 `ui.Scope` 加 key。
2. **`DataVersion` 系列推迟到第 2 步删除。** spec §6.2 要求第 1 步删除。但删除后大数据组件需要一个过渡 API，比如「整份数据放进信号」，而第 2 步的增量集合又会再改一次。推迟可以让应用只经历一次 API 变化。1c 不动 `DataVersion`（74 处）。
3. **`ui.Key` 保留为「只定身份、不建作用域」。** spec §6.4 写的是 `ui.Scope` 取代或扩展 `ui.Key`。`ui.Scope` 每次调用都建一个观察者，把 116 处 `Key`（多在长列表行里）全换成 `Scope`，会给 1 万行的列表带来 1 万个观察者。1c 两者并存，第 5 步按组件决定哪里需要独立重跑。
4. **模型对象保留指针。** 指的是 DockLayout、`ui.Graph`、LogBuffer、`editor.State`、`terminal.Terminal`、`video.Player`，以及 `*FormW`、`*icon.Icon`、`*Box`、`*theme.Theme`、`*Locale`、`*http.Client`、`*keymap.Keymap` 这类配置或对象引用。前一组是带方法、在内部原地修改的模型，改为在变化时唤醒所属作用域（Task 6）；后一组本来就不是状态绑定，不改。
5. **`cmd/tan` 的项目模板（`cmd/tan/templates/*`）不在 1c 改。** 它们按已发布版本独立编译（`GOWORK=off`），和文档、技能一起放到第 5 步。

## 迁移规则（所有任务通用）

- **值绑定改信号。** 组件参数或链式方法参数是「值状态的指针」时（`*string`、`*bool`、`*int`、`*float64`、`*float32`、`*time.Time`、`*[2]time.Time`、`*[]T`、`*[][]string`、`*map[...]`、`*theme.Color`、`*theme.Gradient`、`*SortState`、`*TableColumnState`、`*ProValues`、`*ProSettings`、`*LogLevel`、泛型 `*T`），类型改为 `*Signal[同类型]`，参数名不变。
- **组件内读用 `Get(c)`，写用 `Set`/`Update`。** 组件内部读绑定值一律用 `v.Get(c)`，让所属作用域依赖它；写一律用 `v.Set(x)` 或 `v.Update(f)`。写之后若同一轮还要用新值，用局部变量或 `v.Peek()`，不要依赖 `Get(c)` 立即看到新值（快照语义）。
- **禁止原地修改。** 切片、map、数组从 `Get`/`Peek` 取出后，绝不能原地修改再写回。一律先复制，比如 `slices.Clone`、`maps.Clone`，修改后 `Set`。原地修改会改掉别处持有的旧快照，测试 `TestSliceBindingCopyOnWrite` 会守住这条。
- **可选绑定。** 原来允许传 nil 指针表示「不受控」的地方，现在传 nil 信号，组件内部退回按节点 ID 的内部状态，语义与现在一致。
- **调用方的改法。**
  - `v := ""; ui.Input(c, &v)` 改为 `v := ui.UseSignal(c, "")` 再 `ui.Input(c, v)`。
  - 测试里不在组件函数中创建的，用 `ui.NewSignal(...)`。
  - 断言 `v == "x"` 改为 `v.Peek() == "x"`。
  - 应用结构体字段 `&form.Name`：把字段改成 `*ui.Signal[string]`，或在页面里为它建信号，两种都行。不新增「字段镜头」API，它属于第 5 步的设计。
- **`c.invalid = true`、`c.Invalidate()` 改为 `c.touch()`。** 只有当被修改的状态全部属于当前组件的内部状态时才这样改。被修改的若是绑定值，已经由 `Set` 通知，删掉这一行即可。
- **`c.Invalidator()` 改为 `c.wakeScope()`。**
- **`ui.State[T](c, id, init)`。** 组件内部改为未导出的 `state[T](c, id, init)`（1b 已按作用域归属与回收）；ui 外的调用方改为 `UseSignal`。
- **交互字段只能经访问器读。** `c.focus`、`c.hot`、`c.active`、`c.pointer`、`c.focusVisible` 在构建期间的读取改为访问器（Task 1）。写入以及 `processEvents`、`afterFrame`、绘制里的读取不改。
- **每个任务的门槛。**
  - `go build ./...` 通过；
  - `go test ./ui/... -count=1 -timeout 60m` 通过；
  - `go test -tags tango_dev ./ui/... -count=1 -timeout 60m` 通过，且纯度检查没有新报告。若有报告，修掉；确属检查局限的，写进报告；
  - `go vet ./ui/...` 通过；
  - API 金样 `go run ./internal/cmd/apitxt -w` 后 `-check` 通过。
  - 本机负载高时，只与计时阈值有关的失败按 1b 的「环境噪声」规则处理。

## Global Constraints

- 每个提交整仓可编译、上面的门槛全过（spec §3：`next` 时刻保持可用）。
- 公开 API 不暴露 `ui/internal/reactive` 类型；不新增 spec 与本计划以外的公开 API（`touch`、`wakeScope`、`state`、各访问器都不导出）。
- 不改 `DataVersion` 系列、`ui.Key` 语义、`cmd/tan/templates`、文档站与技能（见上方取舍）。
- 组件行为、视觉、无障碍树与 v0.8.4 一致；现有黄金图、对齐、令牌测试不得改期望值，除非变化正是迁移本身，比如断言里的 `v` 改成 `v.Peek()`。
- 提交作者 `tango <903300326@qq.com>`，不加 Claude 署名；只借思路不照搬；不推送。

## Review Focus

1. **切片绑定被原地修改**：CheckboxGroup、MultiSelect、Table 选择等写回时若原地修改，会把旧快照一起改掉，依赖旧值比较的逻辑随之失效。→ Task 3 `TestSliceBindingCopyOnWrite`。
2. **同一信号绑在两个作用域的组件上**：在 A 里拨动 Switch，B 里显示同一值的文字要在同一帧更新，且不触发整树重建。→ Task 3 `TestSharedBindingAcrossScopes`。
3. **`Changed()` 之后立刻读绑定值**：`Get(c)` 读到旧值，`Peek()` 读到新值，组件和示例要用对。→ Task 3 `TestChangedThenPeekSeesNewValue`。
4. **输入框聚焦编辑时，外部（后台 goroutine）改了绑定值**：显示要换成新值，焦点保持，不崩溃，也不回写旧值。→ Task 3 `TestExternalSetWhileEditing`。
5. **模型对象在后台变化**（日志追加、终端输出、播放器出新帧、Dock 被代码改布局）：没有其他事件也要显示出来，而且只重跑拥有该视图的作用域。→ Task 6 各模型测试。

---

## File Structure

| 文件 | 职责 |
|---|---|
| `ui/scope_touch.go`（新） | `c.touch()`、`c.wakeScope()` |
| `ui/scope_input.go`（1b） | 交互访问器与读取登记；焦点、悬停、按下、指针位置变化时标脏读者 |
| `ui/context.go` | `State` 改为未导出的 `state`；删除 `Invalidate`/`Invalidator`/`invalid` |
| `ui/*.go`（组件） | 按迁移规则改，分族进行（Task 3–5） |
| `ui/dock*.go`、`ui/logview*.go`、`ui/graph*.go`、`ui/editor/`、`ui/terminal/`、`ui/video*.go` | 模型变化时唤醒（Task 6） |
| `ui/*_test.go`、`ui-gallery/`、`examples/`、`cmd/*` 中引用 ui 的程序 | 调用方同步改 |
| `ui/migration_gate_test.go`（新） | 残留检查（Task 7） |

---

### Task 1: 内部设施：`touch`、`wakeScope`、交互访问器

**Files:**
- Create: `ui/scope_touch.go`
- Modify: `ui/scope_input.go`、`ui/context.go`、`ui/runner.go`（焦点、悬停、按下、指针变化时标脏读者）
- Test: `ui/scope_touch_test.go`

**Interfaces:**
- Consumes: 1b 的 `rscope`、`c.rs`、`inputReads`、`c.readers`、`Observer.MarkDirty`、`Graph.Post`。
- Produces（均不导出）：
  - `func (c *Context) touch()`：把当前作用域标脏，下一轮重跑；不在构建中调用时（如 `Post` 的任务里）标脏根作用域。
  - `func (c *Context) wakeScope() func()`：返回可在任意 goroutine 调用的函数，调用时经图收件箱把当时的所属作用域标脏并唤醒窗口；作用域已卸载或窗口已关闭时什么都不做。
  - 访问器（构建中调用时为当前作用域置读取位）：
    - `func (c *Context) focusID() ID`（`readFocus`）
    - `func (c *Context) hotID() ID`（`readHot`）
    - `func (c *Context) activeID() ID`（`readActive`）
    - `func (c *Context) pointerPos() geom.Point`（沿用 `readPointerPos`）
    - `func (c *Context) isFocusVisible() bool`（`readFocus`）
  - 新读取位：`readFocus`、`readHot`、`readActive`。对应的值变化时，标脏这些位的全部读者（在 1b 已有的「新旧所属作用域」规则之外追加）。

- [ ] **Step 1: 写失败测试**

```go
func TestTouchDirtiesOnlyCurrentScope(t *testing.T) {
	p := NewSignal(0)
	var ra, rb int
	d := NewDriver(func(c *Context) {
		Scope(c, "a", func() { ra++; if p.Get(c) == 1 && ra == 2 { c.touch() } })
		Scope(c, "b", func() { rb++ })
	}, DriverOptions{})
	d.Frame()
	p.Set(1); d.Frame() // a 因 p 重跑（第 2 次）并 touch，下一轮再跑（第 3 次）
	if ra != 3 || rb != 1 { t.Fatalf("a=%d b=%d, touch must rerun only a in the next round", ra, rb) }
}

func TestWakeScopeFromGoroutine(t *testing.T) {
	var wake func()
	var ra, rb int
	d := NewDriver(func(c *Context) {
		Scope(c, "a", func() { ra++; if wake == nil { wake = c.wakeScope() } })
		Scope(c, "b", func() { rb++ })
	}, DriverOptions{})
	d.Frame()
	done := make(chan struct{}); go func() { wake(); close(done) }(); <-done
	if !d.NeedsFrame() { t.Fatal("wake must request a frame") }
	d.Frame()
	if ra != 2 || rb != 1 { t.Fatalf("a=%d b=%d", ra, rb) }
}

func TestFocusReaderInOtherScopeReruns(t *testing.T) {
	var anyFocused bool
	var rb int
	d := NewDriver(func(c *Context) {
		Scope(c, "fields", func() { Input(c, new(string)).Placeholder("f") }) // Task 3 改为信号
		Scope(c, "status", func() { rb++; anyFocused = c.focusID() != 0 })
	}, DriverOptions{})
	d.Frame()
	r, _ := d.Find("f"); d.Click(r.Center())
	if !anyFocused || rb < 2 { t.Fatalf("focus reader not rerun: focused=%v runs=%d", anyFocused, rb) }
}

func TestWakeScopeAfterUnmountIsNoop(t *testing.T) {
	show := NewSignal(true)
	var wake func()
	d := NewDriver(func(c *Context) { if show.Get(c) { Scope(c, "a", func() { wake = c.wakeScope() }) } }, DriverOptions{})
	d.Frame()
	show.Set(false); d.Frame()
	wake() // 不得 panic、不得请求帧
	if d.NeedsFrame() { t.Fatal("wake of unmounted scope requested a frame") }
}
```

（第三个测试在 Task 3 改完 `Input` 后改成传信号；本任务先用 `new(string)`。）

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/ -run 'TestTouch|TestWakeScope|TestFocusReader' -count=1`
Expected: FAIL（`c.touch undefined`）

- [ ] **Step 3: 实现**

- [ ] **Step 4: 运行确认通过 + 门槛**

Run: 迁移规则里的「每个任务的门槛」
Expected: 全部通过

- [ ] **Step 5: 提交**

```bash
git add ui && git -c user.name=tango -c user.email=903300326@qq.com commit -m "ui: scope touch, background scope wake and tracked interaction accessors"
```

---

### Task 2: 交互字段读取改为访问器（约 420 处）

**Files:**
- Modify: `ui/` 下构建期间读 `c.focus`（≈191）、`c.hot`（≈27）、`c.active`（≈50）、`c.pointer`（≈134）、`c.focusVisible`（≈19）的组件文件
- Test: 无新增单元测试；依赖全量和开发版纯度检查，并新增 `TestInteractionReadsGoThroughAccessors`（见 Step 1）

**Interfaces:**
- Consumes: Task 1 的访问器。

- [ ] **Step 1: 写残留检查测试**

`ui/migration_gate_test.go` 里的 `TestInteractionReadsGoThroughAccessors`：用 `go/parser` 扫 `ui` 包的非测试文件。在「组件构建代码」里读到 `c.focus`、`c.hot`、`c.active`、`c.pointer`、`c.focusVisible` 这几个选择子，且不是赋值左侧的，就报文件和行号。
- 豁免名单写死在测试里：`runner.go`、`focus.go`、`hover.go`（底层实现）、`scope_input.go`、`damage.go`、`a11y_tree.go`、`afterFrame`/`processEvents`/`paint*` 函数体内的读取。
- 豁免判断以函数为单位：函数名列表加文件列表。

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/ -run TestInteractionReadsGoThroughAccessors -count=1`
Expected: FAIL，列出约 420 处

- [ ] **Step 3: 逐文件替换**

只替换读取，写入保持不变。可以先用 `gofmt -r 'c.focus -> c.focusID()'` 一类规则批量替换，再把编译报错的写入处（赋值左侧）手工改回。豁免函数里的读取要还原。

- [ ] **Step 4: 运行确认通过 + 门槛**

Run: `go test ./ui/ -run TestInteractionReadsGoThroughAccessors -count=1`，然后跑迁移规则里的全部门槛
Expected: 全部通过；开发版纯度检查无新报告

- [ ] **Step 5: 提交**

```bash
git add ui && git -c user.name=tango -c user.email=903300326@qq.com commit -m "ui: read interaction state through tracked accessors"
```

---

### Task 3: 值绑定改信号 · 数据录入族

**范围（公开函数与链式方法）：**
- 输入：Input、TextArea、Search、SearchBar、OTP、AutoComplete、Mentions、MarkdownEditor、HotkeyInput、Sender（含 `SenderW.Attachments`）、InputTag、InputNumber（含 `.Empty`、`.StringMode`）、Field。
- 选择：Select、VirtualSelect（含 `.Multiple`）、MultiSelect、TreeSelect（含 `.Multiple`、`.ExpandedKeys`）、Cascader、CascaderPanel（含 `.Multiple`）、Segmented、RadioGroup、CheckboxGroup、CheckAll、CheckableTagGroup、ToggleGroup、Switch、SwitchValue。
- 数值：Rate、Slider（含 `.Range`）、Stepper。
- 日期时间：Calendar（含 `.Mode`）、DatePicker、DatePickerPanel（含 `.Range`）、DatePickerView、DateTimePicker、MultiDatePicker、RangePicker、TimeRangePicker、TimePanel、TimePicker、TimeSelect、`PickerW.Date`。
- 颜色：ColorPicker、ColorPickerGradient、ColorPickerPanel、ColorPickerPanelGradient。
- 上传：Upload。
- 其他：`CheckCardGroupW.Value`、`CheckCardGroupW.Values`、`FormItemW.Rules`、`CommandW.Search`、`CommandW.Value`。

**Files:**
- Modify: 上述组件的源文件；所有调用方（`ui` 测试、ui-gallery、示例程序）
- Test: `ui/binding_test.go`（新）

**Interfaces:**
- Consumes: 1b 的 `Signal[T]`、`UseSignal`；Task 1。
- Produces: 上述 API 的参数类型按迁移规则改为 `*Signal[T]`。

- [ ] **Step 1: 写失败测试**

```go
func TestSliceBindingCopyOnWrite(t *testing.T) {
	sel := NewSignal([]string{"a"})
	before := sel.Peek()
	d := NewDriver(func(c *Context) { CheckboxGroup(c, sel, []Option{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}}) }, DriverOptions{})
	d.Frame()
	d.ClickLabel("B")
	if !slices.Equal(before, []string{"a"}) { t.Fatalf("old snapshot mutated in place: %v", before) }
	if !slices.Equal(sel.Peek(), []string{"a", "b"}) { t.Fatalf("got %v", sel.Peek()) }
}

func TestSharedBindingAcrossScopes(t *testing.T) {
	on := NewSignal(false)
	var root, rb int
	d := NewDriver(func(c *Context) {
		root++
		Scope(c, "a", func() { Switch(c, on) })
		Scope(c, "b", func() { rb++; Text(c, fmt.Sprintf("on=%v", on.Get(c))) })
	}, DriverOptions{})
	d.Frame()
	r := switchRect(d) // 测试辅助：按无障碍角色 Switch 找到开关的矩形
	d.Click(r.Center())
	if _, ok := d.FindText("on=true"); !ok { t.Fatal("b did not update in the click frame") }
	if root != 1 { t.Fatalf("root reran %d", root-1) }
}

func TestChangedThenPeekSeesNewValue(t *testing.T) {
	q := NewSignal("")
	var gotPeek, gotGet string
	d := NewDriver(func(c *Context) {
		if Input(c, q).Placeholder("q").Changed() { gotPeek, gotGet = q.Peek(), q.Get(c) }
	}, DriverOptions{})
	d.Frame()
	r, _ := d.Find("q"); d.Click(r.Center()); d.Type("x")
	if gotPeek != "x" { t.Fatalf("Peek after Changed = %q, want x", gotPeek) }
	_ = gotGet // 记录：同一轮 Get 为旧值；该行为写进 Input 的文档注释
}

func TestExternalSetWhileEditing(t *testing.T) {
	q := NewSignal("abc")
	d := NewDriver(func(c *Context) { Input(c, q).Placeholder("q") }, DriverOptions{})
	d.Frame()
	r, _ := d.Find("q"); d.Click(r.Center())
	focused := d.Runner().c.focus
	done := make(chan struct{}); go func() { q.Set("server"); close(done) }(); <-done
	d.Frame()
	if _, ok := d.FindText("server"); !ok { t.Fatal("external value not shown") }
	if d.Runner().c.focus != focused { t.Fatal("focus lost") }
	if q.Peek() != "server" { t.Fatalf("widget wrote back %q", q.Peek()) }
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/ -run 'TestSliceBinding|TestSharedBinding|TestChangedThenPeek|TestExternalSet' -count=1`
Expected: 编译失败（`CheckboxGroup` 仍接 `*[]string`）

- [ ] **Step 3: 按迁移规则改组件与全部调用方**

改完运行 `go build ./... && go vet ./ui/...`，直到编译通过。

- [ ] **Step 4: 运行确认通过 + 门槛**

Expected: 全部通过

- [ ] **Step 5: 提交**

```bash
git add -A ui ui-gallery examples cmd api && git -c user.name=tango -c user.email=903300326@qq.com commit -m "ui: data-entry widgets bind signals"
```

---

### Task 4: 值绑定改信号 · 反馈、导航、展示族

**范围：**
- 开关类 `*bool`：Modal（含 `.Fullscreen`）、ModalForm、Dialog、Drawer（含 `.BindSize` 的 `*float32`）、DrawerForm、ActionSheet、Picker、Popup、Toast、Tour（含 `current *int`）、InfiniteList、PullToRefresh。
- 链式 `.Open`：Dropdown、Popover、Tooltip、FloatButtonGroup、NotificationCenter、SettingDrawer、SchemaForm、TableDropdown。
- 折叠：`ProCardW.Collapsed`、`ProFormGroupW.Collapsed`、`CellW.Switch`。
- 滚动视图：`ScrollViewW.Failed`、`ScrollViewW.Infinite`、`ScrollViewW.Pull`。
- 选中项：Tabs、Collapse、Pagination（含 `.SizeChanger`）、Swiper、`CarouselW.Current`、`StepsW.Clickable`、`MenuW.OpenKeys`、`DropdownW.Radio`。
- 标签页 `.Tabs`：`CardW`、`ListToolBarW`（含 `.Search`）、`PageContainerW`、`ProCardW`。
- 列表与树：`ListW.Pagination`、`TreeW.Checkable`/`.Expanded`/`.Selected`、`VirtualTreeW.Checkable`/`.Expanded`/`.Current`。
- 其他：`GitGraphW.Selected`、`JSONViewW.Query`、`ApprovalW.Feedback`、NotificationCenter（`*[]NotificationItem`）、`ConfigProviderW`。`ConfigProviderW` 的 `*theme.Theme`、`*Locale` 是配置引用，按取舍 4 不改。

**Files / Interfaces:** 同 Task 3 的模式。

- [ ] **Step 1: 写失败测试**

```go
func TestModalOpenSignalClosesFromEscape(t *testing.T) {
	open := NewSignal(true)
	d := NewDriver(func(c *Context) { Modal(c, open, "T").Body(func() { Text(c, "body") }).Show() }, DriverOptions{})
	d.Settle()
	d.Key(input.KeyEscape, 0)
	if open.Peek() { t.Fatal("Escape must Set(false)") }
	if _, ok := d.FindText("body"); ok { t.Fatal("modal still painted") }
}

func TestTabsBindingDrivenFromOutside(t *testing.T) {
	key := NewSignal("a")
	d := NewDriver(func(c *Context) { Tabs(c, key, []TabItem{{Key: "a", Label: "A", Body: func() { Text(c, "pa") }}, {Key: "b", Label: "B", Body: func() { Text(c, "pb") }}}) }, DriverOptions{})
	d.Settle()
	key.Set("b"); d.Settle()
	if _, ok := d.FindText("pb"); !ok { t.Fatal("external tab switch not shown") }
}
```

（`TabItem` 的字段名以仓库现有定义为准。）

- [ ] **Step 2: 运行确认失败**（编译失败）
- [ ] **Step 3: 按迁移规则改组件与全部调用方**
- [ ] **Step 4: 门槛全过**
- [ ] **Step 5: 提交** `ui: feedback, navigation and display widgets bind signals`

---

### Task 5: 值绑定改信号 · 表格与 Pro 族

**范围：**
- Table：`.Selection`（`*[]int`）、`.SelectedKeys`、`.EditableRows`、`.ExpandedKeys`、`.TreeOpenKeys`、`.CurrentRowKey`、`.Sort`、`.MultiSort`、`.Filters`（`*map[string][]string`）、`.ColumnState`。
- Pro 表格与列表：`ProTableW.Selection`、`ProTableW.ColumnsState`、`ProListW.Selection`、`ProListW.ExpandedRowKeys`、`EditableProTableW.EditableKeys`。
- 表单取值 `*ProValues`：`LightFilterW.Values`、`ModalFormW.Values`、`ProDescriptionsW.DataSource`、`ProFormW.Values`、`QueryFilterW.Values`、`SchemaFormW.Values`、`StepsFormW.Values`。
- 设置：ProSettingsProvider、SettingDrawer（`*ProSettings`）。
- 日志视图选项：`LogViewW.Follow`/`.Wrap`/`.Query`/`.MinLevel`（`LogBuffer` 本身属 Task 6）。
- 图选择：`DiagramW.Selection`。

**Files / Interfaces:** 同 Task 3。`ProValues` 是 map：一律写时复制（`maps.Clone`）。表单字段的逐项写入改为 `Update(func(old ProValues) ProValues { n := maps.Clone(old); n[k] = v; return n })`。

- [ ] **Step 1: 写失败测试**

```go
func TestProFormValuesCopyOnWrite(t *testing.T) {
	vals := NewSignal(ProValues{"name": "a"})
	before := vals.Peek()
	d := NewDriver(func(c *Context) { /* ProForm 含一个 name 文本字段，按仓库现有 ProForm 写法 */ }, DriverOptions{})
	_ = d
	// 在字段里输入 "b" 后：
	// 断言 before["name"] == "a"（旧快照未被原地修改），vals.Peek()["name"] == "ab"
}

func TestTableSelectionSignalSharedWithToolbar(t *testing.T) {
	sel := NewSignal([]string(nil))
	var root int
	d := NewDriver(func(c *Context) {
		root++
		Scope(c, "toolbar", func() { Text(c, fmt.Sprintf("selected=%d", len(sel.Get(c)))) })
		Scope(c, "table", func() { /* Table 带 RowKey 与 .SelectedKeys(sel)，两行 */ })
	}, DriverOptions{})
	d.Frame()
	// 勾选第一行的复选框后：
	// 断言 toolbar 显示 "selected=1" 且 root == 1
}
```

（两个测试的页面体由实现者按仓库现有 ProForm / Table 用法补全，断言照注释。）

- [ ] **Step 2–5:** 同 Task 3；提交 `ui: table and Pro widgets bind signals`

---

### Task 6: 模型对象变化时唤醒所属作用域

**范围：** DockLayout（Dock）、`ui.Graph`（Diagram）、LogBuffer（LogView）、`editor.State`（`editor.View`）、`terminal.Terminal`（`terminal.View`、`ViewWithAuxKeys`）、`video.Player`（Video）。

**Files:** 各模型与视图源文件；测试 `ui/model_wake_test.go`、`ui/editor/…_test.go`、`ui/terminal/…_test.go`

**Interfaces:**
- 每个视图在构建时登记一个「变化回调」到模型上，回调为 `c.wakeScope()`。
  - `ui` 包内的模型（DockLayout、LogBuffer、Graph）用未导出字段登记。
  - `ui` 之外的包（editor、terminal、video）若模型包不能导入 `ui`，就在模型上加一个通用的导出方法 `OnChange(fn func()) (cancel func())`：可在任意 goroutine 触发；视图卸载时由作用域清理调用 `cancel`。
- 模型的公开修改方法（追加、写入、设置布局、加载、出帧……）在修改后调用已登记的回调。
- 原来这些路径上调用 `Invalidate`/`Invalidator` 的地方改为这个机制。

- [ ] **Step 1: 写失败测试**（每个模型一个，同一模式）

```go
func TestLogBufferAppendFromGoroutineRerunsOnlyViewScope(t *testing.T) {
	buf := NewLogBuffer(100) // 按现有构造函数
	var root, rb int
	d := NewDriver(func(c *Context) {
		root++
		Scope(c, "log", func() { LogView(c, buf) })
		Scope(c, "other", func() { rb++ })
	}, DriverOptions{})
	d.Frame()
	done := make(chan struct{}); go func() { buf.Append(LogInfo, "hello"); close(done) }(); <-done
	if !d.NeedsFrame() { t.Fatal("append must request a frame") }
	d.Frame()
	if _, ok := d.FindText("hello"); !ok { t.Fatal("appended line not shown") }
	if root != 1 || rb != 1 { t.Fatalf("root=%d other=%d", root, rb) }
}
```

另写 `TestDockLayoutChangedByCodeShows`、`TestDiagramGraphMutationShows`、`TestEditorSetTextFromGoroutineShows`（在 `ui/editor`）、`TestTerminalOutputFromGoroutineShows`（在 `ui/terminal`）、`TestVideoFrameWakesOnlyVideoScope`（用测试替身播放器）。断言模式相同：请求了帧、内容已显示、兄弟作用域没有重跑。

- [ ] **Step 2–5:** 同上；提交 `ui: models wake the scopes that view them`

---

### Task 7: 删除旧机制与残留门槛

**Files:**
- Modify:
  - `ui/context.go`：删除 `invalid` 字段、`Invalidate`、`Invalidator`，公开 `State` 改为未导出的 `state`；
  - `ui/runner.go`：删除「`c.invalid` 则 `markAllDirty`」；
  - 所有剩余的 `c.invalid = true`（约 463 处减去 Task 3–6 已删的）、`c.Invalidate()`、`c.Invalidator()`，以及 ui 外的 `ui.State` 调用方。
- Test: `ui/migration_gate_test.go` 追加 `TestNoLegacyInvalidation`；`ui/scope_test.go` 追加 `TestLegacyWidgetInteractionInCompNoLongerRebuildsRoot`

**Interfaces:**
- `Runner.Invalidate()` **保留**（宿主用于环境变化，语义仍是整树重建），文档注释写明「应用代码不需要调用」。
- `api/go` 中 `Context.Invalidate`、`Context.Invalidator`、`State` 消失（预期内的不兼容变化）。

- [ ] **Step 1: 写失败测试**

```go
func TestNoLegacyInvalidation(t *testing.T) {
	// go/parser 扫整个仓库（ui、ui-gallery、examples、cmd 中引用 ui 的包）的非测试 .go：
	// 不得出现对 *ui.Context 的 .Invalidate()/.Invalidator() 调用、ui.State[ 、Context 的 invalid 字段写入。
	// Runner.Invalidate 与平台宿主（platform/*、uihost、devhost）的 Invalidate 豁免（按接收者类型判断，不按名字）。
}

func TestLegacyWidgetInteractionInCompNoLongerRebuildsRoot(t *testing.T) {
	var root int
	panel := func(c *Context, _ struct{}) { Collapse(c, UseSignal(c, []string(nil)), []CollapseItem{{Key: "a", Label: "A", Body: func() { Text(c, "body") }}}) }
	d := NewDriver(func(c *Context) { root++; Comp(c, panel, struct{}{}) }, DriverOptions{})
	d.Frame()
	d.ClickLabel("A")
	if _, ok := d.FindText("body"); !ok { t.Fatal("collapse did not open") }
	if root != 1 { t.Fatalf("root reran %d times; widget interaction inside a Comp must stay local", root-1) }
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./ui/ -run 'TestNoLegacyInvalidation|TestLegacyWidgetInteraction' -count=1`
Expected: FAIL（列出残留；root 重跑）

- [ ] **Step 3: 替换与删除**（按迁移规则）
- [ ] **Step 4: 门槛全过**
- [ ] **Step 5: 提交** `ui: remove Invalidate, Invalidator, public State and the invalid flag`

---

### Task 8: 收尾：示例、整仓、性能与报告

**Files:** 仓库内其余引用 ui 的程序；报告 `/Users/admin/min/outputs/tango-signals-1c/report.md`

- [ ] **Step 1: 整仓检查**

Run:
```bash
gofmt -l $(git ls-files '*.go')
go build ./...
go test ./ui/... ./ui-gallery/... -count=1 -timeout 60m
go test -tags tango_dev ./ui/... -count=1 -timeout 60m
GOOS=windows go vet ./ui/... ./ui-gallery/... && GOOS=linux go vet ./ui/... ./ui-gallery/... && GOOS=android go vet ./ui/...
go run ./internal/cmd/apitxt -check
(cd cmd/tan && GOWORK=off go build -mod=readonly ./...)
```
Expected: 全部通过；`gofmt` 无输出

- [ ] **Step 2: 性能配对**

旧式等价页面不再存在，改为对比迁移前后的同一页面：
- 基线：`next` 上 1b 合入点 `9b1c8f8f`，用临时 worktree；
- 对象：`BenchmarkFingerprint/frame-nohints` 与 1b 的 `BenchmarkLegacyPageFrame` 页面迁移后的版本；
- 方法：AB/BA 至少 5 对，本机负载 < 6 时开测。
- 要求：每帧 P50 不慢于基线 3%，分配次数不增加。超出时定位：常见原因是 `Get(c)` 的依赖登记或 `wakeScope` 闭包分配。

另跑 `BenchmarkScopeOneOfMany`，确认隔离构建口径仍不超过 2 倍。

- [ ] **Step 3: 报告并提交**

报告内容：
- 每个任务的改动规模（文件数、处数）；
- Review Focus 各条对应的测试；
- 纯度检查报告清单（应为空，或写明原因）；
- 性能结果；
- 偏离计划之处；
- 留给 1d、第 5 步的事项：闭包作用域；悬停改到绘制阶段；字段镜头 API；文档与模板。

```bash
git add -A && git -c user.name=tango -c user.email=903300326@qq.com commit -m "ui: finish signals migration sweep"
```
