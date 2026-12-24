package ui

import (
	"fmt"
	"hash/maphash"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/internal/flexbox"
	"github.com/tangoui/tango/ui/internal/reactive"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

// ID identifies a widget across frames. IDs derive from the parent scope,
// the widget kind, its label and its occurrence count; wrap dynamic lists in
// Key to make identity independent of position.
type ID uint64

var seed = maphash.MakeSeed()

func hashID(parts ...any) ID {
	var h maphash.Hash
	h.SetSeed(seed)
	for _, p := range parts {
		switch v := p.(type) {
		case string:
			h.WriteString(v)
		case ID:
			var b [8]byte
			for i := range b {
				b[i] = byte(v >> (8 * i))
			}
			h.Write(b[:])
		case int:
			var b [8]byte
			for i := range b {
				b[i] = byte(uint64(v) >> (8 * i))
			}
			h.Write(b[:])
		default:
			h.WriteString(fmt.Sprint(v))
		}
		h.WriteByte(0)
	}
	return ID(h.Sum64())
}

// PaintFunc draws a node; r is the node's absolute rectangle.
type PaintFunc func(l *paint.List, r geom.Rect)

type node struct {
	ln                        flexbox.Node
	id                        ID
	kind                      string
	idLabel                   string
	label                     string
	parentID                  ID
	ordinal                   int
	parent                    *node
	kids                      []*node
	rs                        *rscope
	slots                     []*scopeSlot
	paint                     PaintFunc
	paintLabel                bool
	translationInvariantPaint bool
	cold                      *nodeCold

	layoutLinked       bool
	layoutDeferredRoot bool
	layoutRequired     bool
	measureWrapped     bool
	layoutTouchIndex   int // one-based index into Context.layoutTouchInputs while pending
	measureKey         any
	paintKey           any
	paintDirty         bool
	paintState         *nodePaintState
	paintBranch        uint64
	measureFunc        func(float32, float32) geom.Size
	measureWrapper     func(float32, float32) geom.Size
	measureEnv         *env
	// paintClipped receives the visible part of the node in the same
	// coordinate space as its full rect.
	paintClipped func(*paint.List, geom.Rect, geom.Rect)
	over         PaintFunc
	hit          bool
	cursor       input.Cursor
	focus        bool
	clip         bool
	radii        geom.Radii
	scroll       *scrollState
	opacity      float32                       // 0 = opaque
	xf           func(r geom.Rect) geom.Affine // subtree transform (absolute coordinates); nil = none
	abs          geom.Rect
	blocks       bool // swallow pointer for lower layers (panels, masks)
	disabled     bool
	ownKeys      bool // widget handles Enter/Space itself (no implicit click)
	noTab        bool // focusable by pointer only; Tab skips it
	// keepFocus keeps the focusable nodes of the subtree in the focus
	// order while it is clipped out of view (a virtual table's edited row
	// scrolled away keeps its editor focused and Tab-reachable). So inside
	// such a subtree, being in focusOrder does not mean painted: code that
	// uses focusOrder.Contains as "drawn" must not rely on it there.
	keepFocus bool

	// Accessibility (a11y_tree.go). Plain field stores so annotating costs
	// nothing when no tree is built.
	role     a11y.Role  // semantic role; RoleNone = flattened into the parent
	aName    string     // accessible name when aNameSet (else label)
	aNameSet bool       //
	aState   a11y.State // states known at build time
	aFill    semFiller  // completes the node while the tree is built
	aTarget  ID         // node that receives Press/Expand/Collapse (0 = itself)
	aHidden  bool       // subtree not exposed (decorative, duplicated content)
	aKbd     bool       // keyboard equivalent provided elsewhere (Audit)
	aScroll  bool       // scrolls its content itself (Box.A11yScroller)

	// Redraw hints (damage.go): pass in which paintNode reached the node
	// unculled, and its screen-space bounding box in that pass.
	drawn uint64
	scr   geom.Rect

	ptr ptrFlags // touch / pointer-takeover declarations (pointer_capture.go)

	boxWidget   *Box
	labelWidget *Label
	bindings    *propertyBinding

	env *env // configuration scope the node was built in (env.go); nil = inherit while painting
}

// nodeCold contains fields used by a small subset of widgets or only by
// development-time paint audits. Keeping them out of node reduces the hot
// allocation retained by every widget while preserving stable node pointers.
type nodeCold struct {
	translationChecked translationChecks
	paintOffsetY       func() float32 // dynamic placement in the parent coordinate space
	buttonWidget       *ButtonW
}

func (n *node) coldBlock() *nodeCold {
	if n.cold == nil {
		n.cold = new(nodeCold)
	}
	return n.cold
}

func (n *node) paintOffset() func() float32 {
	if n.cold == nil {
		return nil
	}
	return n.cold.paintOffsetY
}

type hit struct {
	id     ID
	label  string
	rect   geom.Rect
	layer  int
	cursor input.Cursor
	blocks bool
}

type stateEntry struct {
	close   func()
	v       any
	seen    uint64
	owner   *rscope
	seenRun uint64
}

// Context is passed to page functions; it builds the frame's widget tree
// and answers interaction queries. It is only valid on the UI goroutine
// during a frame.
type Context struct {
	propertySite propertyBindingSite
	scrollPaint  *scrollLayerFrame
	_            [0]func()

	Theme *theme.Theme

	win      Window
	runner   *Runner // owner, for the thread check (nil for bare test contexts)
	now      time.Time
	pass     uint64
	frameSeq uint64
	size     geom.Size
	noAnim   bool
	running  bool
	// noBlur: the renderer does not draw paint.BackdropBlur (see
	// rendererBlurs); frosted surfaces fall back to opaque ones.
	noBlur     bool
	imageCache imageInvalidator // optional renderer cache capability

	graph                 *reactive.Graph
	widgetSlices          widgetSliceReads
	signalCapture         *map[any]signalVersionRead
	rs                    *rscope
	rootScope             *rscope
	buildHost             *node
	keyHost               *node
	buildAt               int
	layoutTouchInputs     []layoutTouch
	layoutTouchStyles     []flexbox.Style
	inFullLayoutFrame     bool
	measuring             *node
	layoutMeasures        map[*node]*layoutMeasureDeps
	layoutMeasureNodes    map[*reactive.Observer]bool
	layoutOverlayRoots    []*node
	deferredLayout        deferredLayoutState
	ranScopes             []*rscope
	roundScopes           []*rscope
	recording             *scopeLog
	foldedBuffers         []foldedClosureBuffers
	scopeMountStats       *scopeMountStats // enabled by recomposition tests
	renderingGlobals      bool
	hasScopeRegistrations bool
	effects               map[*reactive.Observer]*effectHook
	effectQueue           []*effectHook
	owner                 map[ID]*rscope
	inputReaders          [inputReadCount]map[*rscope]struct{}
	nodeReaders           [visualReadCount]map[ID]visualReaders
	// visualReadTrace is an optional per-runner probe for gallery tests.
	visualReadTrace func(scope any, run uint64, id ID, read uint32, dirty bool)
	root            *node
	cur             *node
	avatarOverflow  *avatarGroupOverflow
	pairW           map[text.Style]*pairWidths // label width estimates by style (text_estimate.go)
	scope           ID
	counters        map[ID]int
	overlays        []*overlay
	layer           int
	globalLayers    [globalLayerCount]func(*Context)

	states map[ID]*stateEntry
	anims  map[animKey]*anim

	// Interaction, evaluated against the previous frame's hits.
	hits, nextHits             []hit
	rects                      map[ID]geom.Rect
	nextRects                  map[ID]geom.Rect
	scrollRows, nextScrollRows []scrollRowView
	pointer                    geom.Point
	pointerIn                  bool
	hot                        ID
	topLayer                   int
	active                     ID
	pressPos                   geom.Point
	pressMods                  input.Modifiers // modifiers held at the last primary press
	pointerMods                input.Modifiers // modifiers of the latest pointer or key event (PointerMods)
	pressed                    map[ID]bool
	clicked                    map[ID]int
	released                   map[ID]bool
	releasePos                 map[ID]geom.Point // position of each primary release this frame (ReleasePos)
	pressedAny                 bool
	lastClick                  time.Time
	lastClickID                ID
	clickCount                 int
	tabCap                     tabCapture    // CaptureTab declarations (tab_capture.go)
	escClaim                   escapeClaim   // ClaimEscape declarations (escape_claim.go)
	events                     []input.Event // ordered key / text / composition events of this frame (events_for.go)
	terminalEvents             map[ID]func(input.Event) bool
	terminalFocus              *terminalFocusHooks
	winBlurred                 bool     // the window lost key focus (WindowFocused)
	dir                        dirState // resolved layout direction of the current scope (direction.go)
	env                        *env     // current configuration scope (env.go); swapped during paint / measure
	envRoot                    env      // the window's root scope, refreshed every build
	focus                      ID
	focusVisible               bool
	focusOrder                 focusEntries
	keepFocusIn                int // paintNode depth inside keepFocus nodes
	keys                       []input.KeyEvent
	// frameKeys are the key events of this frame, never consumed (KeysFor
	// empties keys): for window-wide shortcuts handled by widgets built
	// after the focused one (Menubar's Alt / F10). keySeq counts the
	// frames that delivered input, so a handler reading frameKeys can
	// skip the rebuilds of the same frame.
	frameKeys []input.KeyEvent
	// framePointers holds the frame's pointer events in arrival order
	// (PointerEvents).
	framePointers []input.Pointer
	keySeq        uint64
	text          []string
	compose       *input.Composition
	composing     string
	composeCursor int
	escape        bool
	scrollQ       []input.Scroll

	shortcutCapture, shortcutCaptureNext ID   // shortcut recorder owner (shortcut_capture.go)
	shortcutBlurred                      bool // a WindowFocus(false) arrived in this frame, even if followed by true

	wantText    bool
	textCaret   geom.Rect
	cursorShape input.Cursor

	animating      bool // another frame is needed for work outside Anim/AnimFrom
	transitioning  bool // an Anim/AnimFrom value is still moving
	wakeAt         time.Time
	wakeAtDamaged  time.Time
	disabledDepth  int
	deferred       []func()
	layoutUpdates  []func()
	layoutAfters   []layoutAfter
	layoutSubtrees map[*node]*layoutSubtree
	layoutShadow   layoutShadow
	activations    []activationReader
	inlineAssembly int
	unshown        []unshown        // Show builders of this pass (showcheck.go)
	shownSites     map[uintptr]bool // call sites already reported
	contentSize    geom.Size
	itemStatus     string // validation status of the enclosing FormItem
	scrollTargets  []scrollTarget
	prevScroll     []scrollTarget

	// Layer stack (see layers.go).
	curOverlay       ID         // overlay whose content is being built (0 = page)
	overlayLayer     map[ID]int // overlay root -> layer, last painted frame
	nextOverlayLayer map[ID]int
	escTop, escNext  int         // highest layer listening for Escape: last frame / this build
	escPending       []ID        // Escape listeners whose panel had no layer yet
	backClaimed      bool        // ClaimBack in the last frame (back.go)
	backNext         bool        // ClaimBack in this build
	pressLayer       int         // layer under the pointer when it went down this frame
	middlePressed    map[ID]bool // middle-button presses on visible hit targets
	ctxPressed       bool        // secondary-button press this frame
	ctxPos           geom.Point
	ctxLayer         int

	// Paint-time transform of the subtree being painted (see paintNode).
	paintXf           geom.Affine
	paintXfOn         bool
	paintOpacity      float32
	painting          *node
	paintDeps         map[*node]*paintNodeDeps
	paintStateFree    []nodePaintState
	paintObservers    map[*reactive.Observer]bool
	paintClock        map[*node]struct{}
	paintMarked       []*node
	paintResetting    bool
	paintFrameBegun   bool
	paintEpoch        uint64
	paintShadow       paintShadow
	translationProbe  translationProbe
	paintSubtrees     paintSubtrees
	fullPaint         bool
	repaintAll        bool
	fullPaintObserver *reactive.Observer
	seedPaint         bool

	// Accessibility and focus management (a11y_tree.go, focus.go).
	a11yOn       bool
	reduceMotion bool
	announce     []a11y.Announcement
	semOver      map[ID]semOverride
	a11yNodes    map[ID]*node // semantic nodes of the last tree
	a11yParent   map[ID]*node
	setValues    map[ID]string // pending SetValue actions
	actNow       []a11yAction  // actions applied this frame (A11yAction)
	traps        []ID          // focus-trapping panels built this frame
	trapPrev     []trapEntry   // trapping panels of the last frame
	focusList    focusEntries  // focusable widgets of the last frame, paint order
	nextFocus    []focusEntry  // being collected
	focusReturn  ID            // where focus goes if its overlay closes (anchor)

	// Redraw hints declared this frame (damage.go).
	damage      []geom.Rect   // Context.Damage, window logical pixels
	shifts      []scrollShift // ScrollShift calls of the current build pass
	staleShifts []scrollShift // ScrollShift calls of earlier passes this frame
	declared    bool          // any Damage / ScrollShift this frame
	fp          fpState       // paint fingerprints (damage_fp.go)

	// Touch input, pointer takeover and safe area (touch.go,
	// pointer_capture.go, safearea.go).
	ptr  ptrState
	safe safeState

	// Soft keyboard and input-method state (keyboard.go, textstate.go).
	kb  kbState
	ime imeState

	natives    nativeState // native views of the latest build (native_view.go)
	dragBars   nativeState // title bars that move the window (Runner.DragRegions)
	hostBarAct hostBarAct  // a double click the host performed (Runner.TitleBarActed)
	edges      edgeState   // resizing a frameless window from its edges (window_edges.go)
}

func newContext(th *theme.Theme) *Context {
	c := &Context{
		Theme:     th,
		states:    map[ID]*stateEntry{},
		anims:     map[animKey]*anim{},
		rects:     map[ID]geom.Rect{},
		nextRects: map[ID]geom.Rect{},
		pressed:   map[ID]bool{},
		clicked:   map[ID]int{},
		released:  map[ID]bool{},
		counters:  map[ID]int{},

		overlayLayer:     map[ID]int{},
		nextOverlayLayer: map[ID]int{},
	}
	c.rootScope = &rscope{counters: c.counters}
	c.rs = c.rootScope
	c.resetRootEnv()
	return c
}

// Now returns the frame time (use it for timers, not time.Now).
func (c *Context) Now() time.Time {
	if c.painting != nil {
		c.readPaintClock()
	}
	return c.now
}

// Size returns the viewport size in UI logical pixels, after UI scaling.
func (c *Context) Size() geom.Size {
	c.readInput(readSize)
	return c.size
}

// PixelScale returns device pixels per UI logical pixel in the current
// frame, including both UI scale and the host window's device-pixel ratio.
func (c *Context) PixelScale() float32 {
	c.readInput(readScale)
	if c.runner != nil && c.runner.renderScale > 0 {
		return c.runner.renderScale
	}
	if c.win != nil {
		if scale := c.win.Scale(); scale > 0 {
			return scale
		}
	}
	return 1
}

// Window returns the host window.
func (c *Context) Window() Window { return c.win }

// Invalidate requests a frame of the window w; it is safe to call from any
// goroutine. Equivalent to w.Invalidate, but tolerates a nil window.
func Invalidate(w Window) {
	if w != nil {
		w.Invalidate()
	}
}

// WakeAt asks for a frame at t (timers, auto-dismiss, caret blink).
func (c *Context) WakeAt(t time.Time) {
	c.notePaintEffect()
	c.checkThread()
	if c.wakeAt.IsZero() || t.Before(c.wakeAt) {
		c.wakeAt = t
	}
}

// newID derives a widget ID in the current scope.
func (c *Context) newID(kind, label string) ID {
	// Keep hashID's byte encoding, without boxing the hot-path arguments
	// into interfaces (strings and non-small integers escape when boxed).
	var h maphash.Hash
	h.SetSeed(seed)
	writeIDPart(&h, uint64(c.scope))
	h.WriteString(kind)
	h.WriteByte(0)
	h.WriteString(label)
	h.WriteByte(0)
	base := ID(h.Sum64())
	n := c.rs.counters[base]
	if c.rs.counters == nil {
		c.rs.counters = make(map[ID]int)
	}
	c.rs.counters[base] = n + 1
	h.Reset()
	writeIDPart(&h, uint64(base))
	writeIDPart(&h, uint64(n))
	return ID(h.Sum64())
}

func writeIDPart(h *maphash.Hash, v uint64) {
	var b [9]byte // eight little-endian bytes and hashID's part separator
	for i := 0; i < 8; i++ {
		b[i] = byte(v >> (8 * i))
	}
	h.Write(b[:])
}

// Key runs fn in an identity scope named by key, so widgets inside keep
// their state when siblings are inserted or removed (list rows, tabs).
func Key(c *Context, key any, fn func()) {
	keyString(c, fmt.Sprint(key), fn)
}

func keyString(c *Context, key string, fn func()) {
	old, oldHost := c.scope, c.keyHost
	var h maphash.Hash
	h.SetSeed(seed)
	writeIDPart(&h, uint64(old))
	h.WriteString("key")
	h.WriteByte(0)
	h.WriteString(key)
	h.WriteByte(0)
	c.scope, c.keyHost = ID(h.Sum64()), c.cur
	defer func() { c.scope, c.keyHost = old, oldHost }()
	fn()
}

// add creates a node under the current parent.
func (c *Context) add(kind, label string) *node {
	c.checkPropertyBuild()
	id := c.newID(kind, label)
	n := c.takeNode(id)
	ordinal := len(c.cur.kids)
	if c.cur == c.buildHost {
		ordinal += c.buildAt
	}
	if n.kind != "" && (n.kind != kind || n.idLabel != label || n.parentID != c.scope || n.ordinal != ordinal && c.cur != c.keyHost) {
		n = c.allocNode()
		c.rs.nextNodes[id] = n
	} else {
		c.resetNode(n)
	}
	n.id, n.kind, n.idLabel, n.label, n.parent, n.parentID, n.ordinal, n.disabled = id, kind, label, label, c.cur, c.scope, ordinal, c.disabledDepth > 0
	n.rs = c.rs
	n.ln.Ref = n
	c.stampEnv(n)
	c.touchLayout(n)
	if c.cur != nil {
		c.cur.kids = append(c.cur.kids, n)
		c.touchLayout(c.cur)
	}
	return n
}

// body runs fn with n as the current parent.
func (c *Context) body(n *node, fn func()) {
	if fn == nil {
		return
	}
	if c.recording != nil && c.inlineAssembly == 0 {
		c.closureScope(n, fn)
		return
	}
	c.inlineBody(n, fn)
}

func (c *Context) assembleInline(fn func()) {
	c.inlineAssembly++
	defer func() { c.inlineAssembly-- }()
	fn()
}

// inlineBody keeps implementation details that assemble shared widget
// state in the caller's scope.
func (c *Context) inlineBody(n *node, fn func()) {
	if fn == nil {
		return
	}
	prev, prevScope := c.cur, c.scope
	c.cur, c.scope = n, n.id
	fn()
	c.cur, c.scope = prev, prevScope
}

// State returns retained per-widget state, creating it with init on first
// use. State that is not requested for a while is dropped.
func state[T any](c *Context, id ID, init func() T) *T {
	c.checkThread()
	if c.recording != nil {
		c.rs.usesState = true
	}
	if e, ok := c.states[id]; ok {
		e.seen = c.pass
		if e.owner != nil {
			e.seenRun = e.owner.runs
		}
		if p, ok := e.v.(*T); ok {
			return p
		}
	}
	v := new(T)
	if init != nil {
		*v = init()
	}
	c.states[id] = &stateEntry{v: v, seen: c.pass, owner: c.rs, seenRun: c.rs.runs}
	return v
}

// RectOf returns the absolute rectangle id had in the last painted frame,
// in UI logical pixels.
func (c *Context) RectOf(id ID) (geom.Rect, bool) {
	c.noteTranslationRectRead()
	if rect, ok, handled := c.deferredRect(id); handled {
		return rect, ok
	}
	if r, ok := scrollRowRect(c.scrollRows, id); ok {
		return r, true
	}
	r, ok := c.rects[id]
	return r, ok
}

// Disabled runs fn with every widget inside disabled.
func Disabled(c *Context, on bool, fn func()) {
	if on {
		c.disabledDepth++
	}
	fn()
	if on {
		c.disabledDepth--
	}
}

// ---------------------------------------------------------------------------
// Interaction

// Interaction provides this frame's events and the live visual state of a widget.
type Interaction struct {
	ID         ID
	Clicked    bool // activated this frame (pointer or Enter/Space)
	Clicks     int  // click count of the activation (2 = double click)
	PressedNow bool // pointer went down on it this frame
	context    *Context
}

// Hovered reports whether the pointer is over the widget without a higher layer covering it.
func (ia Interaction) Hovered() bool { return ia.visualState(nodeHover) }

// Pressed reports whether the pointer is held down on the widget.
func (ia Interaction) Pressed() bool { return ia.visualState(nodePress) }

// Focused reports whether the widget has keyboard focus.
func (ia Interaction) Focused() bool { return ia.visualState(nodeFocus) }

// FocusVisible reports whether the focused widget should draw a focus ring.
func (ia Interaction) FocusVisible() bool { return ia.visualState(nodeFocusVisible) }

func (ia Interaction) visualState(kind visualRead) bool {
	if ia.context == nil {
		return false
	}
	value := ia.context.nodeStateValue(kind, ia.ID)
	ia.context.readNodeState(kind, ia.ID, value)
	return value
}

func (c *Context) interact(n *node, focusable bool, cur input.Cursor) Interaction {
	n.hit = true
	if c.recording != nil {
		c.rs.interactive = true
	}
	n.cursor = cur
	n.focus = focusable && !n.disabled
	id := n.id
	ia := Interaction{ID: id}
	if n.disabled {
		return ia
	}
	ia.context = c
	ia.PressedNow = c.pressed[id]
	if k := c.clicked[id]; k > 0 {
		ia.Clicked, ia.Clicks = true, k
	}
	if focusable && c.focus == id && !n.ownKeys {
		for _, k := range c.keys {
			if k.Down && (k.Key == input.KeyEnter || k.Key == input.KeySpace) {
				ia.Clicked, ia.Clicks = true, 1
			}
		}
	}
	if ia.PressedNow && focusable {
		c.focusFromPointer(id)
	}
	return ia
}

// SetFocus moves keyboard focus to id (0 clears it).
func (c *Context) SetFocus(id ID) {
	c.checkThread()
	if c.changeFocus(id) {
		c.touch()
	}
}

// Focused returns the focused widget.
func (c *Context) Focused() ID { return c.focusID() }

// KeysFor returns the key events delivered to id this frame when it has
// focus, and marks them consumed.
func (c *Context) KeysFor(id ID) []input.KeyEvent {
	c.readInput(readKeys)
	if len(c.keys) == 0 || !c.focusedOn(id) {
		return nil
	}
	k := c.keys
	c.keys = nil
	return k
}

// TextFor returns committed text input for focused id.
func (c *Context) TextFor(id ID) []string {
	c.readInput(readText)
	if len(c.text) == 0 || !c.focusedOn(id) {
		return nil
	}
	t := c.text
	c.text = nil
	return t
}

// CompositionFor returns the current IME pre-edit string for focused id.
func (c *Context) CompositionFor(id ID) (string, int) {
	c.readInput(readText)
	if !c.focusedOn(id) {
		return "", 0
	}
	return c.composing, c.composeCursor
}

// WantTextInput tells the host that a text field has focus and where its
// caret is (for IME candidate windows). Called while painting, caret is in
// the space being painted; it is mapped to window coordinates.
func (c *Context) WantTextInput(caret geom.Rect) {
	c.notePaintEffect()
	c.wantText = true
	c.textCaret = c.screenRect(caret)
	if c.recording != nil {
		caret = c.textCaret
		c.record(logEntry{apply: func(c *Context) { c.wantText, c.textCaret = true, caret }})
	}
}

// Pointer returns the pointer position and whether it is inside the window.
func (c *Context) Pointer() (geom.Point, bool) {
	return c.pointerPos(), c.pointerIn
}

// PointerEvents returns every pointer event of the frame (Move, Press,
// Release, Leave), in arrival order, in the same coordinates as Pointer.
// Pointer reports only where the frame ended; apps that forward the
// pointer elsewhere, such as a remote desktop, read the whole path here.
// Like keys, the events reach the first build of the frame only; a
// rebuild of the same frame sees none. The slice is valid until the next
// build.
func (c *Context) PointerEvents() []input.Pointer {
	c.readInput(readPointerEvents)
	return c.framePointers
}

// MiddlePressed reports a middle-button press on the visible hit region
// of id. The topmost overlay wins and clipped content does not receive presses.
func (c *Context) MiddlePressed(id ID) bool {
	c.readInput(readPointers)
	return c.middlePressed[id]
}

// Dragging reports whether id holds the pointer capture.
func (c *Context) Dragging(id ID) bool { return c.activeID() == id }

// ---------------------------------------------------------------------------
// Containers

// Box is a styled layout container.
type Box struct {
	_ [0]func()

	c *Context
	n *node

	bg      theme.Color
	border  theme.Color
	bw      float32
	shadows []paint.Shadow
	dashed  bool
	blur    float32 // backdrop blur radius under the background (frosted surfaces)
	ia      *Interaction
}

func (c *Context) box(kind string, dir layout.Direction, opts []layout.Option) *Box {
	n := c.add(kind, "")
	n.ln.Dir = dir
	flexbox.Apply(&n.ln.Style, opts...)
	b := n.boxWidget
	if b == nil {
		b = c.allocBox()
	}
	*b = Box{c: c, n: n}
	n.boxWidget = b
	n.paint = b.paintBox
	return b
}

func (b *Box) paintBox(l *paint.List, r geom.Rect) {
	if len(b.shadows) > 0 {
		l.Shadows(r, b.n.radii, b.shadows)
	}
	if b.blur > 0 {
		l.BackdropBlur(r, b.n.radii, b.blur)
	}
	l.Fill(r, b.n.radii, b.bg)
	if b.bw > 0 {
		if b.dashed {
			l.StrokeDashed(r, b.n.radii, b.bw, b.border, []float32{4, 3})
		} else {
			l.Stroke(r, b.n.radii, b.bw, b.border)
		}
	}
}

// Body adds children.
func (b *Box) Body(fn func()) *Box { b.c.body(b.n, fn); return b }

func (b *Box) inline(fn func()) *Box {
	b.c.inlineBody(b.n, fn)
	return b
}

// Bg sets the background color.
func (b *Box) Bg(col theme.Color) *Box {
	if b.n != nil && b.n.bindings != nil {
		b.c.unbindProperty(b.n, propertyBackground)
	}
	b.bg = col
	return b
}

// Radius rounds the corners.
func (b *Box) Radius(r float32) *Box { b.n.radii = geom.Rad(r); return b }

// Radii sets per-corner radii.
func (b *Box) Radii(r geom.Radii) *Box { b.n.radii = r; return b }

// Border draws a border inside the box.
func (b *Box) Border(w float32, col theme.Color) *Box { b.bw, b.border = w, col; return b }

// DashedBorder draws a dashed border.
func (b *Box) DashedBorder(w float32, col theme.Color) *Box {
	b.bw, b.border, b.dashed = w, col, true
	return b
}

// Shadow sets layered box shadows.
func (b *Box) Shadow(s []paint.Shadow) *Box { b.shadows = s; return b }

// Clip clips children to the (rounded) box.
func (b *Box) Clip() *Box { b.n.clip = true; return b }

// Opacity fades the box and its children.
func (b *Box) Opacity(a float32) *Box {
	if a >= 1 {
		b.n.opacity = 0 // 0 means fully opaque: no group needed
		return b
	}
	b.n.opacity = max(a, 0.0001)
	return b
}

// Transform draws the box and its subtree through m, given in the box's
// own coordinates (origin at its top-left corner), like a CSS transform
// with transform-origin 0 0. Layout is unaffected; hit testing and Rect use
// the transformed bounding box. Combine with geom.ScaleAround /
// RotateAround for other origins, e.g. scaling about the centre:
//
//	b.Transform(geom.ScaleAround(k, k, geom.Pt(w/2, h/2)))
func (b *Box) Transform(m geom.Affine) *Box {
	if m.IsIdentity() {
		b.n.xf = nil
		return b
	}
	b.n.xf = func(r geom.Rect) geom.Affine {
		return geom.Translate(r.X, r.Y).Mul(m).Mul(geom.Translate(-r.X, -r.Y))
	}
	return b
}

// Scale scales the box and its subtree by k about its centre (enter /
// leave motion); 1 removes the transform.
func (b *Box) Scale(k float32) *Box {
	if k == 1 {
		b.n.xf = nil
		return b
	}
	b.n.xf = func(r geom.Rect) geom.Affine {
		return geom.ScaleAround(k, k, geom.Pt(r.X+r.W/2, r.Y+r.H/2))
	}
	return b
}

// Style tweaks layout after creation.
func (b *Box) Style(opts ...layout.Option) *Box { flexbox.Apply(&b.n.ln.Style, opts...); return b }

// Cursor sets the pointer cursor for an interactive box. It can be set
// during custom painting when hit geometry depends on layout.
func (b *Box) Cursor(cursor input.Cursor) *Box { b.n.cursor = cursor; return b }

// Paint adds a custom painter drawn above the background, below children.
func (b *Box) Paint(fn PaintFunc) *Box {
	b.n.translationInvariantPaint = false
	b.n.paintKey = nil
	prev := b.n.paint
	b.n.paint = func(l *paint.List, r geom.Rect) {
		b.c.notePaintEffect()
		prev(l, r)
		fn(l, r)
	}
	return b
}

// PaintOver adds a painter drawn above children.
func (b *Box) PaintOver(fn PaintFunc) *Box {
	b.n.translationInvariantPaint = false
	b.n.paintKey = nil
	b.n.over = nil
	if fn != nil {
		b.n.over = func(l *paint.List, r geom.Rect) {
			b.c.notePaintEffect()
			fn(l, r)
		}
	}
	return b
}

// Interact makes the box hoverable/clickable and returns its state.
func (b *Box) Interact(cursor input.Cursor) Interaction {
	if b.ia == nil {
		ia := b.c.interact(b.n, false, cursor)
		b.ia = &ia
	}
	return *b.ia
}

// Hovered reports pointer hover (registers the box for hit testing).
func (b *Box) Hovered() bool { return b.Interact(input.CursorDefault).Hovered() }

// Clicked reports a click on the box.
func (b *Box) Clicked() bool { return b.Interact(input.CursorPointer).Clicked }

// ID returns the box's widget ID.
func (b *Box) ID() ID { return b.n.id }

// Rect returns the box's absolute rect from the previous frame.
func (b *Box) Rect() geom.Rect { return b.c.oldPaintRect(b.n.id) }

// Div creates an empty styled box (Column by default); add children with Body.
func Div(c *Context, opts ...layout.Option) *Box { return c.box("div", layout.Column, opts) }

// Row lays out children horizontally.
func Row(c *Context, fn func(), opts ...layout.Option) *Box {
	return c.box("row", layout.Row, opts).Body(fn)
}

// Column lays out children vertically.
func Column(c *Context, fn func(), opts ...layout.Option) *Box {
	return c.box("col", layout.Column, opts).Body(fn)
}

// StackBox overlaps children.
func StackBox(c *Context, fn func(), opts ...layout.Option) *Box {
	return c.box("stack", layout.Stack, opts).Body(fn)
}

func inlineRow(c *Context, fn func(), opts ...layout.Option) *Box {
	b := c.box("row", layout.Row, opts)
	c.inlineBody(b.n, fn)
	return b
}

func inlineColumn(c *Context, fn func(), opts ...layout.Option) *Box {
	b := c.box("col", layout.Column, opts)
	c.inlineBody(b.n, fn)
	return b
}

func inlineStack(c *Context, fn func(), opts ...layout.Option) *Box {
	b := c.box("stack", layout.Stack, opts)
	c.inlineBody(b.n, fn)
	return b
}

// Spacer grows to take free space.
func Spacer(c *Context) { c.add("spacer", "").ln.Grow = 1 }

// Gap inserts a fixed-size blank.
func Gap(c *Context, size float32) {
	n := c.add("gap", "")
	n.ln.Width, n.ln.Height = size, size
	n.ln.AlignSelf = layout.AlignStart
}

// Custom adds a leaf with a measure and paint function.
func Custom(c *Context, measure func(maxW, maxH float32) geom.Size, p PaintFunc, opts ...layout.Option) *Box {
	b := c.box("custom", layout.Column, opts)
	b.n.ln.Measure = measure
	// Keep the box painter (Bg / Border / Shadow / Radius) under p.
	if p != nil {
		b.Paint(p)
	}
	return b
}
