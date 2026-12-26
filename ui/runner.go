package ui

import (
	"image"
	"image/color"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"github.com/tangoui/tango/internal/render/gpu/wintrace"
	"github.com/tangoui/tango/internal/startuptrace"
	"github.com/tangoui/tango/internal/uithread"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/internal/fontrevision"
	"github.com/tangoui/tango/ui/internal/paintstate"
	"github.com/tangoui/tango/ui/internal/reactive"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

// RunnerOptions configure a Runner.
type RunnerOptions struct {
	// UIScale is the initial logical UI scale. Zero defaults to 1.
	UIScale float32
	Theme   *theme.Theme // default theme.AntDesign()
	// Renderer overrides the CPU renderer (GPU backends). When it is not a
	// *paint.CPU the runner calls Window.Present(nil) after rendering.
	Renderer paint.Renderer
	// Clock overrides time.Now (tests, deterministic screenshots).
	Clock func() time.Time
	// NoAnimations makes every transition jump to its end state.
	NoAnimations bool
	// ReduceMotion honours the user's "reduce motion" preference: every
	// transition (Anim, AnimFrom, enter/leave motion, chart growth)
	// jumps to its end value and decorative loops (skeleton shimmer,
	// badge pulse) stand still. Unlike NoAnimations it does not change
	// timers such as hover delays. Hosts that track the OS setting call
	// Runner.SetReduceMotion when it changes.
	ReduceMotion bool
	// Content says what the window mostly shows, which lets the host pick
	// a renderer suited to it (see ContentData). The host reads it once,
	// when the window is created; it is ignored when Renderer or the
	// TANGO_RENDERER environment variable selects a renderer.
	Content ContentKind
}

// Runner drives one window: it queues input, runs the page function, lays
// out, paints and presents. All methods except Invalidate, Post and Close
// must be called on the UI thread. Invalidate and Close are safe from any
// goroutine; so is Post when a thread is bound or the window implements
// UIPoster, while on a headless runner (neither) Post runs fn inline on the
// caller, which must then be on the UI thread. The UI thread is the one
// bound with BindThread, or the host's main thread when none is bound.
// Development builds (-tags tango_dev) panic when a bound runner is used off
// its thread.
//
// With uihost.Open, uihost.Attach and tan dev, the UI thread is the app's
// main thread. Dedicated macOS UI threads are currently used only for
// internal testing. A headless Driver runs on the caller's thread. Use Post
// to update page state or call Runner methods from a background goroutine.
// The thread checks cover Runner and Context state on bound runners.
type Runner struct {
	scrollPaint             scrollLayerState
	noScrollLayers          bool
	animLayers              map[ID]animationLayerState
	animationNodes          []*node
	animationNext           []*node
	animationIndices        []int32
	animationRecordsVisited int
	observeScrollPainter    func(n *node, retained bool)

	tracedBuild  bool
	traceInput   int64
	measureBuild bool
	buildElapsed time.Duration
	_            [0]func()

	purity           purityState
	c                *Context
	graph            *reactive.Graph // c.graph, for goroutines that must not read c
	page             func(*Context)
	win              Window
	renderer         paint.Renderer
	cpu              *paint.CPU
	ownedCPU         bool
	softwareFrame    func(image.Rectangle) *image.RGBA
	clock            func() time.Time
	queue            []input.Event
	list             paint.List
	paintBuffer      paintListBuffer
	leafPaintOps     []paint.Op
	presentCallbacks []func(bool)
	videoTexture     bool
	lastCur          input.Cursor
	textOn           bool
	imagePaste       bool
	lastCaret        geom.Rect

	requestedScale float32 // next frame; may change during page build
	uiScale        float32 // current frame
	hitScale       float32 // scale of the last frame's hit rectangles
	renderSize     geom.Size
	renderScale    float32
	lastLocale     *Locale
	closed         atomic.Bool // read by Post from any goroutine
	invalidated    atomic.Bool // Runner.Invalidate requested a new frame
	sigPending     atomic.Bool
	buildingGraph  atomic.Bool
	schedPending   atomic.Bool
	wakeWindow     atomic.Pointer[Window]

	measureLayout          *int64
	lastRecordedPaintNodes int
	paintReuseHistory      [paintReuseWindow]paintReuseSample
	paintReuseFrames       int
	consecutiveFullPaint   int
	observePaintWork       func(start bool)
	paintNeedsSeed         bool
	layoutFull             bool
	lastFontRevision       uint64
	layoutDirtyMu          sync.Mutex
	layoutDirty            []*node

	life         sync.Mutex
	inUI         int
	closePending bool

	thread atomic.Pointer[uithread.Thread] // BindThread; nil: the caller's thread
	poster atomic.Pointer[uiPosterRef]     // the attached window's UIPoster, read by Post

	shortcutCaptureOn bool

	// Input-method state (textstate.go): the state last reported, whether
	// it is in effect, the widget it came from, and the focused widget
	// that took TextEdit events last frame.
	lastState  input.TextInputState
	stateOn    bool
	stateFocus ID
	editAware  ID

	a11yForce   bool         // EnableAccessibility (Driver, tests)
	a11yTree    *a11y.Tree   // last tree reported (nil while off)
	a11yUpdates int          // AccessibilityUpdate calls (tests)
	actions     []a11yAction // queued PerformAction requests

	dmg       damageState       // redraw-hint change tracking (damage.go)
	lastDirty []image.Rectangle // dirty rects of the last frame, nil = whole frame (perf tests)

	backOn bool // last value sent to BackWindow (back.go)
}

// NewRunner creates a runner for page. Call Attach before Frame.
func NewRunner(page func(*Context), o RunnerOptions) *Runner {
	th := o.Theme
	if th == nil {
		th = theme.AntDesign()
	}
	r := &Runner{page: page, c: newContext(th), clock: o.Clock, renderer: o.Renderer}
	c := r.c
	r.graph = reactive.NewGraph(r.wakeGraph)
	c.graph = r.graph
	registerGraphContext(c)
	c.rootScope.ns = hashID("root")
	c.rootScope.obs = c.graph.NewObserver(0, r.buildRoot)
	r.requestedScale = normalizeUIScale(o.UIScale)
	r.uiScale, r.hitScale = 1, 1
	r.c.runner = r
	if r.clock == nil {
		r.clock = time.Now
	}
	if r.renderer == nil {
		r.cpu = paint.NewCPU()
		r.ownedCPU = true
		r.renderer = r.cpu
	} else if cpu, ok := r.renderer.(*paint.CPU); ok {
		r.cpu = cpu
	}
	r.c.noAnim = o.NoAnimations
	r.c.reduceMotion = o.ReduceMotion
	r.c.noBlur = !rendererBlurs(r.renderer)
	r.c.imageCache, _ = r.renderer.(imageInvalidator)
	return r
}

// rendererBlurs reports whether renderer draws paint.BackdropBlur. The
// paint.Renderer contract requires every drawing op, and paint.CPU and
// the GPU renderer draw it; a renderer that cannot says so with a method
// BackdropBlur() bool returning false, and frosted surfaces
// (FooterToolbar) then draw their opaque background instead.
func rendererBlurs(renderer paint.Renderer) bool {
	if b, ok := renderer.(interface{ BackdropBlur() bool }); ok {
		return b.BackdropBlur()
	}
	return true
}

// SetReduceMotion turns the reduced-motion preference on or off (see
// RunnerOptions.ReduceMotion) and requests a frame.
func (r *Runner) SetReduceMotion(on bool) {
	r.checkThread()
	r.c.reduceMotion = on
	r.Invalidate()
}

// EnableAccessibility builds the semantics tree every frame even when the
// window is not an AccessibilityHost (or reports it disabled): tests,
// automation and hosts that enable it explicitly. Off again leaves the
// decision to the host.
func (r *Runner) EnableAccessibility(on bool) {
	r.checkThread()
	r.a11yForce = on
	r.Invalidate()
}

// AccessibilityTree returns the semantics tree of the last frame, or nil
// when accessibility is off.
func (r *Runner) AccessibilityTree() *a11y.Tree { return r.a11yTree }

// accessibilityOn decides whether this frame builds a tree.
func (r *Runner) accessibilityOn() (AccessibilityHost, bool) {
	h, _ := r.win.(AccessibilityHost)
	if r.a11yForce {
		return h, true
	}
	if h != nil && h.AccessibilityEnabled() {
		return h, true
	}
	return nil, false
}

// Attach binds the runner to its window.
func (r *Runner) Attach(w Window) {
	r.dmg.started = false
	if r.softwareFrame != nil {
		paintstate.UseCPUFrame(r.cpu, nil, geom.Size{}, 1)
		r.softwareFrame = nil
	}
	if r.ownedCPU {
		if host, ok := w.(interface {
			SoftwareFrameTarget() func(image.Rectangle) *image.RGBA
		}); ok {
			r.softwareFrame = host.SoftwareFrameTarget()
		}
	}
	r.win = w
	r.c.win = w
	r.wakeWindow.Store(&w)
	if p, ok := w.(UIPoster); ok {
		r.poster.Store(&uiPosterRef{p})
	} else {
		r.poster.Store(nil)
	}
}

// Context exposes the context (tests, advanced integrations).
func (r *Runner) Context() *Context { return r.c }

// SetTheme switches the theme and requests a frame.
func (r *Runner) SetTheme(t *theme.Theme) {
	r.checkThread()
	r.c.Theme = t
	r.Invalidate()
}

// Invalidate rebuilds the tree after a host-level change. Application state
// uses signals to request frames. It is safe to call from any goroutine (it
// only forwards to Window.Invalidate, which hosts must make thread-safe);
// the frame itself still runs on the UI thread.
func (r *Runner) Invalidate() {
	if r.win != nil {
		r.invalidated.Store(true)
		r.win.Invalidate()
	}
}

// HandleEvent queues an input event and requests a frame.
func (r *Runner) HandleEvent(e input.Event) {
	r.checkThread()
	if wintrace.Enabled && r.traceInput == 0 {
		r.traceInput = wintrace.Stamp()
	}
	e = logicalEvent(e, r.hitScale)
	if !r.pendingFocusChange() {
		if fn := r.c.terminalEvents[r.c.focus]; fn != nil && fn(e) {
			r.c.dirtyOwners(r.c.focus)
			r.wakeSignals()
			return
		}
	}
	r.queue = append(r.queue, e)
	if r.win != nil {
		r.win.Invalidate()
	}
}

func (r *Runner) pendingFocusChange() bool {
	for _, e := range r.queue {
		switch e.(type) {
		case input.Pointer, input.WindowFocus:
			return true
		}
	}
	return false
}

// Post runs fn on the UI thread, then requests a frame. It never blocks.
// Use signals to publish page state changes. For host-level changes that
// require a tree rebuild, call Invalidate from fn.
// On a bound runner (BindThread) fn is queued on that thread; otherwise,
// when the attached window implements UIPoster, it is queued through
// PostUI. Either way any goroutine may call Post, and a Post from the page
// function runs fn after the frame. A headless runner (no bound thread, no
// UIPoster: Driver, tests) runs fn on the calling goroutine before Post
// returns, so the caller must be on the UI thread. After Close, fn is
// dropped, also when it was queued before.
func (r *Runner) Post(fn func()) {
	if r.closed.Load() {
		return
	}
	site := capturePostCallsite()
	run := func() {
		if !r.enterUI() {
			return
		}
		defer r.exitUI()
		before := r.postActivity()
		fn()
		r.reportPostWithoutWork(site, before)
		if !r.closed.Load() {
			if w := r.wakeWindow.Load(); w != nil && *w != nil {
				(*w).Invalidate()
			}
		}
	}
	if t := r.thread.Load(); t != nil {
		// A stopped thread with the runner still open: the host is handing
		// the window back to its main thread (ReturnRunnerToMain); its
		// UIPoster takes the work.
		if t.Post(run) || r.closed.Load() {
			return
		}
		if afterFailedPost != nil {
			afterFailedPost(r)
		}
		if p := r.poster.Load(); p != nil {
			p.PostUI(run)
		} // no poster: dropped, never run on the caller
		return
	}
	if p := r.poster.Load(); p != nil {
		p.PostUI(run)
	} else {
		run()
	}
}

// Close releases resources. It may be called from any goroutine.
func (r *Runner) Close() {
	r.life.Lock()
	if r.closed.Swap(true) {
		r.life.Unlock()
		return
	}
	r.graph.Stop()
	if r.inUI != 0 {
		r.closePending = true
		r.life.Unlock()
		return
	}
	r.life.Unlock()
	r.closeGraph()
}

func (r *Runner) enterUI() bool {
	r.life.Lock()
	defer r.life.Unlock()
	if r.closed.Load() {
		return false
	}
	r.inUI++
	return true
}

func (r *Runner) exitUI() {
	r.life.Lock()
	r.inUI--
	closeGraph := r.inUI == 0 && r.closePending
	if closeGraph {
		r.closePending = false
	}
	r.life.Unlock()
	if closeGraph {
		r.closeGraph()
	}
}

func (r *Runner) closeGraph() {
	c := r.c
	defer removeGraphContext(weak.Make(c.graph))
	defer c.graph.Close()
	c.rootScope.dispose(c)
	c.deferredLayout = deferredLayoutState{}
	c.paintStateFree = nil
	c.foldedBuffers = nil
	for _, s := range c.states {
		if s.close != nil {
			s.close()
		}
	}
	clear(c.effectQueue)
	c.effectQueue = nil
}

func (r *Runner) wakeGraph() {
	if !r.buildingGraph.Load() {
		r.wakeSignals()
	}
}

func (r *Runner) wakeSignals() {
	if r.closed.Load() {
		return
	}
	r.sigPending.Store(true)
	if w := r.wakeWindow.Load(); w != nil && *w != nil {
		(*w).Invalidate()
	}
}

// List returns the display list in UI logical pixels (debugging, GPU hosts).
// FrameMetrics gives the parameters for rendering it.
func (r *Runner) List() *paint.List {
	// Software-rendered callers also use List to inspect absolute paint
	// coordinates. Keep that view while the CPU consumes retained layers.
	if r.cpu != nil {
		return &r.list
	}
	return r.renderList()
}

func (r *Runner) renderList() *paint.List {
	if r.scrollPaint.published != nil {
		return r.scrollPaint.published
	}
	return &r.list
}

// Frame processes queued input, rebuilds the UI and presents it.
func (r *Runner) Frame() error {
	r.checkThread()
	if !r.enterUI() {
		return nil
	}
	defer r.exitUI()
	if r.win == nil {
		return nil
	}
	started := wintrace.Stamp()
	inputAt := r.traceInput
	r.traceInput = 0
	c := r.c
	defer func() { clear(c.deferredLayout.resolved) }()
	c.fullPaint = false
	sigPending := r.sigPending.Swap(false)
	scheduled := r.schedPending.Swap(false)
	oldSize, oldRenderScale := c.size, r.renderScale
	oldSafe, oldKeyboard := c.safe.cur, c.kb.cur
	oldNow := c.now
	c.now = r.clock()
	c.beginPaintFrame(c.now != oldNow)
	c.paintFrameBegun = true
	windowSize := r.win.Size()
	deviceScale := r.win.Scale()
	if !(deviceScale > 0) {
		deviceScale = 1
	}
	oldScale := r.hitScale
	r.uiScale = r.requestedScale
	r.renderScale = deviceScale * r.uiScale
	c.size = geom.Size{W: windowSize.W / r.uiScale, H: windowSize.H / r.uiScale}
	if r.uiScale != oldScale {
		r.dmg.started = false
		// Keyboard avoidance uses the previous frame's field rectangles.
		c.kb.pending, c.kb.lastBottom = false, 0
	}
	r.updateSafeArea()
	r.updateKeyboardInset()
	r.editAware, c.ime.aware = c.ime.aware, 0
	// Idle frames keep the lazy fingerprint baseline. Input, explicit
	// invalidation and transition ticks can pay for a comparison.
	invalidated, animatingAtStart := r.invalidated.Swap(false), r.Animating()
	inferDamage := invalidated || animatingAtStart || sigPending
	oldWake := c.wakeAt
	c.useSchedule(scopeSchedule{})
	host, a11yOn := r.accessibilityOn()
	a11yChanged := c.a11yOn != a11yOn
	if !a11yOn && r.a11yTree != nil {
		r.a11yTree, c.a11yNodes, c.a11yParent = nil, nil, nil
	}
	c.a11yOn = a11yOn
	c.announce = c.announce[:0]
	c.beginDamage()
	c.updateEdges() // window_edges.go
	hadInput := len(r.queue) != 0
	inferDamage = inferDamage || hadInput
	had := r.processEvents()
	inferDamage = inferDamage || had
	buildAt := wintrace.Stamp()
	traceBuild := startuptrace.Enabled && !r.tracedBuild
	var buildStart time.Time
	if traceBuild || r.measureBuild {
		buildStart = time.Now()
	}
	loc := defaultLocaleNow()
	fullBuild := c.root == nil || invalidated || a11yChanged || c.Theme != c.envRoot.th ||
		c.envRoot.rtl != resolveRTL(DirAuto, nil) || r.lastLocale != loc
	fontRevision := fontrevision.Current()
	r.layoutFull = fullBuild || oldRenderScale != r.renderScale ||
		oldScale != r.uiScale || fontRevision != r.lastFontRevision
	c.inFullLayoutFrame = r.layoutFull
	defer func() { c.inFullLayoutFrame = false }()
	r.lastFontRevision = fontRevision
	r.lastLocale = loc
	r.beginPurityFrame(!fullBuild)
	if fullBuild {
		r.markAllDirty()
	} else {
		var changed inputReads
		if oldSize != c.size {
			changed |= readSize
		}
		if oldRenderScale != r.renderScale {
			changed |= readScale
		}
		if oldSafe != c.safe.cur {
			changed |= readSafeArea
		}
		if oldKeyboard != c.kb.cur || c.kb.pending {
			changed |= readKeyboard
		}
		c.dirtyReaders(changed)
		if scheduled {
			c.rootScope.dirtyWhenScheduled(c.now)
		}
	}
	built := false
	rounds := 0
	r.buildingGraph.Store(true)
	defer r.buildingGraph.Store(false)
	for pass := 0; pass < 3; pass++ {
		if !r.walkRound() {
			break
		}
		built = true
		rounds++
		if had {
			if len(c.roundScopes) == 0 {
				c.rootScope.obs.MarkDirty()
			} else {
				for _, scope := range c.roundScopes {
					scope.obs.MarkDirty()
				}
			}
		}
		had = false
		r.clearFrameInput()
	}
	r.buildingGraph.Store(false)
	if r.measureBuild {
		r.buildElapsed = time.Since(buildStart)
	}
	if c.graph.HasPendingWork() {
		r.wakeSignals()
	}
	if !built {
		r.clearFrameInput()
		if !scheduled {
			c.wakeAt = oldWake
		}
		c.ime.aware = r.editAware
		c.tabCap.next = c.tabCap.cur
		c.escClaim.next = c.escClaim.cur
		c.backNext = c.backClaimed
	}
	if built || scheduled || animatingAtStart || !oldWake.IsZero() {
		c.mergeScopeSchedules()
	}
	if oldScale != r.uiScale {
		// Queued events target the last painted frame. Reproject the
		// retained pointer for the new frame, even if it did not move.
		c.pointer = scalePoint(c.pointer, oldScale/r.uiScale)
	}
	r.applyKeyboardReveal()
	presented := false
	defer func() {
		for _, finish := range r.presentCallbacks {
			finish(presented)
		}
		clear(r.presentCallbacks)
		r.presentCallbacks = r.presentCallbacks[:0]
	}()
	r.videoTexture = false
	layoutAt := wintrace.Stamp()
	r.renderSize = c.size
	if r.uiScale != 1 {
		r.renderSize.W = renderExtent(windowSize.W*deviceScale, r.renderScale)
		r.renderSize.H = renderExtent(windowSize.H*deviceScale, r.renderScale)
	}
	retainer, canRetain := r.renderer.(interface {
		RetainDamageFreeFrame(geom.Size, float32, color.NRGBA) bool
	})
	var layoutNS, listNS int64
	listDone := layoutAt
	var dirty []image.Rectangle
	if !hadInput && !scheduled && !animatingAtStart && !traceBuild && sigPending &&
		oldSafe == c.safe.cur && oldKeyboard == c.kb.cur && oldSize == c.size &&
		r.tryPaintLeaf() {
		r.finishPurityFrame(rounds)
		if built {
			r.expireFrameState()
		}
		dirty = r.lastDirty
		listDone = wintrace.Stamp()
	} else {
		layoutNS, listNS = r.layoutAndPaintRounds(&rounds)
		r.preparePaintShadow()
		listDone = wintrace.Stamp()
		if traceBuild {
			r.tracedBuild = true
			startuptrace.End(buildStart, "ui.first_build")
		}
		if r.videoTexture {
			// Opt into paint fingerprints even when the only animation is
			// a new video generation. An empty hint permits a no-damage frame.
			r.list.Add(paint.Damage{})
			c.fp.frameFlags |= damageHints
		}
		r.measurePaintWork(true)
		r.recordAnimationLayers()
		r.damageScrollLayers()
		dirty = r.collectDamage(r.renderScale, inferDamage || canRetain)
		if c.fullPaint {
			r.paintBuffer.ops = r.list.Ops
		} else if c.repaintAll {
			r.paintBuffer.ops, r.paintBuffer.work = r.list.Ops, r.paintBuffer.ops
		} else {
			r.paintBuffer.ops = r.paintBuffer.commit(r.list.Ops, c.paintSubtrees.kept)
			r.list.Ops = r.paintBuffer.ops
		}
		r.measurePaintWork(false)
		r.checkPaintShadow(dirty)
		r.publishScrollLayers()
		r.lastDirty = dirty
		r.afterFrame()
	}
	if a11yOn {
		r.reportA11y(host)
	}
	renderAt := wintrace.Stamp()
	var err error
	damageFree := dirty != nil && len(dirty) == 0 && c.fp.frameReady &&
		c.fp.prevFlags&(damageUnsafe|damageCPUReplay) == 0
	if r.cpu != nil {
		if r.softwareFrame != nil && paintstate.UseCPUFrame(r.cpu, r.softwareFrame, r.renderSize, r.renderScale) {
			dirty, r.lastDirty, damageFree = nil, nil, false
		}
		// A full CPU replay can still supply the pixels for a partial
		// presentation, for example when a backdrop blur reads its source.
		retained := damageFree &&
			paintstate.RetainCPUFrame(r.cpu, r.renderSize, r.renderScale, r.list.Background)
		if !retained {
			_, err = r.cpu.RenderDamage(r.renderList(), r.renderSize, r.renderScale, dirty)
		}
	} else if !canRetain || !damageFree || r.dmg.declared ||
		!retainer.RetainDamageFreeFrame(r.renderSize, r.renderScale, r.list.Background) {
		// Inferred damage matching checks paint order and parent identity.
		// Declared damage on non-CPU backends does not require that proof.
		err = r.renderer.Render(r.List(), r.renderSize, r.renderScale)
	}
	presentAt := wintrace.Stamp()
	if err == nil {
		if r.cpu == nil {
			err = r.win.Present(nil)
		} else if dp, ok := r.win.(DamagePresenter); ok && dirty != nil {
			err = dp.PresentDamage(r.cpu.Image(), dirty)
		} else {
			err = r.win.Present(r.cpu.Image())
		}
	}
	if err != nil {
		r.dmg.started = false // this frame may not be on screen: next one is full
	}
	presented = err == nil
	if !r.closed.Load() {
		c.runEffects()
	}
	if wintrace.Enabled {
		wintrace.Log("runner runner=%p input=%d begin=%d build=%d layout=%d layout_ns=%d list_ns=%d list_done=%d render=%d present=%d end=%d ok=%t",
			r, inputAt, started, buildAt, layoutAt, layoutNS, listNS, listDone, renderAt, presentAt, wintrace.Stamp(), presented)
	}
	return err
}

// reportA11y builds the semantics tree of the frame just painted and
// sends the changes to the host.
func (r *Runner) reportA11y(host AccessibilityHost) {
	c := r.c
	t := c.buildA11yTree()
	if s := r.uiScale; s != 1 {
		t.Walk(func(n *a11y.Node, _ int) bool {
			b := n.Bounds
			n.Bounds = a11y.Rect{X: b.X * s, Y: b.Y * s, W: b.W * s, H: b.H * s}
			return true
		})
	}
	changed := a11y.Diff(r.a11yTree, t)
	focusMoved := r.a11yTree == nil || r.a11yTree.Focus != t.Focus
	r.a11yTree = t
	if host != nil && (len(changed) > 0 || focusMoved || len(t.Announcements) > 0) {
		r.a11yUpdates++
		host.AccessibilityUpdate(t, changed)
	}
}

func (r *Runner) clearFrameInput() {
	c := r.c
	clear(c.pressed)
	clear(c.clicked)
	clear(c.released)
	clear(c.releasePos)
	c.pressedAny = false
	c.ctxPressed = false
	clear(c.middlePressed)
	c.keys = c.keys[:0]
	c.shortcutBlurred = false
	c.frameKeys = c.frameKeys[:0]
	c.framePointers = c.framePointers[:0]
	c.keySeq++
	c.text = c.text[:0]
	clear(c.events)
	c.events = c.events[:0]
	c.escape = false
	c.ime.edits = c.ime.edits[:0]
	clear(c.setValues)
	c.actNow = c.actNow[:0]
	c.clearCapFrame()
	c.clearTouchFrame()
	c.hostBarAct = hostBarAct{}
}

func (r *Runner) processEvents() bool {
	c := r.c
	had := false
	for _, e := range r.queue {
		if _, touch := e.(input.TouchEvent); touch {
			had = true
			break
		}
	}
	r.queue = r.expandTouches(r.queue) // touch.go: route fingers, emulate the pointer
	r.queue = r.imeEdits(r.queue)      // textstate.go: TextEdit for widgets that know only keys
	for _, e := range r.queue {
		old := eventTargets{
			hot: c.hot, active: c.active, focus: c.focus, focusVisible: c.focusVisible,
			mods: c.pointerMods, keys: len(c.keys), pointer: c.pointer, pointerIn: c.pointerIn,
			captureLost: c.ptr.cap.lost, captureTaken: c.ptr.cap.takenBy,
		}
		r.processEvent(e)
		r.dirtyForEvent(e, old)
		switch ev := e.(type) {
		case input.WindowFocus:
		case input.Scroll:
			// Scroll offsets persist after the frame. Only a raw wheel
			// delta delivered to WheelFor needs an input-clearing build.
			had = had || c.wheel().pending
		case input.KeyEvent:
			had = had || ev.Key != input.KeyTab || old.keys != len(c.keys)
		case input.Pointer:
			had = had || (ev.Kind != input.Move && ev.Kind != input.Leave) || old.active != 0
		default:
			had = true
		}
	}
	r.queue = r.queue[:0]
	if len(r.actions) > 0 {
		had = true
		for _, a := range r.actions {
			oldFocus := c.focus
			c.applyAction(a)
			c.dirtyOwners(c.focus)
			if oldFocus != c.focus {
				c.dirtyOwners(oldFocus)
				c.dirtyReaders(readFocus)
			}
			c.rootScope.obs.MarkDirty()
		}
		r.actions = r.actions[:0]
	}
	return had
}

func (r *Runner) processEvent(e input.Event) {
	c := r.c
	switch ev := e.(type) {
	case input.Pointer:
		c.framePointers = append(c.framePointers, ev)
		c.pointerMods = ev.Mods
		c.pointer = ev.Pos
		c.pointerIn = ev.Kind != input.Leave
		c.updateHot()
		switch ev.Kind {
		case input.Press:
			if ev.Button == input.ButtonLeft && c.edges.hot != "" {
				// The window manager owns the press now (window_edges.go).
				c.edges.resizer.StartWindowResize(c.edges.hot)
				return
			}
			if ev.Button == input.ButtonMiddle && c.hot != 0 {
				if c.middlePressed == nil {
					c.middlePressed = make(map[ID]bool)
				}
				c.middlePressed[c.hot] = true
			}
			if ev.Button == input.ButtonRight {
				c.ctxPressed, c.ctxPos, c.ctxLayer = true, ev.Pos, c.topLayer
			}
			if ev.Button != input.ButtonLeft {
				return
			}
			c.active = c.hot
			c.pressPos = ev.Pos
			c.pressMods = ev.Mods
			c.pressedAny = true
			c.pressLayer = c.topLayer
			c.focusVisible = false
			if bar, ok := c.scrollbarAt(ev.Pos); ok {
				// The press grabs the scrollbar, not the widget under it.
				c.active = bar
				c.pressed[bar] = true
			} else if c.hot != 0 {
				c.pressed[c.hot] = true
			}
			c.capPress(ev.Pos, ev.Source) // pointer_capture.go
			if !c.focusOrder.Contains(c.hot) {
				c.focus = 0
			}
			n := ev.Clicks
			if n == 0 {
				if c.hot == c.lastClickID && c.now.Sub(c.lastClick) < 400*time.Millisecond {
					c.clickCount++
				} else {
					c.clickCount = 1
				}
				n = c.clickCount
			}
			c.clickCount = n
			c.lastClick, c.lastClickID = c.now, c.hot
		case input.Release:
			if ev.Button != input.ButtonLeft {
				return
			}
			taken := c.capRelease()
			if c.active != 0 {
				c.released[c.active] = true
				if c.releasePos == nil {
					c.releasePos = map[ID]geom.Point{}
				}
				c.releasePos[c.active] = ev.Pos
				if c.hot == c.active && !taken {
					c.clicked[c.active] = max(1, c.clickCount)
				}
			}
			c.active = 0
		case input.Move:
			c.capMove(ev.Pos)
		case input.Cancel:
			c.capCancel()
			c.active = 0
		}
	case input.Scroll:
		c.pointerMods = ev.Mods
		c.pointer, c.pointerIn = ev.Pos, true
		c.updateHot()
		r.applyScroll(ev)
	case input.KeyEvent:
		c.pointerMods = ev.Mods
		if ev.Key == input.KeyTab && c.tabCaptured(ev) {
			ev.Code = ev.Key
			c.keys = append(c.keys, ev) // tab_capture.go: the focused widget wants Tab
			c.events = append(c.events, ev)
			return
		}
		if ev.Key == input.KeyTab {
			if ev.Down {
				if id, ok := c.tabNext(c.focus, ev.Mods.Has(input.ModShift)); ok {
					c.focus = id
					c.focusVisible = true
				}
			}
			return
		}
		if ev.Down && ev.Key == input.KeyEscape {
			if ev.Code == 0 {
				ev.Code = ev.Key // a set Code stays: input.KeyBack marks the system Back
			}
			if c.escapeClaimed(ev) {
				c.tabCap.escaped = false // escape_claim.go: the widget took Esc, Tab stays captured
				c.keys = append(c.keys, ev)
				c.events = append(c.events, ev)
				return
			}
			c.tabEscaped() // the next Tab moves focus even out of a Tab-capturing widget
			c.escape = true
			if !c.backClaimedAway(ev) { // escape_claim.go: an Esc claimer sees no Back
				c.events = append(c.events, ev) // ordered stream only: Esc stays an overlay key
			}
			return
		}
		if !ev.Down && c.backClaimedAway(ev) {
			return // escape_claim.go: Back's press went to the overlays, so does its release
		}
		if ev.Down {
			c.tabCap.escaped = false
		}
		// Components match on Key; keypad duplicates (NumpadEnter,
		// Numpad0-9, ...) fold onto the main key so Enter submits and
		// digits type everywhere. Code keeps the physical key.
		if ev.Code == 0 {
			ev.Code = ev.Key
		}
		ev.Key = ev.Key.Base()
		c.keys = append(c.keys, ev)
		c.frameKeys = append(c.frameKeys, ev)
		c.events = append(c.events, ev)
	case input.TextInput:
		c.text = append(c.text, ev.Text)
		c.events = append(c.events, ev)
		c.composing = ""
	case input.Composition:
		c.composing = ev.Text
		c.composeCursor = ev.Cursor
		c.events = append(c.events, ev)
	case input.TextEdit, input.SelectionChange:
		c.ime.edits = append(c.ime.edits, ev)
		c.events = append(c.events, ev)
	case input.WindowFocus:
		if c.winBlurred == ev.Focused {
			c.dirtyReaders(readWindowFocus)
		}
		c.winBlurred = !ev.Focused
		c.shortcutBlurred = c.shortcutBlurred || !ev.Focused
		if !ev.Focused {
			c.capCancel()
			c.active = 0
		}
	}
}

func (c *Context) updateHot() {
	c.hot, c.topLayer = 0, 0
	c.edges.hot = ""
	if !c.pointerIn {
		return
	}
	if e := c.edgeAt(c.pointer); e != "" {
		c.edges.hot = e // the edge band covers everything (window_edges.go)
		return
	}
	for _, h := range c.hits {
		if h.rect.Contains(c.pointer) && h.layer > c.topLayer {
			c.topLayer = h.layer
		}
	}
	for i := len(c.hits) - 1; i >= 0; i-- {
		h := c.hits[i]
		if h.layer >= c.topLayer && h.rect.Contains(c.pointer) {
			c.hot = h.id
			return
		}
	}
}

func (r *Runner) build() {
	r.markAllDirty()
	r.walkRound()
}

func (r *Runner) resetBuild() {
	c := r.c
	c.hasScopeRegistrations = false
	clear(c.roundScopes)
	c.roundScopes = c.roundScopes[:0]
	if h := c.terminalFocus; h != nil {
		clear(h.handlers)
	}
	clear(c.terminalEvents)
	c.pass++
	c.stashShifts()
	c.overlays = c.overlays[:0]
	c.curOverlay = 0
	c.escNext = 0
	c.escPending = c.escPending[:0]
	c.backNext = false
	c.layer = 0
	c.shortcutCaptureNext = 0
	c.wantText = false
	c.ime.want = false
	c.ime.imagePaste = false
	c.traps = c.traps[:0]
	clear(c.semOver)
	c.deferred = c.deferred[:0]
	clear(c.layoutUpdates)
	c.layoutUpdates = c.layoutUpdates[:0]
	clear(c.layoutAfters)
	c.layoutAfters = c.layoutAfters[:0]
	clear(c.activations)
	c.activations = c.activations[:0]
}

func (r *Runner) buildRoot() {
	c := r.c
	s := c.rootScope
	s.schedule = scopeSchedule{}
	previousSchedule := c.takeSchedule()
	c.beginScope(s)
	c.resetRootEnv()
	c.root = c.takeNode(s.ns)
	c.resetNode(c.root)
	c.root.id = s.ns
	c.root.rs = s
	c.root.ln.Ref = c.root
	c.stampEnv(c.root)
	c.cur, c.scope = c.root, c.root.id
	r.page(c)
	c.finishScopeSchedule(s, previousSchedule, false)
	r.finishBuild()
}

func (r *Runner) finishBuild() {
	c := r.c
	c.useEnv(c.rootEnvPtr()) // global layers and layout start in the root scope
	i := 0
	runDeferred := func() {
		for ; i < len(c.deferred); i++ {
			c.deferred[i]()
		}
	}
	runDeferred()
	c.recording = nil
	renderGlobals(c)
	runDeferred() // work registered by widgets inside global layers
	c.checkShown()
}

func link(n *node) {
	n.ln.Children = n.ln.Children[:0]
	wrapMeasure(n) // nested-scope nodes measure in their own env (env.go)
	for _, k := range n.kids {
		link(k)
		n.ln.Children = append(n.ln.Children, &k.ln)
	}
}

// layoutAndPaint also returns the separate layout and display-list wall times
// when tracing. Overlay layout and paint interleave, so time each pass.
func (r *Runner) layoutAndPaint() (layoutNS, listNS int64) {
	return r.layoutAndPaintRounds(nil)
}

func (r *Runner) layoutAndPaintRounds(rounds *int) (layoutNS, listNS int64) {
	r.measurePaintWork(true)
	r.paintBuffer.copiedCommands = 0
	start := r.layoutStamp()
	c := r.c
	if !c.paintFrameBegun {
		c.beginPaintFrame(false)
	}
	c.paintFrameBegun = false
	c.frameSeq++
	r.beginScrollLayers()
	clear(r.animationNext)
	r.animationNext = r.animationNext[:0]
	r.animationRecordsVisited = 0
	c.fullPaint = r.chooseFullPaint()
	c.seedPaint = !c.fullPaint && r.paintNeedsSeed
	c.repaintAll = !c.fullPaint && !c.seedPaint && r.preferFullPaint()
	r.paintNeedsSeed = c.fullPaint
	c.beginPaintRectMap()
	clear(c.nextScrollRows)
	c.nextScrollRows = c.nextScrollRows[:0]
	c.paintSubtrees.begin(c.owner != nil)
	r.beginPaintShadow()
	// The last frame's ops stay with the fingerprints (damage_fp.go).
	if c.fullPaint {
		clear(c.fp.prev)
		c.fp.prev = c.fp.prev[:0]
		c.fp.ranges.store.discard(c.fp.ranges.store.root)
		c.fp.ranges.store.root = 0
		c.fp.fpBegin(nil)
		c.fp.frameReady = false
		clear(r.paintBuffer.ops)
		r.list.Ops = r.paintBuffer.ops[:0]
	} else {
		c.fp.fpBegin(r.paintBuffer.ops)
		if r.layoutFull && c.fp.previousLen() > 8 {
			// A full build visits the previous records again during drawing.
			// Resolve their ranks and offsets in one traversal.
			c.fp.ranges.store.indexPositions()
		}
		clear(r.paintBuffer.work)
		r.list.Ops = r.paintBuffer.work[:0]
	}
	r.list.Background = c.Theme.BgLayout
	r.list.RoundShapeBounds = c.Theme.RoundShapeBounds
	r.list.IconStyle = c.Theme.Icons
	clear(c.nextHits)
	c.nextHits = c.nextHits[:0]
	c.nextFocus = c.nextFocus[:0]
	r.measurePaintWork(false)
	layoutRoot := func() {
		arranged := c.solveFrameBox(c.root, c.size.W, c.size.H)
		if !c.checkingLayoutShadow() {
			c.paintSubtrees.rootArranged = c.paintSubtrees.rootArranged || arranged
		}
		c.runAfterLayout(c.root)
	}
	for {
		c.runLayoutUpdates()
		c.root.ln.Width, c.root.ln.Height = c.size.W, c.size.H
		c.linkTouched()
		r.flushLayoutDirty()
		if r.layoutFull {
			clear(c.layoutSubtrees)
		} else {
			c.syncLayoutSubtrees()
		}
		layoutRoot()
		if c.resolveDeferredQueries() && rounds != nil && *rounds < 3 {
			r.buildingGraph.Store(true)
			built := r.walkRound()
			r.buildingGraph.Store(false)
			if built {
				(*rounds)++
				c.mergeScopeSchedules()
				continue
			}
		}
		break
	}
	if rounds != nil {
		r.finishPurityFrame(*rounds)
		if c.graph.HasPendingWork() {
			r.wakeSignals()
		}
	}
	c.realizeUnsafeDeferredRows()
	c.compareLayoutShadow(c.root, layoutRoot)
	view := geom.Rect{W: c.size.W, H: c.size.H}
	c.contentSize = geom.Size{}
	for _, k := range c.root.kids {
		c.contentSize.W = max(c.contentSize.W, k.ln.Rect.Right()+k.ln.Margin.Right)
		c.contentSize.H = max(c.contentSize.H, k.ln.Rect.Bottom()+k.ln.Margin.Bottom)
	}
	r.measurePaintWork(true)
	if !c.fullPaint && !c.repaintAll {
		for n := range c.paintDeps {
			if c.paintVisualChanged(n) {
				c.markPaintDirty(n)
			}
		}
	}
	if c.fullPaint {
		if c.fullPaintObserver == nil {
			c.fullPaintObserver = c.graph.NewObserver(0, func() {})
		}
		c.fullPaintObserver.Run()
	}
	paintAt := r.layoutStamp()
	layoutNS = paintAt - start
	c.paintLayer(&r.list, c.root, view, 0)
	clear(c.nextOverlayLayer)
	for i, o := range c.overlays {
		c.nextOverlayLayer[o.root.id] = i + 1
		overlayAt := r.layoutStamp()
		listNS += overlayAt - paintAt
		r.measurePaintWork(false)
		layoutLayer := func() {
			c.layoutOverlay(o)
			c.runAfterLayout(o.root)
		}
		layoutLayer()
		c.compareLayoutShadow(o.root, layoutLayer)
		r.measurePaintWork(true)
		paintAt = r.layoutStamp()
		layoutNS += paintAt - overlayAt
		c.paintLayer(&r.list, o.root, view, i+1)
	}
	listNS += r.layoutStamp() - paintAt
	c.fp.paintEnd = c.paintCommandCount(&r.list)
	c.paintSubtrees.scrollProof = r.list.IconNote == nil && len(c.shifts) == 0
	c.scrollPaint = nil
	if !c.fullPaint {
		r.lastRecordedPaintNodes = c.fp.currentLen()
		c.finishPaintMaps()
		if c.fullPaintObserver != nil {
			c.fullPaintObserver.Dispose()
			c.fullPaintObserver = nil
		}
	}
	r.notePaintReuse()
	if r.measureLayout != nil {
		*r.measureLayout += layoutNS
	}
	r.measurePaintWork(false)
	return layoutNS, listNS
}

func (r *Runner) measurePaintWork(start bool) {
	if observe := r.observePaintWork; observe != nil {
		observe(start)
	}
}

func (r *Runner) layoutStamp() int64 {
	if r.measureLayout != nil {
		return time.Now().UnixNano()
	}
	return wintrace.Stamp()
}

func (c *Context) paintChild(l *paint.List, n *node, ox, oy float32, clip geom.Rect, layer int) {
	if n.ln.Deferred() {
		box := n.ln.Rect.Offset(ox, oy)
		if !box.Intersect(clip).Empty() || n.xf != nil || n.paintOffset() != nil || !c.deferredLayoutAllowed() {
			n.ln.RealizeDeferred()
			c.markPaintDirty(n)
		}
	}
	if !c.repaintAll && !c.inFullLayoutFrame && n.paintBranch != c.paintEpoch && n.xf == nil && n.paintOffset() == nil && n.opacity == 0 {
		box := n.ln.Rect
		r := geom.R(box.X+ox, box.Y+oy, box.W, box.H)
		geometry := paintGeometry{r, clip, c.paintTransform(), c.paintOpacity, layer, true}
		if geometry.equal(n.paintGeometry()) && c.retainPaintSubtree(l, n) {
			return
		}
	}
	c.paintNode(l, n, ox, oy, clip, layer)
}

func (c *Context) paintNode(l *paint.List, n *node, ox, oy float32, clip geom.Rect, layer int) {
	if c.fullPaint {
		c.paintFullNode(l, n, ox, oy, clip, layer, c.parentPaintOwner(n))
		return
	}
	if c.seedPaint {
		c.resolvePaintKey(n)
	}
	c.paintSubtrees.visited++
	if e := n.env; e != nil && e != c.env {
		// Paint (and the subtree) in the scope the node was built in.
		prev, prevTh := c.enterEnv(e)
		defer c.leaveEnv(prev, prevTh)
		if c.Theme != prevTh {
			prevStyle := l.IconStyle
			l.IconStyle = c.Theme.Icons
			defer func() { l.IconStyle = prevStyle }()
		}
	}
	rr := n.ln.Rect
	r := geom.Rect{X: rr.X + ox, Y: rr.Y + oy, W: rr.W, H: rr.H}
	if offset := n.paintOffset(); offset != nil {
		r.Y += offset()
	}
	n.abs = r
	if r := c.runner; r != nil && (n.xf != nil || n.opacity > 0 || len(r.animLayers) != 0 && r.animLayers[n.id].frame != 0) {
		r.animationNext = append(r.animationNext, n)
	}
	if n.xf != nil {
		c.recordPaintOwner(n)
		if c.paintTransformed(l, n, r, ox, oy, clip, layer) {
			return
		}
	}
	paintInputChanged, oldGeometry := n.paintDirty, n.paintGeometry()
	c.updatePaintGeometry(n, r, clip, layer)
	if !c.repaintAll && c.retainPaintSubtree(l, n) {
		return
	}
	span := c.paintSpanStart()
	c.recordPaintOwner(n)
	c.setPaintRect(n.id, c.screenRect(r))
	vis := r.Intersect(clip)
	if vis.Empty() && !n.ln.Absolute {
		// Not painted, but the subtree's boxes are still recorded: the
		// semantics tree is built from them, so content nested inside a
		// box scrolled or clipped out of view stays reachable (Offscreen)
		// for screen readers, not only the box's direct children.
		c.paintSubtrees.cullSafe = true
		c.recordRects(n, r)
		if c.keepFocusIn > 0 {
			c.keepFocusables(n, layer)
		} else if len(n.kids) == 0 && n.scroll == nil && n.xf == nil && n.paintOffset() == nil {
			// A clipped leaf still has semantic geometry and an owner.
			// Keep them as a range even though it emitted no commands.
			at := int32(c.paintCommandCount(l))
			i := c.fpOpen(n, r, clip, int(at))
			rec := c.fp.freshRecord(i)
			rec.a1, rec.b0, rec.b1 = at, at, at
			rec.rect, rec.culled = c.screenRect(r), true
			rec.subtree = c.closePaintSpan(span, n, rec)
		}
		return
	}
	if n.keepFocus {
		c.keepFocusIn++
		defer func() { c.keepFocusIn-- }()
	}
	n.layoutDeferredRoot = false
	n.drawn, n.scr = c.frameSeq, c.screenRect(r)
	region := c.openRegion(n, vis, layer) // touch / takeover declarations (pointer_capture.go)
	var last fpNode
	var retained bool
	if !c.repaintAll {
		last, retained = c.priorPaint(n, l, n.retainedPaint())
		if !retained && l.IconNote == nil {
			last, retained = c.priorAnimationPaint(n, r, clip, oldGeometry, paintInputChanged)
		}
	}
	fi := c.fpOpen(n, r, clip, c.paintCommandCount(l))
	if n.opacity > 0 {
		l.Opacity(n.opacity)
	}
	decl := len(c.damage) + len(c.shifts)
	translated := false
	if retained {
		c.appendRetainedPre(l, last)
	} else {
		translated = !c.repaintAll && c.reuseTranslatedPaint(n, l, r, false, paintInputChanged)
		if !translated {
			c.runPaint(n, l, r, vis)
		}
	}
	if c.runner != nil && c.runner.observeScrollPainter != nil && c.scrollPaint != nil && c.scrollPaint.current >= 0 {
		c.runner.observeScrollPainter(n, retained || translated)
	}
	self := len(c.damage)+len(c.shifts) != decl
	if n.hit {
		c.nextHits = append(c.nextHits, hit{id: n.id, label: n.label, rect: c.screenRect(vis), layer: layer, cursor: n.cursor, blocks: n.blocks})
		if n.focus {
			c.nextFocus = append(c.nextFocus, focusEntry{id: n.id, layer: layer, tab: !n.noTab})
		}
	}
	childClip := clip
	clipped := n.clip || n.scroll != nil
	if clipped {
		l.Clip(r, n.radii)
		childClip = vis
	}
	var sx, sy float32
	if s := n.scroll; s != nil {
		c.recordPaintScrollInput(s)
		s.kbPad = c.keyboardPad(c.screenRect(r)) // keyboard.go
		sx, sy = s.frame(r.Size(), n.ln.Content)
		c.paintSubtrees.scrollInputs = append(c.paintSubtrees.scrollInputs, retainedScrollInput{culledScrollInput{s, s.off, s.base, s.extent, s.kbPad}, n})
		sv := c.screenRect(vis)
		c.nextHits = append(c.nextHits, hit{id: n.id ^ scrollTag, rect: sv, layer: layer})
		c.scrollTargets = append(c.scrollTargets, scrollTarget{id: n.id, rect: sv, layer: layer, s: s, from: c.nextHitCount() - 1})
	}
	ti := len(c.scrollTargets) - 1
	c.fp.freshRecord(fi).a1 = int32(c.paintCommandCount(l))
	parent := c.fp.parent
	c.fp.parent = fi
	oldOpacity := c.paintOpacity
	if n.opacity > 0 {
		if oldOpacity == 0 {
			c.paintOpacity = n.opacity
		} else {
			c.paintOpacity *= n.opacity
		}
	}
	scrollLayer := c.openScrollLayer(l, n, childClip, geom.Pt(r.X-sx, r.Y-sy))
	if scrollLayer >= 0 {
		sx, sy = c.positionScrollLayer(scrollLayer, r, sx, sy)
	}
	if n == c.root {
		c.paintRootChildren(l, n, r.X-sx, r.Y-sy, childClip, layer)
	} else if n.parent != nil && n.parent.scroll != nil && n.scroll == nil && len(n.kids) > 32 && c.paintSubtrees.scrollTail.root == nil && scrollLayer < 0 {
		s := &c.paintSubtrees
		c.paintChildrenWithTail(l, n, r.X-sx, r.Y-sy, childClip, layer, &s.scrollTail, &s.previousScrollTail, s.scrollTailDirty, n.ln.TakeArrangement())
	} else {
		origin := geom.Pt(r.X-sx, r.Y-sy)
		for _, k := range c.scrollPaintRows(n, scrollLayer, origin, childClip) {
			c.paintChild(l, k, origin.X, origin.Y, childClip, layer)
		}
	}
	c.closeScrollLayer(l, scrollLayer)
	c.paintOpacity = oldOpacity
	c.fp.parent = parent
	c.fp.freshRecord(fi).b0 = int32(c.paintCommandCount(l))
	if n.scroll != nil {
		c.scrollTargets[ti].to = c.nextHitCount()
	}
	c.closeRegion(region)
	if clipped {
		l.Pop()
	}
	if n.over != nil {
		decl = len(c.damage) + len(c.shifts)
		if retained {
			c.appendRetainedOver(l, last)
		} else {
			if c.repaintAll || !c.reuseTranslatedPaint(n, l, r, true, paintInputChanged) {
				c.runPaintOver(n, l, r)
			}
		}
		self = self || len(c.damage)+len(c.shifts) != decl
	}
	if n.opacity > 0 {
		l.Pop()
	}
	fr := c.fp.freshRecord(fi)
	fr.b1, fr.self = int32(c.paintCommandCount(l)), self || c.shadowPaintDeclared(n)
	if deps := c.paintDeps[n]; deps != nil {
		fr.paintEffects = deps.effect || deps.input&^paintStateReads != 0
	}
	c.fp.classifyNode(fi, c.paintCommands(l.Ops))
	fr.subtree = c.closePaintSpan(span, n, fr)
}

// paintTransformed paints a node that carries a transform: the subtree is
// drawn through the matrix with its clip kept in the subtree's own
// (untransformed) space and conservatively widened, while hit rects and
// Rect report screen-space bounding boxes. It returns false when the
// transform is the identity (paint normally).
func (c *Context) paintTransformed(l *paint.List, n *node, r geom.Rect, ox, oy float32, clip geom.Rect, layer int) bool {
	xf := n.xf(r)
	c.paintSubtrees.transforms = append(c.paintSubtrees.transforms, retainedTransformInput{n, r, xf})
	if xf.IsIdentity() {
		return false
	}
	inv, ok := xf.Invert()
	if !ok {
		return true // collapsed to nothing: neither visible nor hittable
	}
	prevXf, prevOn := c.paintXf, c.paintXfOn
	if prevOn {
		c.paintXf = prevXf.Mul(xf)
	} else {
		c.paintXf, c.paintXfOn = xf, true
	}
	l.Transform(xf)
	f := n.xf
	n.xf = nil
	c.paintNode(l, n, ox, oy, inv.Bounds(clip), layer)
	n.xf = f
	l.Pop()
	c.paintXf, c.paintXfOn = prevXf, prevOn
	return true
}

// screenRect maps a rect in the space being painted to its screen-space
// bounding box (identity outside transformed subtrees).
func (c *Context) screenRect(r geom.Rect) geom.Rect {
	if !c.paintXfOn {
		return r
	}
	return c.paintXf.Bounds(r)
}

// keepFocusables adds the focusable nodes of n's subtree, clipped out of
// view inside a keepFocus node, to the next focus order (no hit areas:
// the pointer cannot reach them), as paintNode would if they were seen.
func (c *Context) keepFocusables(n *node, layer int) {
	if n.hit && n.focus {
		c.nextFocus = append(c.nextFocus, focusEntry{id: n.id, layer: layer, tab: !n.noTab})
	}
	for _, k := range n.kids {
		c.keepFocusables(k, layer)
	}
}

// recordRects records the screen boxes of n's descendants (n's own box r
// is recorded by the caller) without painting them, hit testing them or
// touching scroll state, for a subtree that paint culls because it lies
// outside the clip. Child positions follow paintNode: scroll containers
// shift their children by the current offset (scrollState.shift, which
// does not clamp or record it) and transforms map through the matrix.
func (c *Context) recordRects(n *node, r geom.Rect) {
	if n.ln.Deferred() || n.layoutDeferredRoot {
		// An out-of-frame query can resolve layout while the retained
		// culled tail is still using the deferred rectangle index.
		if !n.layoutRequired && c.deferredLayoutAllowed() && deferredScrollAncestors(n.parent) && deferredPlainTree(n) {
			c.indexDeferredRects(n)
			return
		}
		n.ln.RealizeDeferred()
	}
	n.layoutDeferredRoot = false
	var sx, sy float32
	if s := n.scroll; s != nil {
		if !c.fullPaint {
			c.paintSubtrees.cullScrolls = append(c.paintSubtrees.cullScrolls, culledScrollInput{s, s.off, s.base, s.extent, s.kbPad})
		}
		sx, sy = s.shift(r.Size(), n.ln.Content)
	}
	for _, k := range n.kids {
		kr := k.ln.Rect
		kr = geom.Rect{X: kr.X + r.X - sx, Y: kr.Y + r.Y - sy, W: kr.W, H: kr.H}
		if offset := k.paintOffset(); offset != nil {
			kr.Y += offset()
		}
		k.abs = kr
		if k.xf != nil {
			c.paintSubtrees.cullSafe = false
			if xf := k.xf(kr); !xf.IsIdentity() {
				if _, ok := xf.Invert(); !ok {
					continue // collapsed: paint skips it too
				}
				prevXf, prevOn := c.paintXf, c.paintXfOn
				if prevOn {
					c.paintXf = prevXf.Mul(xf)
				} else {
					c.paintXf, c.paintXfOn = xf, true
				}
				c.setPaintRect(k.id, c.screenRect(kr))
				c.recordRects(k, kr)
				c.paintXf, c.paintXfOn = prevXf, prevOn
				continue
			}
		}
		c.setPaintRect(k.id, c.screenRect(kr))
		c.recordRects(k, kr)
	}
}

func (r *Runner) afterFrame() {
	c := r.c
	r.hitScale = r.uiScale
	r.measurePaintWork(true)
	if c.fullPaint {
		c.hits, c.nextHits = c.nextHits, c.hits[:0]
		c.focusList, c.nextFocus = c.nextFocus, c.focusList[:0]
	} else {
		c.hits = spliceArtifacts(c.hits, c.nextHits, c.paintSubtrees.hitRanges)
		c.focusList = spliceArtifacts(c.focusList, c.nextFocus, c.paintSubtrees.focusRanges)
	}
	if c.seedPaint {
		clear(c.rects)
	}
	c.rects, c.nextRects = c.nextRects, c.rects
	c.scrollRows, c.nextScrollRows = c.nextScrollRows, c.scrollRows
	c.focusOrder = c.focusList
	c.prevScroll, c.scrollTargets = c.scrollTargets, c.prevScroll[:0]
	c.overlayLayer, c.nextOverlayLayer = c.nextOverlayLayer, c.overlayLayer
	c.swapRegions()
	r.measurePaintWork(false)
	c.tabCap.cur, c.tabCap.next = c.tabCap.next, 0       // tab_capture.go
	c.escClaim.cur, c.escClaim.next = c.escClaim.next, 0 // escape_claim.go
	for _, id := range c.escPending {
		if l, ok := c.overlayLayer[id]; ok && l > c.escNext {
			c.escNext = l
		}
	}
	c.escTop = c.escNext
	r.updateBack() // back.go
	oldFocus := c.focus
	focusChanged := c.updateFocus()

	if c.focus != 0 && !c.focusOrder.Contains(c.focus) {
		c.focus = 0
	}
	if h := c.terminalFocus; h != nil {
		focused := c.focus
		if !c.WindowFocused() {
			focused = 0
		}
		h.dispatch(focused)
	}
	oldHot := c.hot
	c.updateHot()
	followup := c.dirtyHoverReaders()
	if focusChanged || c.focus != oldFocus {
		followup = c.dirtyVisualNodes(nodeFocus, oldFocus, c.focus) || followup
		followup = c.dirtyVisualNodes(nodeFocusVisible, oldFocus, c.focus) || followup
		followup = c.dirtyFocusWithinReaders() || followup
		followup = c.dirtyReaders(readFocus) || followup
	}
	if c.hot != oldHot {
		followup = c.dirtyVisualNodes(nodePress, c.active, c.active) || followup
		followup = c.dirtyReaders(readHot) || followup
		// The pointer is now over a different node in the new layout.
		c.transitioning = true
	}
	if followup {
		r.wakeSignals()
		c.transitioning = true
	}
	// Cursor.
	cur := input.CursorDefault
	for i := len(c.hits) - 1; i >= 0; i-- {
		h := c.hits[i]
		if h.id == c.hot {
			cur = h.cursor
			break
		}
	}
	if c.edges.hot != "" {
		cur = edgeCursor(c.edges.hot)
	}
	if cur != r.lastCur {
		r.win.SetCursor(cur)
		r.lastCur = cur
	}
	r.sendShortcutCapture()
	r.sendTextInput() // textstate.go
	r.checkKeyboard() // keyboard.go
	r.expireFrameState()
	if r.Animating() {
		r.schedPending.Store(true)
		r.win.InvalidateAt(c.now.Add(16 * time.Millisecond))
	} else if !c.wakeAt.IsZero() {
		r.schedPending.Store(true)
		r.win.InvalidateAt(c.wakeAt)
	}
}

func (r *Runner) expireFrameState() {
	c := r.c
	// GC retained state.
	for k, s := range c.states {
		if scopeStateExpired(c.pass, s.seen, s.owner, s.seenRun) {
			if s.close != nil {
				s.close()
			}
			delete(c.states, k)
		}
	}
	for k, a := range c.anims {
		if scopeStateExpired(c.pass, a.seen, a.owner, a.seenRun) {
			delete(c.anims, k)
		}
	}
}

func scopeStateExpired(pass, seen uint64, owner *rscope, seenRun uint64) bool {
	if owner == nil || owner.parent == nil {
		return pass-seen > 300
	}
	return owner.disposed || owner.runs-seenRun > 300
}

// Animating reports whether the last frame had running transitions.
func (r *Runner) Animating() bool { return r.c.animating || r.c.transitioning }

// NextWake returns the requested wake time (zero if none).
func (r *Runner) NextWake() time.Time { return r.c.wakeAt }

// Composing reports whether an input method is composing (a non-empty
// input.Composition has not been committed or cancelled yet) as of the
// latest frame. A host whose main thread decides on keys without the UI
// thread (window shortcuts) reads it after Frame.
//
// Experimental: used by the platform host (uihost).
func (r *Runner) Composing() bool { return r.c.composing != "" }

// DragRegions returns the parts of the window, in window logical pixels,
// where a primary-button press in the latest frame lands on a self-drawn
// TitleBar's drag area (not on a control inside it or on anything drawn
// above it) and so would move the window. Only title bars that act on the
// runner's own window (no TitleBarW.Frame, not Manual) count, and the list
// is empty while any layer (Overlay) is open, since a press then may
// first have to close it. Call it after Frame; it allocates a new slice.
//
// Experimental: used by the platform host (uihost), which may start the
// move itself on the main thread.
func (r *Runner) DragRegions() []geom.Rect {
	c := r.c
	if c.dragBars.pass != c.pass || len(c.dragBars.nodes) == 0 || len(c.overlays) > 0 {
		return nil
	}
	var out []geom.Rect
	for _, n := range c.dragBars.nodes {
		at := -1
		for i := range c.hits {
			if c.hits[i].id == n.id {
				at = i
				break
			}
		}
		if at < 0 || c.hits[at].rect.Empty() {
			continue
		}
		parts := []geom.Rect{c.hits[at].rect}
		for _, h := range c.hits[at+1:] { // hit last wins: everything after covers the bar
			parts = subtractRect(parts, h.rect)
			if len(parts) == 0 {
				break
			}
		}
		for _, band := range c.edgeBands() { // the edges resize instead (window_edges.go)
			parts = subtractRect(parts, band)
		}
		for _, part := range parts {
			out = append(out, scaleRect(part, r.hitScale))
		}
	}
	return out
}

// subtractRect returns rs with cut taken out of each rectangle, split
// into up to four rectangles each.
func subtractRect(rs []geom.Rect, cut geom.Rect) []geom.Rect {
	if cut.Empty() {
		return rs
	}
	out := rs[:0:0]
	for _, r := range rs {
		in := r.Intersect(cut)
		if in.Empty() {
			out = append(out, r)
			continue
		}
		add := func(x geom.Rect) {
			if !x.Empty() {
				out = append(out, x)
			}
		}
		add(geom.Rect{X: r.X, Y: r.Y, W: r.W, H: in.Y - r.Y})                       // above
		add(geom.Rect{X: r.X, Y: in.Bottom(), W: r.W, H: r.Bottom() - in.Bottom()}) // below
		add(geom.Rect{X: r.X, Y: in.Y, W: in.X - r.X, H: in.H})                     // left
		add(geom.Rect{X: in.Right(), Y: in.Y, W: r.Right() - in.Right(), H: in.H})  // right
	}
	return out
}

// TitleBarActed tells the runner that the host itself performed act
// (WindowActionMaximize or WindowActionRestore) for a double click at p on
// a TitleBar's drag area (see DragRegions): the next frame's
// TitleBarW.Action of the bar under p reports act without performing it
// again. UI thread; it does not request a frame.
//
// Experimental: used by the platform host (uihost).
func (r *Runner) TitleBarActed(p geom.Point, act WindowAction) {
	r.checkThread()
	r.c.hostBarAct = hostBarAct{pos: scalePoint(p, 1/r.hitScale), act: act}
}
