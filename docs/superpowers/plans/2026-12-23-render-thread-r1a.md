# Tango 渲染线程 R1a：macOS 默认开启每窗口 UI 线程 + Windows 每窗口 UI 线程 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**基线：** 分支从 `next` 开出。验收 A/B 用同一个二进制、只靠 `TANGO_UI_THREAD=0/1` 区分；Task 2 和 Task 8 测量前先变基到当时的 `next`（届时应已含 5g、内存、首帧、vtree 修复），报告写明测量所用提交。

**Goal:** 先在 macOS 上补做 Task 11 真实窗口验收，通过后默认开启每窗口 UI 线程。然后在 Windows 上实现 `platform.CanvasThreaded`，让构建、布局、绘制、渲染在每窗口 UI 线程上进行。主线程只负责消息泵、输入接收，以及必须留在 HWND 线程的调用。Windows 在 win-67 / win-209 验收后同样默认开启。

**Architecture:** 共享层 `uihost/threaded.go`、`snapshot.go`、`webview_threaded.go` 已经与平台无关，本计划基本不改。具体工作有四块：
- 新增一个线程开关：`TANGO_UI_THREAD` 配合按平台的默认值，替换 `uihost.go:408` 写死的 `false`。
- Windows 新增 `threadedCanvas` 适配器。帧时钟在 UI 线程上，用定时器节奏，与现在主线程的节奏一致。DXGI 等待对象留给 R1b。
- D3D11 呈现器归 UI 线程所有，前提是硬件实测允许。
- GDI 路径改为：UI 线程写暂存缓冲，主线程拷入 DIB 并 BitBlt。

IME、剪贴板、OLE 拖放、UIA、DPI 都留在主线程，经 `onMain`、`postNative`、快照处理。

**Tech Stack:** Go 1.27；AppKit/Metal/quartz；Win32、DXGI flip model、D3D11、GDI、IMM32、OLE、UIA；`internal/uithread`。

**Spec:** `docs/superpowers/specs/2026-12-23-render-thread-design.md` §11（R1a）。还用到 `2026-11-18-per-window-ui-thread-design.md` §5、§7，`2026-11-20-ui-thread-staged-rollout-design.md` 第二阶段，以及 `docs/superpowers/plans/2026-11-18-per-window-ui-thread.md` Task 11。

## Global Constraints

- 提交：`git -c user.name=tango -c user.email=903300326@qq.com commit`。不加 Co-Authored-By 或任何 AI trailer。不推送，不合并，候选交主会话核对。
- 本机（Mac）测试规则：同一时间只跑一个 Tango 系 `go test` 进程，`-p 1`，使用私有 GOCACHE。下文的 `MAC_TEST <args>` 都指：
  `G=$(mktemp -d); ~/.agent-progress/bin/agent-progress note "tango go test start: <args>"; GOCACHE=$G go test -p 1 <args>; rc=$?; rm -rf "$G"; ~/.agent-progress/bin/agent-progress note "tango go test end rc=$rc"`
- 不在用户的 Mac 上运行会抢前台的桌面窗口。真实窗口测试的去处：
  - win-67：`ssh admin@192.168.3.67`，桌面会话 2。`WIN67 <args>` = `XTEST_HOST=admin@192.168.3.67 /Users/admin/min/tools/xtest --gui -- <args>`。
  - win-209：`ssh admin@192.168.3.209`，会话 1。`WIN209 <args>` = `/Users/admin/min/tools/xtest --gui -- <args>`。
  - macOS：主会话约定的时段。开始和结束都要用 agent-progress 记一笔，并报告主会话。
- 每个提交都要过的门槛：
  - `gofmt -l ui internal/render uihost internal/platform` 输出为空。
  - `go build -p 1 ./...`
  - `go vet -p 1 ./ui/... ./uihost/... ./internal/render/...`
  - `GOOS=windows go vet -p 1 ./ui/... ./uihost/... ./internal/platform/... ./internal/render/gpu/...`
  - `GOOS=linux go vet -p 1 ./ui/... ./internal/render/gpu/...`
  - `go run ./internal/cmd/apitxt -check`
  - `cd cmd/tan && GOWORK=off go build -p 1 -mod=readonly ./...`
  - 相关定向测试，包括 `-tags tango_dev`；线程相关代码另加 `-race`（macOS race 需 `CGO_ENABLED=1`）。
- 每个 Task 结束时串行跑四项全量：
  - `./internal/render/...`
  - `./ui/...`
  - `-tags tango_dev ./ui/...`（纯度与影子报告为空）
  - `./examples/ui-gallery/...`
  
  每项都带 `-count=1`。Windows 代码的 Task 还要在 win-209 用 `xtest` 跑一遍 `./uihost/... ./internal/platform/windows/...`。
- 验收门槛沿用 Task 11，同批 AB/BA 交替、保留全部样本，不得自行放宽：
  - P99 差距 ≤ +1 ms；超过 20 ms 的帧比例差距 ≤ +0.3 个百分点；内存、CPU 差距 ≤ +5%。
  - 像素：同一帧序列下，与主线程模式（`TANGO_UI_THREAD=0`）逐字节一致。
  - `-race` 干净。
  - 关窗、拖动改尺寸、切主题、换显示器（DPI/刷新率变化）、丢设备，各 20 次无崩溃、无死锁。
- 回退开关（本计划的决定）：
  - `TANGO_UI_THREAD=0`：强制主线程模式。
  - `TANGO_UI_THREAD=1`：强制每窗口 UI 线程。只供验收 A/B 用，已实现 `CanvasThreaded` 的平台才有效。
  - 未设置或其他值：取平台默认值；其他值打一次日志。
  - 线程启动失败自动回退主线程，沿用 `stopStarting` 已有的回退与日志。
  - 文档只把它写成排障开关，不作为 API。
- 停下报告点：凡是门槛不达标，或平台规则挡路（DXGI 线程限制、OLE/IMM 线程限制），停下，把数据和原始日志「note 交主会话」，不猜、不放宽、不默认开启。

## Review Focus

1. **改尺寸模态循环（WM_ENTERSIZEMOVE…WM_EXITSIZEMOVE）**：`resizedOnMain` 每次 WM_SIZE 最多等 16.7 ms。UI 线程上的 `ResizeBuffers` 或 `Present1` 如果向 HWND 线程 SendMessage，就会互相等待；`SetMaximumFrameLatency(1)` 还会让 `Present1` 阻塞约一个 vsync，使等待频繁超时、露出旧帧。
   - 测试：`TestThreadedLiveResizeModalLoop`（Task 5）、`TestResizeBuffersWhileWindowThreadWaits`（Task 5）。
2. **IME 组字**：`SetTextInput` 经 `onMain` 投递，落后至多一帧。在 UI 线程关闭文本输入与主线程收到 WM_IME_COMPOSITION 交错时，可能重复提交、丢字、候选框错位。
   - 测试：`TestThreadedIMECompositionOrder`（Task 7）。
3. **DPI 变化（WM_DPICHANGED / WM_DPICHANGED_AFTERPARENT）**：几何快照必须先于 `CanvasResized` 发布，否则 `resizedOnMain` 会把它当成过期通知丢掉。sibling 窗口的尺寸和交换链缓冲尺寸也要在同一帧更新。
   - 测试：`TestThreadedDPIChangeOneResize`（Task 7）。
4. **剪贴板与 OLE 拖放的 STA 要求**：`OpenClipboard`、`RegisterDragDrop`、`DoDragDrop` 必须在调用过 `OleInitialize` 的主线程上执行。拖出时 `DoDragDrop` 是模态循环，UI 线程用 Await 等它时，主线程不能反过来等 UI 线程。
   - 测试：`TestThreadedClipboardRoundTrip`、`TestThreadedFileDropAndDragOut`（Task 7）。
5. **UIA**：providers 用 `ProviderOptions_UseComThreading`，在主线程 STA 上被调用。UI 线程不得直接调 `UiaRaise*` 或改 provider 缓存；UI 线程卡住时，UIA 查询不能超时；动作必须排到 UI 线程。
   - 测试：`TestThreadedUIAQueryWhileUIBlocked`（Task 7）。

---

### Task 1：UI 线程开关与平台默认值

**Files:**
- Create: `uihost/uithread_policy.go`
- Create: `uihost/uithread_policy_darwin.go`、`uihost/uithread_policy_windows.go`、`uihost/uithread_policy_other.go`
- Modify: `uihost/uihost.go`（`WantsUIThread`）
- Test: `uihost/threaded_sink_internal_test.go`（把 `TestHostDoesNotRequestUIThreadByDefault` 替换掉）

**Interfaces:**
- Consumes: `platform.CanvasThreadedSink`（`internal/platform/canvas.go:94`）
- Produces:
  - `func uiThreadPolicy(env string, platformDefault bool) bool`
  - `const uiThreadPlatformDefault bool`（本 Task 各平台都是 `false`）
  - `func (h *host) WantsUIThread() bool`

- [ ] **Step 1：写失败的测试**
```go
func TestUIThreadPolicy(t *testing.T) {
	for _, c := range []struct{ env string; def, want bool }{
		{"", false, false}, {"", true, true}, {"0", true, false},
		{"1", false, true}, {"yes", true, true}, {"yes", false, false},
	} {
		if got := uiThreadPolicy(c.env, c.def); got != c.want {
			t.Errorf("uiThreadPolicy(%q, %v) = %v, want %v", c.env, c.def, got, c.want)
		}
	}
}
func TestHostUIThreadFollowsEnv(t *testing.T) {
	t.Setenv("TANGO_UI_THREAD", "0")
	if (&host{}).WantsUIThread() { t.Fatal("TANGO_UI_THREAD=0 still requests a UI thread") }
	t.Setenv("TANGO_UI_THREAD", "1")
	if !(&host{}).WantsUIThread() { t.Fatal("TANGO_UI_THREAD=1 does not request a UI thread") }
	t.Setenv("TANGO_UI_THREAD", "")
	if (&host{}).WantsUIThread() != uiThreadPlatformDefault { t.Fatal("unset env ignores the platform default") }
}
```
- [ ] **Step 2：运行**：`MAC_TEST -run 'UIThreadPolicy|UIThreadFollowsEnv' ./uihost -count=1`。预期 FAIL：`uiThreadPolicy` 未定义。
- [ ] **Step 3：实现**：`WantsUIThread` 返回 `uiThreadPolicy(os.Getenv("TANGO_UI_THREAD"), uiThreadPlatformDefault)`。值不是 `0`、`1`、空串时，用 `sync.Once` 打一次 `log.Printf("tango: uihost: TANGO_UI_THREAD=%q ignored", v)`。更新 `uihost.go` 包注释。
- [ ] **Step 4：运行**：同上命令，另加 `MAC_TEST -race -run 'Threaded|Snapshot|Resize|Close|Quit' ./uihost -count=1` 和 `MAC_TEST -tags tango_dev -run Automation ./uihost -count=1`。预期 PASS，默认行为不变。
- [ ] **Step 5：提交**：`feat(uihost): TANGO_UI_THREAD switch with per-platform default (still off)`

---

### Task 2：macOS Task 11 验收与默认开启

**Files:**
- Create: `uihost/threaded_pixels_test.go`（可移植，用 `threaded_test.go` 里的 fake `threadedCanvas`）
- Create: `uihost/threaded_robust_darwin_test.go`（`//go:build darwin && !ios`，真实窗口，没有 `TANGO_REAL_WINDOW=1` 时 `t.Skip`）
- Create: `docs/specs/2026-11-18-per-window-ui-thread-report.md`
- Create（仓库外，不提交）：`/Users/admin/min/outputs/tango-r1a/macos/`（`switch_ab.sh`、`quiet_ab.sh`、样本与汇总）
- Modify（默认开启那次提交）：`uihost/uithread_policy_darwin.go`、`uihost/uihost.go` 包注释、`internal/platform/darwin/canvas_threaded.go` 的 `ThreadedCanvas` 注释、`CHANGELOG.md`、`docs/release.md`、`docs/specs/canvas-surface.md`、`site/` 中讲线程模型的中英文页面

**Interfaces:**
- Consumes: Task 1 的 `TANGO_UI_THREAD`；`uihost.Open`；`ui.Runner`
- Produces: 只有测试和报告；`uiThreadPlatformDefault = true`（darwin）

- [ ] **Step 1：写像素一致与稳健测试**
```go
// 同一页面（gallery 抽样页 + uibench list/grid 夹具）、同一输入与时钟序列，
// 主线程模式与 fake 线程化画布的 CPU 帧逐字节相同。
func TestThreadedPixelsMatchMainThread(t *testing.T) {
	main, threaded := runFrames(t, false, pages, 60), runFrames(t, true, pages, 60)
	for i := range main {
		if !bytes.Equal(main[i].Pix, threaded[i].Pix) { t.Fatalf("frame %d differs", i) }
	}
}
// 真实窗口：每项 20 次，每次带 5 s 看门狗；断言不 panic、Done 在 1 s 内关闭、
// race 无报告、runtime.NumGoroutine 回到基线 ±2。
func TestThreadedRobustness20(t *testing.T) // 子测试：close、resize、theme、screen-change、device-loss
```
- [ ] **Step 2：运行**：`MAC_TEST -race -run ThreadedPixelsMatchMainThread ./uihost -count=1`。预期 FAIL：`runFrames` 未定义。真实窗口那条只编译：`MAC_TEST -run XXX ./uihost`。
- [ ] **Step 3：实现测试辅助**：`func runFrames(t *testing.T, threaded bool, pages []func(*ui.Context), n int) []*image.RGBA`。用 `fake` 后端驱动，线程化臂用 fake `threadedCanvas` 并 `flush` 每一帧。
- [ ] **Step 4：运行**：同 Step 2。预期 PASS。提交：`test(uihost): pixel identity and robustness harness for threaded windows`
- [ ] **Step 5：约时段（note 交主会话）**：约约 60 分钟前台，要求无人操作、负载 < 4、无远程桌面。候选二进制只构建一次，A/B 只靠 `TANGO_UI_THREAD=0/1` 区分。用 `go version -m` 记录二进制信息。
- [ ] **Step 6：在约定时段内测量**（全部样本存到 `outputs/tango-r1a/macos/`）：
  - 切前台：20 s 安静 + 20 s 每 2 s 切一次前台，AB/BA 各 3 次，另跑 mygo 1 次。
  - 安静场景 grid、list：5 轮 AB/BA + 65 s 长跑，记录 P99、慢帧比例、RSS、CPU。
  - 编辑器打字延迟：交给 min-78 的 GUI 矩阵。
  - 拖动改尺寸逐帧截屏；VoiceOver 读取与动作；中文输入法组字；`examples/webview-embed` 滚动错位 ≤ 1 帧。
  - `TANGO_REAL_WINDOW=1 go test -p 1 -race -run 'ThreadedRobustness20|Threaded.*FromUIThread' ./uihost ./internal/platform/darwin -count=1`
- [ ] **Step 7：判定**：任一项超门槛，或真实窗口测试失败，就把报告写成「不通过」并提交报告，停下报告（note 交主会话），不做 Step 8。全部通过则提交报告：`docs: acceptance report for per-window UI threads on macOS`
- [ ] **Step 8：默认开启**：把 `uiThreadPlatformDefault` 在 darwin 上改成 `true`。`TestHostUIThreadFollowsEnv` 不用改，它读的是常量。同时更新 CHANGELOG（【未发布】不兼容变更：macOS 窗口默认在独立 UI 线程，`Runner.Post`，`TANGO_UI_THREAD=0` 回退）、`docs/release.md` 迁移说明和站点。跑四项全量 + `MAC_TEST -race ./uihost/... ./internal/platform/darwin/... -count=1`。提交：`feat(uihost): per-window UI threads on by default on macOS`

---

### Task 3：Windows `threadedCanvas` 适配器与 UI 线程帧时钟

**Files:**
- Create: `internal/platform/windows/threadclock.go`（纯 Go，无构建标签，可在 Mac 上测）
- Create: `internal/platform/windows/threadclock_test.go`
- Create: `internal/platform/windows/canvas_threaded_windows.go`
- Create: `internal/platform/windows/canvas_threaded_windows_test.go`
- Modify:
  - `internal/platform/windows/canvas_surface_windows.go`：`NewCanvasSurface` 末尾在 `wantsUIThread(sink)` 时返回 `ThreadedCanvas(c)`
  - `internal/platform/windows/canvas_windows.go`：加 `threaded` 字段；`paint`、`requestFrame`、`tick` 在线程化模式下不调 `CanvasFrame`；`geometryChanged` 先 `publishGeometry()` 再报告 `CanvasResized`

**Interfaces:**
- Consumes: `platform.CanvasThreaded`、`platform.CanvasThreadedRelease`、`uithread.Current()`
- Produces:
  - `func ThreadedCanvas(cv platform.Canvas) platform.Canvas`
  - `func wantsUIThread(sink platform.CanvasSink) bool`
  - `type threadedCanvas struct{ *canvas; clock *frameClock }`
  - `func (c *threadedCanvas) StartFrameClock(tick func()) (request func(), stop func(), err error)`
  - `func (c *threadedCanvas) MainGeometry() (w, h, scale float32)`
  - `func (c *threadedCanvas) Invalidate()`、`func (c *threadedCanvas) InvalidateAt(t time.Time)`
  - `func (*threadedCanvas) MainThreadAccessibility()`
  - `func (c *threadedCanvas) ReleaseThreadedOnMain()`、`func (c *threadedCanvas) CancelThreadedOnMain()`
  - `func newFrameClock(post func(func()) bool, now func() time.Time, after func(time.Duration, func()) (stop func() bool), period func() time.Duration) *frameClock`
  - frameClock 的方法：`request()`、`requestAt(time.Time)`、`setTick(func())`、`stop()`
  - `func (c *canvas) publishGeometry()`：主线程调用；`periodNS atomic.Int64` 由主线程在读取刷新率时更新

- [ ] **Step 1：写失败的测试**
```go
func TestFrameClockAtMostOnePerPeriod(t *testing.T)    // 一个周期内 request 100 次 → tick 恰好 1 次；下一周期再 1 次
func TestFrameClockFrameAtOnceAfterIdle(t *testing.T)  // 空闲 ≥ 2 周期后 request → 同一次 post 内立即 tick（b25960c 语义）
func TestFrameClockEarlierDeadlineWins(t *testing.T)   // requestAt(+50ms)、requestAt(+20ms) → 只在 +20ms 处 tick 1 次
func TestFrameClockStopDropsRequests(t *testing.T)     // stop 后 request/requestAt 不再 post，计时器已停（after 返回的 stop 被调用）
func TestFrameClockStillWindowNoTimer(t *testing.T)    // 无请求时 after 调用次数为 0
// windows：
func TestThreadedCanvasClockOnUIThread(t *testing.T) {
	// StartFrameClock 不在 uithread 上 → err != nil；在 uithread 上时，
	// 每次 tick 都满足 uithread.Current() == th，且 60 帧内 WM_PAINT 从未调用 sink.CanvasFrame
}
func TestThreadedCanvasGeometryBeforeResized(t *testing.T) // CanvasResized 回调里 MainGeometry() == 新尺寸与新 scale
func TestNewCanvasSurfaceHonorsWantsUIThread(t *testing.T) // sink 返回 false → *canvas；返回 true → *threadedCanvas
```
- [ ] **Step 2：运行**：
  - `MAC_TEST -run FrameClock ./internal/platform/windows -count=1`，预期 FAIL：`newFrameClock` 未定义。
  - `WIN209 ./internal/platform/windows -run 'ThreadedCanvas|NewCanvasSurfaceHonors' -count=1`，预期 FAIL。
- [ ] **Step 3：实现**：
  - `frameClock`：节流规则照搬 `requestFrame`、`armTimer`、`tick`（`lastFrame + period`，`canvasTimerSlack`），但所有状态都在 UI 线程上，计时器只 `post` 到 UI 线程，不再 PostMessage 到 HWND。
  - `threadedCanvas.Invalidate`、`InvalidateAt` 转给 clock。
  - `ReleaseThreadedOnMain` 和 `CancelThreadedOnMain` 在主线程清 `threaded` 标志或释放资源；Cancel 之后恢复 WM_PAINT 出帧。
- [ ] **Step 4：运行**：Step 2 两条命令，另加 `WIN209 ./uihost -race -run 'Threaded|Snapshot|Resize|Close|Quit' -count=1`。共享测试走 fake，应当 PASS。预期全部 PASS。
- [ ] **Step 5：提交**：`feat(windows): threaded canvas adapter with UI-thread frame clock`

---

### Task 4：Windows 回调排队、主线程专属调用与快照判断

**Files:**
- Modify: `internal/platform/windows/canvas_threaded_windows.go`
- Modify: `internal/platform/windows/canvas_input_windows.go`（只加断言，不改逻辑）
- Modify: `internal/platform/windows/backend_windows.go`（`dispatchCanvasKey` 走 `CanvasFilterKey`，读快照）
- Test: `internal/platform/windows/canvas_threaded_windows_test.go`、`uihost/threaded_windows_test.go`（`//go:build windows`，真实窗口）

**Interfaces:**
- Consumes: `(*window).onMain`、`(*host).dragOnMain`、`(*threadedHost).snapshot`、`corehook.StartWindowMove`
- Produces:
  - `func (c *canvas) requireMain(op string) bool`：不在 HWND 线程时 dev 构建 panic，正式构建记日志并返回 false
  - 不新增导出符号

- [ ] **Step 1：写失败的测试**
```go
func TestThreadedMainOnlyCallsStayOnMain(t *testing.T) {
	// UI 线程上对 runner 依次触发 SetCursor/SetTextInput/SetTextInputState/SetShortcutCapture/
	// 窗口状态/WriteClipboard；在 canvas 侧记录 GetCurrentThreadId()，全部 == HWND 所属线程
}
func TestThreadedInputOrderPreserved(t *testing.T)      // 主线程注入 1000 个 WM_MOUSEMOVE+WM_CHAR 混合 → UI 线程收到的顺序与注入顺序相同
func TestThreadedShortcutUsesSnapshotWindows(t *testing.T) // 快照 editableFocus=true 时 Ctrl+A 不被窗口快捷键消费；false 时被消费且不到 UI
func TestThreadedTitleBarDragStartsOnMain(t *testing.T) // 按下落在 DragRegions 内 → StartWindowMove 在主线程调用，UI 线程未收到该 Press
func TestThreadedMainNeverWaitsUnbounded(t *testing.T)  // UI 线程卡 500 ms 时，主线程的 WM_SIZE/WM_SETFOCUS/WM_CHAR 各自 ≤ 20 ms 返回
```
- [ ] **Step 2：运行**：`WIN67 ./uihost ./internal/platform/windows -run 'ThreadedMainOnly|ThreadedInputOrder|ThreadedShortcutUsesSnapshot|TitleBarDrag|MainNeverWaits' -count=1`。预期 FAIL：未加 `requireMain` 断言，`threaded_windows_test.go` 不存在。
- [ ] **Step 3：实现**：
  - 给 `SetCursor`、`SetTextInput`、`SetShortcutCapture`、`UseGPUWindow`、`setTransparent`、`enableFileDrop` 加 `requireMain`。
  - 核对 uihost 里所有 `w.cv.(…)` 调用（`textstate.go`、`back.go`、`insets.go`、`damage.go`），确认要么经 `onMain`，要么本身线程安全。
  - `dispatchCanvasKey` 在线程化窗口上只读快照判断（共享逻辑已有 `CanvasFilterKey`，这里只确认 Windows 走到它）。
- [ ] **Step 4：运行**：Step 2 命令加 `-race`，另在 `WIN209` 上跑同一组。预期 PASS。
- [ ] **Step 5：提交**：`feat(windows): queue canvas callbacks to the UI thread; keep HWND calls on main`

---

### Task 5：D3D11 呈现器归 UI 线程（先做硬件验证）

**Files:**
- Create: `internal/render/gpu/d3d11/presenter_thread_windows_test.go`
- Modify: `internal/render/gpu/d3d11/presenter_windows.go`（注释「Main thread only」改为「owner thread; the HWND's thread must never wait unbounded on it」）
- Modify: `internal/platform/windows/canvas_gpu_windows.go`（`presentGPU`、`fitSibling` 在线程化模式下经 `postMain` 执行）
- Modify: `uihost/threaded.go`（只在需要时改：`prepareThreadedGPU` 在主线程取 HWND，在 UI 线程建 presenter，与 darwin 一致）

**Interfaces:**
- Consumes: `d3d11.NewPresenter(hwnd uintptr) (paint.Renderer, func(image.Point, float32) error, error)`、`hwndTarget`、`prepareThreadedGPU`
- Produces:
  - `func (c *canvas) postMain(fn func())`：PostMessage `wmCanvasMain` 到 HWND，主线程按顺序执行；关窗后丢弃
  - 测试钩子 `func newTestWindowOnThread(t *testing.T) (hwnd uintptr, th *msgThread)`：一个锁定线程上的消息泵

依据：微软 DXGI 文档「Multithreading and DXGI」允许消息泵线程与渲染线程分开调用 `Present`/`ResizeBuffers`，但要求消息泵线程不能等待渲染线程，因为 DXGI 可能同步 SendMessage，主要是全屏切换，本项目已用 `DXGI_MWA_NO_ALT_ENTER` 关掉。`CreateSwapChainForHwnd` 文档没有线程限制。这些都必须在 win-67（Intel 核显）和 win-209 的真实驱动上验证，以实测为准。

- [ ] **Step 1：写硬件验证测试**
```go
func TestCreateSwapChainOffWindowThread(t *testing.T)   // 线程 A 建 HWND 并泵消息，线程 B NewPresenter 成功；Close 在 B，无错误
func TestPresenterOwnedByNonWindowThread(t *testing.T) {
	// B 上 600 帧 Render+present；期间 A 每 100 ms 阻塞 20 ms
	// 断言 p.presented == 600，err == nil，B 在 30 s 看门狗内完成
}
func TestResizeBuffersWhileWindowThreadWaits(t *testing.T) {
	// A 处理 WM_SIZE 时对 B 有界等待 16.7 ms（复刻 resizedOnMain）；50 次改尺寸
	// 断言 p.resizes >= 50，无死锁，超时次数记录到日志（不作断言）
}
func TestCloseWhilePresentBlocked(t *testing.T) // B 卡在 Present1（latency 1）时 A 销毁 HWND → B 返回 ErrDeviceLost 或 nil，不挂起
```
- [ ] **Step 2：运行**：`WIN67 ./internal/render/gpu/d3d11 -run 'OffWindowThread|NonWindowThread|WhileWindowThreadWaits|WhilePresentBlocked' -count=1 -v`，`WIN209` 同。预期：测试辅助未实现前 FAIL；实现辅助后，结论就是这个测试给出的结果。
- [ ] **Step 3：决策点**：两台都 PASS 才继续。任一台死锁、报错，或 `ResizeBuffers` 必须在 HWND 线程，就停下报告（note 交主会话），附日志。报告里附备选方案并等主会话决定，备选方案是：presenter 仍在主线程创建并呈现，UI 线程只在设备锁内 `Render` 到离屏目标，再投递「已渲染」给主线程，由主线程拷贝并 `Present1`。这条路主线程每帧会多一次拷贝和呈现。
- [ ] **Step 4：实现**：
  - `presentGPU`、`fitSibling`、sibling 的 `SetWindowPos`/`RedrawWindow` 在线程化模式下改走 `postMain`，因为跨线程 SetWindowPos 会同步等主线程。
  - UI 线程上 `Present(nil)` 只投递隐藏 sibling 的请求。
  - 写失败测试 `TestThreadedGPUPresentsFromUIThread`（uihost、windows、真实窗口），断言：`Present1` 调用线程 == UI 线程；sibling 操作线程 == HWND 线程；丢设备后回落 CPU，下一帧仍能上屏。
  - 再写 `TestThreadedLiveResizeModalLoop`：用 SendInput 拖右下角 3 s 进入模态循环，断言：UI 帧计数 ≥ 120；没有任何一帧的缓冲尺寸与当时的 `MainGeometry` 相差超过一个事件；看门狗不触发。
- [ ] **Step 5：运行**：`WIN67 ./uihost -race -run 'ThreadedGPU|LiveResizeModal|FallbackToCPU' -count=1`，`WIN209` 同。预期 PASS。
- [ ] **Step 6：提交**：`feat(windows): D3D11 presenter owned by the window UI thread`

---

### Task 6：Windows CPU/GDI 呈现路径

**Files:**
- Create: `internal/platform/windows/canvas_threaded_gdi_windows.go`
- Modify:
  - `internal/platform/windows/canvas_windows.go`：线程化时 `Present` 委托给 mailbox
  - `internal/platform/windows/canvas_damage_windows.go`：`PresentDamage` 同样委托
- Test: `internal/platform/windows/canvas_threaded_gdi_windows_test.go`

**Interfaces:**
- Consumes: `canvasRGBAToBGRA`、`ensureDIB`、`blit`、`blitDamage`
- Produces:
  - `type gdiMailbox struct{ mu sync.Mutex; staged []byte; w, h, stride int; dirty []image.Rectangle; full bool; posted bool }`
  - `func (m *gdiMailbox) stage(img *image.RGBA, dirty []image.Rectangle, full bool) (post bool)`：UI 线程；BGRA 转换在 UI 线程上做
  - `func (c *canvas) commitStaged()`：主线程处理 `wmCanvasPresent`，`GdiFlush` 后把脏矩形拷进 DIB，再 `RedrawWindow`

- [ ] **Step 1：写失败的测试**
```go
func TestThreadedGDIPresentNeverTouchesDIBOffMain(t *testing.T) // 2000 帧 race：UI 线程 Present 与主线程 WM_PAINT 交错，-race 无报告
func TestThreadedGDIDamageCoalesces(t *testing.T) // 主线程处理前连续 3 次 PresentDamage → commitStaged 1 次，DIB 等于第 3 帧，脏区为三者并集
func TestThreadedGDIPixelsMatchMain(t *testing.T) // 同一 60 帧序列，GetDIBits 读回与主线程模式逐字节相同（含透明窗口）
func TestThreadedGDIResizeNoStretch(t *testing.T) // 改尺寸后第一帧读回：未覆盖区 == 背景色，没有旧帧被拉伸
```
- [ ] **Step 2：运行**：`WIN209 ./internal/platform/windows -race -run ThreadedGDI -count=1`。预期 FAIL：`gdiMailbox` 未定义。
- [ ] **Step 3：实现**：UI 线程只写 `staged`（双缓冲交换，不加锁时不拷贝）。暂存缓冲的大小或数量变化时才 PostMessage `wmCanvasPresent`，此外合并成一次。主线程拷贝的代价按脏区计。
- [ ] **Step 4：运行**：Step 2 命令，加 `WIN67 ./uihost -run 'ThreadedCPU|FallbackToCPU' -count=1`。预期 PASS。另用 `TANGO_RENDERER=cpu` 跑 uibench list 一轮冒烟，主线程拷贝耗时 P99 记入 Task 8 报告。
- [ ] **Step 5：提交**：`feat(windows): GDI present from threaded windows via a main-thread mailbox`

---

### Task 7：IME、剪贴板、拖放、UIA、DPI 适配线程模型

**Files:**
- Modify: `internal/platform/windows/canvas_input_windows.go`（组字状态以主线程的 `c.textOn` 为准；`placeIME` 只在主线程）
- Modify: `internal/platform/windows/canvas_a11y_windows.go`（树更新只接受主线程调用；`MainThreadAccessibility` 让 uihost 走 `postNative`）
- Modify: `internal/platform/windows/canvas_windows.go`（DPI 路径：`publishGeometry` → `fitSibling` → `CanvasResized`）
- Modify: `internal/platform/windows/sysx_dragout_windows.go`（只在需要时改：确认从 Await 进入，主线程不反等 UI）
- Test: `uihost/threaded_windows_test.go`、`internal/platform/windows/canvas_threaded_windows_test.go`

**Interfaces:**
- Consumes: `h.ax.postNative`、`clipboard.ReadText`（Await）、`platform.CanvasDropTarget`、`(*threadedHost).resizedOnMain`
- Produces: 测试钩子 `func (c *canvas) setTestDPI(dpi int)`（只在 `_test` 导出文件里），发送 WM_DPICHANGED_AFTERPARENT

- [ ] **Step 1：写失败的测试**
```go
func TestThreadedIMECompositionOrder(t *testing.T) {
	// ImmSetCompositionString 组字「中文」→ 提交；期间 UI 线程把焦点移出文本框再移回
	// 断言：runner 收到 Composition("中")、Composition("中文")、TextInput("中文") 各一次、按此顺序；
	// 没有重复 TextInput；候选框位置（ImmGetCandidateWindow）== 最后一次 SetTextInput 的 caret
}
func TestThreadedClipboardRoundTrip(t *testing.T) // UI 线程 WriteClipboard("x") 后 ReadClipboard()=="x"；OpenClipboard 调用线程 == 主线程
func TestThreadedFileDropAndDragOut(t *testing.T) // IDropTarget::DragOver/Drop 在主线程 → runner.FileDragOver 在 UI 线程；
	// StartFileDrag 经 Await 在主线程 DoDragDrop；拖动期间主线程 WM_SIZE 不等待 UI（≤ 20 ms）
func TestThreadedUIAQueryWhileUIBlocked(t *testing.T) {
	// UI 线程阻塞 300 ms 时，另一线程用 IUIAutomation 读根的子节点名
	// 断言：耗时 < 50 ms，名字 == 最近一次发布的树；Invoke 动作在 UI 线程执行（记录 goroutine id）
}
func TestThreadedDPIChangeOneResize(t *testing.T) {
	// setTestDPI(144)：UI 线程收到恰好 1 次 scale=1.5 的 resize；之后第一帧交换链缓冲 == 新物理尺寸；
	// 不再出现 scale=1 的帧；sibling 尺寸 == 新物理尺寸
}
```
- [ ] **Step 2：运行**：`WIN67 ./uihost ./internal/platform/windows -race -run 'IMEComposition|ClipboardRoundTrip|FileDropAndDragOut|UIAQueryWhileUIBlocked|DPIChangeOneResize' -count=1`。预期至少 IME 与 DPI 两项 FAIL。
- [ ] **Step 3：实现**：
  - IME：`SetTextInput` 到达主线程时，如果正在组字（`c.marked != ""`）且是关闭请求，先 `CPS_COMPLETE` 再关闭，不用 `CPS_CANCEL`，避免丢字。
  - DPI：调整顺序（见 Files）。
  - UIA：给 `SetAccessibilityTree`、`UpdateAccessibilityNodes` 加 `requireMain`。
- [ ] **Step 4：平台规则停点**：如果组字只能在 UI 线程同步应答（例如 TSF 要求的查询无法从主线程缓存应答），或者 `DoDragDrop` 在 UI 线程 Await 期间主线程出现死锁，停下报告（note 交主会话）。
- [ ] **Step 5：运行**：Step 2 命令在 win-67 和 win-209 各跑一遍。真机手测中文微软拼音、讲述人（Narrator）读取与 Invoke，结果记入 Task 8 报告。预期 PASS。
- [ ] **Step 6：提交**：`feat(windows): IME, clipboard, drag and drop, UIA and DPI on threaded windows`

---

### Task 8：Windows 验收与默认开启

**Files:**
- Create: `docs/specs/2026-12-23-render-thread-r1a-windows-report.md`
- Create（仓库外）：`/Users/admin/min/outputs/tango-r1a/windows/`
- Create（只在需要时）：`tools/uibench/runner/proc_windows.go`（进程 CPU/RSS 采样，对应 `proc_darwin.go`）
- Modify（默认开启那次提交）：`uihost/uithread_policy_windows.go`、`CHANGELOG.md`、`docs/release.md`、`docs/specs/canvas-surface.md`、`site/`

**Interfaces:**
- Consumes: Task 1–7；`tools/uibench`；`internal/cmd/uiperf`
- Produces: `uiThreadPlatformDefault = true`（windows）

- [ ] **Step 1：写失败的测试**：`TestThreadedRobustness20Windows`（真实窗口），断言同 Task 2；device-loss 子测试用 d3d11 现有的丢设备钩子。`TestThreadedPixelsMatchMainThreadD3D11`：用 `beforePresent` 读回后台缓冲，30 帧 gallery 抽样页逐字节一致。
- [ ] **Step 2：运行**：`WIN67 ./uihost -race -run 'Robustness20Windows|PixelsMatchMainThreadD3D11' -count=1`。实现辅助之前预期 FAIL；之后预期 PASS。任一台失败就停下报告。
- [ ] **Step 3：测量**（win-67 会话 2 为主，win-209 会话 1 复核）：
  - uibench 跑 counter、list、grid、grid-signals 和组件场景，`TANGO_UI_THREAD=0/1` 同一二进制，5 对 AB/BA，记录 P50、P99、>20 ms 比例、CPU、RSS、首帧。
  - D3D11 与 `TANGO_RENDERER=cpu` 各一套。
  - 另做 UI 阻塞对照：用测试钩子在 UI 线程卡 50 ms，拖窗口和改尺寸时主线程消息响应 ≤ 20 ms。
- [ ] **Step 4：判定**：按 Global Constraints 的门槛逐项列出通过与否。任一不达标：报告写「不通过」并提交，停下报告（note 交主会话），不默认开启。通过则提交：`docs: Windows per-window UI thread acceptance report`
- [ ] **Step 5：默认开启**：把 `uiThreadPlatformDefault` 在 windows 上改成 `true`；更新文档（Windows 默认独立 UI 线程，`TANGO_UI_THREAD=0` 回退）。跑四项全量；用 `xtest` 跑 win-209 全量；win-67 重跑 Task 4–7 的真实窗口测试。提交：`feat(uihost): per-window UI threads on by default on Windows`

---

## Open questions found while reading code

1. `2026-11-18` 计划 Task 11 依赖的测量脚本不在本机：`outputs/tango-link-fallback-20261118/switch_ab.sh` 和 gate13 的 `run.sh` 都找不到。本计划假设在 `outputs/tango-r1a/macos/` 重写，口径照原计划。如果原脚本在 min-78 或别处，应优先复用。
2. 分阶段合入设计第一阶段写着「不新增对外配置、环境变量」，而 R1a 规格要求回退开关。本计划选了 `TANGO_UI_THREAD=0/1`，只作排障用、不写进 API。这需要主会话确认。
3. `tools/xtest` 只有 `--gui` 和 `XTEST_HOST`，看不出怎么选 win-67 的桌面会话 2 和 win-209 的会话 1。我假设脚本或远端计划任务会处理会话，需核对。
4. Windows 真实窗口测试的门控约定没有核对：`canvas_smoke_windows.go` 的模式和环境变量名。Task 4–8 里的真实窗口测试应沿用它。
5. `tools/uibench/runner` 只有 `proc_darwin.go`，Windows 上能否采集 CPU/RSS 不确定。Task 8 可能要补 `proc_windows.go`，或改用 `internal/cmd/uiperf`。
6. d3d11 是否已有丢设备测试钩子和测试窗口辅助函数，没有核对。Task 5、8 假设有，没有就在测试文件内自建。
7. 窗口视频（`videoview.D3D11Device`、Media Foundation）在线程化窗口上的 Open/Draw/Close 线程，本计划没有覆盖。规格把它归到 R1b，但默认开启后视频窗口会立刻走这条路。可能需要加一个「有视频的窗口不线程化」的回退点，类似 `threadedNativeViews`。
8. UI 线程在 Windows 上的优先级没有处理：`qos_other.go` 为空，可能要设 `THREAD_PRIORITY_ABOVE_NORMAL`。是否影响 P99，要在 Task 8 测了才知道。
9. `SetMaximumFrameLatency(1)` 会让 `Present1` 阻塞约一个 vsync，和 `resizeWait = 16.7 ms` 叠加，改尺寸时等待可能经常超时。本计划只记录超时次数，没有改等待上限或延迟设置。
10. Task 6 的 GDI 方案把整帧 BGRA 转换放在 UI 线程，主线程只按脏区拷贝。规格 §11 只说「GDI 提交在主线程」，主线程拷贝开销是否在门槛内，要以 Task 8 实测为准。

### Critical Files for Implementation
- /Users/admin/min/tango-next/uihost/uihost.go
- /Users/admin/min/tango-next/uihost/threaded.go
- /Users/admin/min/tango-next/internal/platform/windows/canvas_windows.go
- /Users/admin/min/tango-next/internal/platform/windows/canvas_gpu_windows.go
- /Users/admin/min/tango-next/internal/render/gpu/d3d11/presenter_windows.go

## 主会话裁定（2026-12-23，对上面的开放问题）

1. 测量脚本：先在 min-78 和 `outputs/` 下找原脚本，找不到就在 `outputs/tango-r1a/macos/` 按原口径重写。
2. 回退开关 `TANGO_UI_THREAD=0/1` 确认采用，只作排障开关，写进 CHANGELOG 与发布说明，不进 API。
3. xtest 会话：win-67 用会话 2，win-209 用会话 1；脚本不支持就在任务内补参数或用远端计划任务，并在报告写明。
4. 真实窗口门控：沿用 `canvas_smoke_windows.go` 现有约定，Task 4–8 不另起环境变量名（`TANGO_REAL_WINDOW` 只用于 darwin 新测试，若已有同类约定则改用已有的）。
5. Windows CPU/RSS：优先复用 uibench 在 win-67 已有的 PrivateUsage/CPU 采集口径；缺什么补 `proc_windows.go`。
6. 丢设备钩子、测试窗口辅助：没有就在测试文件内自建，不改生产 API。
7. 视频：有视频视图（`videoview` D3D11/Media Foundation）的窗口，R1a 一律不线程化，照 `threadedNativeViews` 的做法回退主线程，并加测试；完整支持留 R1b。
8. UI 线程优先级：Task 8 先测默认优先级；P99 不达标时允许试 `THREAD_PRIORITY_ABOVE_NORMAL`，两组数据都写进报告。
9. `SetMaximumFrameLatency(1)` 与 16.7 ms 等待：先记录超时次数；超时导致改尺寸露旧帧或门槛不过，就停下报告，不自行改延迟设置。
10. GDI 主线程拷贝：以 Task 8 实测为准，主线程每帧拷贝 P99 > 2 ms 就停下报告。

测试机协调：win-67/win-209 同时还有 uibench、内存专修、首帧专修、5f 在排队，用之前先看 agent-progress 通知并发 note 占用/释放，不打断别人正在跑的批次；本机 Go 测试照轮转规则（同一时间一个 Tango 系 go test、`-p 1`、私有 GOCACHE）。
