package terminal

import (
	"github.com/tangoui/tango/ui/internal/scopewake"
	"math"
	"runtime"
	"slices"
	"strconv"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/terminal/vt"
	"github.com/tangoui/tango/ui/text"
)

const (
	// defaultFontSize is the cell font size when neither ViewW.FontSize
	// nor the terminal token sets one.
	defaultFontSize = 13
	// lineHeightRatio is the cell height relative to the font size.
	lineHeightRatio = 1.2
	// resizeThrottle is the shortest time between two resizes sent to
	// the program while the view is being resized.
	resizeThrottle = 50 * time.Millisecond
	// segCacheMin is the smallest capacity of a view's shaped-segment
	// cache; the capacity grows with the grid (see segCache.fit).
	segCacheMin = 512
	// scrollbarWidth is the width of the overlay scrollback scrollbar.
	scrollbarWidth = 8
	// exitedText is drawn below the output once the program has exited.
	// ui.Locale has no terminal section yet, so it is not translated.
	exitedText = "[Process exited]"
)

// ViewW is the terminal view of a [Terminal]: it draws the emulator's
// viewport in a monospace grid, sends keys, typed text and pastes to the
// program, selects and copies with the mouse, and scrolls the scrollback
// with the wheel, Shift+PageUp / Shift+PageDown and an overlay scrollbar.
//
// Keyboard: while focused the view captures Tab (Context.CaptureTab) and
// Esc (Context.ClaimEscape), so both go to the program; leave the
// terminal with Ctrl+Tab or Ctrl+Shift+Tab. "Esc then Tab leaves" does
// not apply inside a terminal. Application shortcuts are Cmd+C (copy the
// selection), Cmd+V (paste), Cmd+A (select all) and Cmd+K (clear the
// screen and the scrollback) on macOS, and Ctrl+Shift+C/V/A/K plus
// Ctrl+Insert / Shift+Insert elsewhere; every other key goes to
// [vt.EncodeKey]. On macOS Option composes characters unless
// [ViewW.OptionAsMeta] is set. Keys pressed during an IME composition go
// to the input method; the composition is drawn at the cursor and sent
// once committed. Input scrolls the view back to the bottom and clears
// the selection.
//
// Show a Terminal in at most one view: the view takes the emulator's
// redraw records (TakeDirty, TakeScroll) each frame.
//
// Input is queued and the frame never waits for the program; while it is
// not reading, sends that would exceed the 8 MB queue are dropped whole
// (see [Terminal.Send]).
type ViewW struct {
	wake        func()
	quietOutput bool
	c           *ui.Context
	t           *Terminal
	box         *ui.Box
	vs          *viewState
	ia          ui.Interaction

	fontSize     float32
	fontFamily   string
	cursorShape  CursorShape
	cursorBlink  bool
	optionAsMeta bool
	scheme       *Scheme
	done         bool // input applied (applyInput)
	onPaste      func(string, func(string))
	pasteImage   func() bool
	openLink     func(string)
	matchLink    func(string) []LinkMatch
	clip         string // the clipboard, read for a paste (readPaste)
}

// pending is the input collected while the view is built, applied once
// per frame when it paints.
type pending struct {
	events     []input.Event // input.KeyEvent and input.TextInput, in order
	eventBytes int
	pointers   []input.Pointer
	press      bool
	pressPos   geom.Point
	clicks     int
	shift      bool
	modified   bool
	shortcut   bool
	drag       bool
	dragPos    geom.Point
	release    bool
	releasePos geom.Point
	clicked    bool
	wheel      float32
	wheelX     float32
	wheelPos   geom.Point
	wheelMods  input.Modifiers
}

// metrics are the cell geometry for a font size and scale.
type metrics struct {
	size, scale  float32
	cellW, lineH float32
	st           text.Style
}

// viewState is the view's retained state.
type viewState struct {
	term *Terminal
	pend pending
	// IME composition shown at the cursor.
	comp          string
	compCur       int
	hover         bool
	fastCompose   bool
	fastSwallow   bool
	fastAwaitText bool
	fastDeferred  bool

	m             metrics
	baseScheme    Scheme
	baseSchemeSet bool
	started       bool
	// cols×rows is the size last sent to the Terminal, at lastResize.
	cols, rows int
	lastResize time.Time
	wpx, hpx   int
	blinkStart time.Time

	sel selection
	// evicted is the screen's Evicted count this frame, the base of the
	// stable line numbers of selections (see selPos).
	evicted         int
	layoutVersion   uint64
	wheelAcc        float32
	wheelHorizontal float32
	mouseButtons    uint8
	inputFocused    bool
	focusCallback   func(bool)
	staleComp       string
	bar             barState

	// Search state (search.go): hits in stable line numbers, the current
	// hit highlighted through sel.
	searchOn    bool
	searchQuery string
	searchCase  bool
	searchHits  []searchHit
	searchAt    int

	cache    *segCache
	rowCache *rowCache

	// What the last paint drew, for the redraw hints (paint.go).
	dmg              damageRec
	needFull         bool
	dirty            []int // this frame's dirty rows (buffer)
	remoteGeneration uint64
	remotePan        int

	a11yText                         string
	a11yCursor                       string
	a11yVersion, a11yLayout, a11yTop uint64
	auxCtrl                          *bool
	clipboardApprovals               []*clipboardApproval
	linkPress                        LinkHit
	linkPressPos                     geom.Point
}

func newViewState() viewState {
	return viewState{
		cache:    newSegCache(segCacheMin),
		rowCache: newRowCache(2048, 16<<20),
		needFull: true,
	}
}

// View shows t. Call it every frame; the application owns t and closes it.
// The first frame starts t's read loop at the view's size.
func View(c *ui.Context, t *Terminal) *ViewW {
	w := &ViewW{c: c, t: t}
	w.box = ui.Custom(c, measure, w.paint, layout.Grow(1))
	w.box.Clip()
	w.box.Semantics(a11y.RoleTextbox, "Terminal").A11yState(a11y.Multiline | a11y.ReadOnly)
	id := w.box.ID()
	w.vs = scopewake.State(c, id, newViewState)
	if _, mounted := c.RectOf(id); !mounted || w.vs.term != t {
		w.cancelClipboardApprovals()
	}
	if w.vs.term != t {
		if w.vs.term != nil {
			w.vs.setFocus(false)
			*w.vs = newViewState()
		}
		w.vs.term = t
		w.vs.focusCallback = w.vs.setFocus
	}
	if c.A11yEnabled() {
		vs := w.vs
		w.box.A11y(func(n *a11y.Node) {
			n.Value, n.Description = vs.a11yText, vs.a11yCursor
		})
	}
	w.ia = w.box.Focusable(input.CursorText)
	if w.ia.Focused() {
		c.CaptureTab(id)
		c.ClaimEscape(id)
	}
	c.TerminalEvents(id, w.fastEvent)
	c.TerminalFocus(id, w.vs.focusCallback)
	w.collect()
	if t != nil {
		w.wake = scopewake.Observe(c, uint64(w.box.ID()), t, t.OnChange)
	}
	return w
}

// Layout applies layout options to the view's box (it grows by default).
func (w *ViewW) Layout(opts ...layout.Option) *ViewW { w.box.Style(opts...); return w }

// FontSize sets the cell font size in logical pixels (default: the
// terminal token's ContentFontSize, 13); values <= 0 are ignored.
func (w *ViewW) FontSize(px float32) *ViewW {
	if px > 0 {
		w.fontSize = px
	}
	return w
}

// OptionAsMeta makes Option on macOS act as Meta (Alt: an Esc prefix)
// instead of composing characters (default false). Other platforms always
// send Alt as Meta.
func (w *ViewW) OptionAsMeta(on bool) *ViewW { w.optionAsMeta = on; return w }

// Scheme sets the color scheme this frame (default: the colors of the
// theme's terminal token).
func (w *ViewW) Scheme(s Scheme) *ViewW { w.scheme = &s; return w }

// Box returns the view's box (ID, rect).
func (w *ViewW) Box() *ui.Box { return w.box }

func measure(maxW, maxH float32) geom.Size {
	sz := geom.Size{W: 400, H: 300}
	if !math.IsInf(float64(maxW), 0) && maxW > 0 {
		sz.W = maxW
	}
	if !math.IsInf(float64(maxH), 0) && maxH > 0 {
		sz.H = maxH
	}
	return sz
}

func (w *ViewW) fastInputSideEffects() {
	v := w.t.Lock()
	w.toLive(v.Screen())
	w.t.Unlock()
	w.vs.sel.clear()
}

// fastEvent handles terminal protocol input at event arrival. Local
// application shortcuts deliberately return false so the normal frame path
// can read the clipboard and mutate selection state safely.
func (w *ViewW) fastEvent(ev input.Event) bool {
	w.t.perf.fastEvents.Add(1)
	if !w.ia.Focused() || w.vs.fastDeferred {
		return false
	}
	if ctrl := w.vs.auxCtrl; ctrl != nil && *ctrl {
		w.vs.fastDeferred = true
		return false
	}
	if w.vs.fastSwallow {
		if _, ok := ev.(input.TextInput); !ok {
			w.vs.fastSwallow = false
		}
	}
	switch e := ev.(type) {
	case input.Composition:
		// Keep composition events in the frame path so the native pre-edit
		// is painted at the caret; its commit must follow the same path.
		w.vs.fastCompose = e.Text != ""
		return false
	case input.TextInput:
		if w.vs.fastCompose {
			return false
		}
		if w.vs.fastSwallow {
			w.vs.fastSwallow = false
			return true // the key event encodes this control character
		}
		if w.vs.fastAwaitText {
			w.vs.fastAwaitText = false
			return false // AltGr/Meta needs the frame's key+text ordering
		}
		if !isText(e) {
			return false
		}
		w.fastInputSideEffects()
		w.sendInput(vt.EncodeText(e.Text), true)
		return true
	case input.KeyEvent:
		v := w.t.Lock()
		modes := v.Modes()
		w.t.Unlock()
		if modes.KittyKeys != 0 || modes.ModifyOtherKeys != 0 {
			w.vs.fastDeferred = true
			return false // keep the key and any associated text in frame order
		}
		if !e.Down {
			return false
		}
		if shortcutAction(e) == "paste" {
			w.vs.fastDeferred = true // subsequent input must queue behind the paste
			return false
		}
		if w.vs.fastCompose || shortcutAction(e) != "" || e.Key == input.KeyTab && e.Mods.Has(input.ModCtrl) {
			return false
		}
		mods := e.Mods
		if e.Repeat && modes.NoAutoRepeat {
			w.vs.fastSwallow = true
			return true
		}
		b, ok := vt.EncodeKey(e, modes)
		if ok && mods&(input.ModCtrl|input.ModAlt|input.ModMeta) == 0 {
			w.vs.fastSwallow = modes.AppKeypad && isNumpad(e.Key)
			w.fastInputSideEffects()
			w.sendInput(b, false)
			return true // Enter, arrows, Backspace and other non-text keys
		}
		if mods == input.ModCtrl {
			// Let the frame encode the control key, but consume the host's
			// duplicate committed letter if one arrives.
			w.vs.fastSwallow = true
			return false
		}
		if mods&(input.ModAlt|input.ModMeta) != 0 {
			// AltGr and Option-as-Meta need the frame's key/text pairing.
			w.vs.fastAwaitText = true
			return false
		}
		return false // printable key: the following TextInput is direct
	default:
		return false
	}
}

// collect takes this frame's input for the view from the Context into
// the retained state: only the build pass that sees the events gets them.
func (w *ViewW) collect() {
	c, id, vs := w.c, w.box.ID(), w.vs
	vs.fastDeferred = false
	p := &vs.pend
	if !w.ia.Focused() || !c.WindowFocused() {
		if vs.comp != "" {
			vs.staleComp = vs.comp
		}
		vs.comp, vs.compCur = "", 0
		vs.fastCompose = false
		p.events, p.eventBytes = nil, 0
	} else {
		// Keys pressed while a composition is in progress belong to the
		// input method (as in the code editor, ui/editor/input.go).
		composing := vs.comp != ""
		committed := false
		for _, e := range c.EventsFor(id) {
			switch e := e.(type) {
			case input.KeyEvent:
				if !composing && len(p.events) < 512 {
					p.events = append(p.events, e)
				}
			case input.TextInput:
				if len(p.events) < 512 && len(e.Text) <= 64<<10-p.eventBytes {
					p.events = append(p.events, e)
					p.eventBytes += len(e.Text)
				}
				committed = true
				composing = false
			case input.Composition:
				composing = e.Text != ""
				vs.staleComp = ""
			}
		}
		vs.comp, vs.compCur = c.CompositionFor(id)
		if vs.staleComp != "" && vs.staleComp == vs.comp {
			vs.comp, vs.compCur = "", 0
		}
		vs.fastCompose = !committed && vs.comp != ""
	}
	pos, _ := c.Pointer()
	p.pointers = append(p.pointers, c.PointerEvents()[:min(512-len(p.pointers), len(c.PointerEvents()))]...)
	if w.ia.PressedNow {
		p.press, p.pressPos, p.clicks = true, c.PressPos(), (c.PressCount()-1)%3+1
		p.shift = c.PressMods().Has(input.ModShift)
		p.shortcut = c.PressMods().Shortcut() && !p.shift
		p.modified = c.PressMods()&(input.ModShift|input.ModCtrl|input.ModAlt|input.ModMeta) != 0
	}
	if c.Dragging(id) {
		p.drag, p.dragPos = true, pos
	}
	if release, ok := c.ReleasePos(id); ok {
		p.release, p.releasePos, p.clicked = true, release, w.ia.Clicked
	}
	vs.hover = w.ia.Hovered() || c.Dragging(id)
	if dx, dy, ok := c.WheelFor(id); ok {
		p.wheel += dy
		p.wheelX += dx
		p.wheelPos, p.wheelMods = pos, c.PointerMods()
	}
}

// metricsFor returns the cell geometry for font size px at scale; the
// cell width is the advance of "M" rounded up to a device pixel.
func (vs *viewState) metricsFor(px, scale float32, family string) metrics {
	if vs.m.size == px && vs.m.scale == scale && vs.m.st.FontFamily == family {
		return vs.m
	}
	lh := float32(math.Round(float64(px * lineHeightRatio)))
	st := text.Style{Size: px, LineHeight: lh, Mono: true, Weight: text.Regular, FontFamily: family}
	cw := text.Width("M", st)
	cw = float32(math.Ceil(float64(cw*scale))) / scale
	vs.m = metrics{size: px, scale: scale, cellW: max(cw, 1), lineH: max(lh, 1),
		st: st}
	vs.cache.reset()
	vs.needFull = true
	return vs.m
}

// sizeTo starts the Terminal at cols×rows on the first frame and later
// resizes it, at most once per resizeThrottle; a size that arrives
// within the window is applied when it ends (Context.WakeAt).
func (w *ViewW) sizeTo(cols, rows int, m metrics) {
	vs, c := w.vs, w.c
	now := c.Now()
	wpx := int(math.Round(float64(float32(cols) * m.cellW * m.scale)))
	hpx := int(math.Round(float64(float32(rows) * m.lineH * m.scale)))
	if !vs.started {
		vs.started = true
		w.t.Start(cols, rows, nil)
		// Start tells the program 0×0 pixels; send the real size.
		w.t.Resize(cols, rows, wpx, hpx)
		vs.cols, vs.rows, vs.wpx, vs.hpx, vs.lastResize = cols, rows, wpx, hpx, now
		return
	}
	if cols == vs.cols && rows == vs.rows && wpx == vs.wpx && hpx == vs.hpx {
		return
	}
	if due := vs.lastResize.Add(resizeThrottle); now.Before(due) {
		c.WakeAt(due)
		return
	}
	w.t.Resize(cols, rows, wpx, hpx)
	vs.cols, vs.rows, vs.wpx, vs.hpx, vs.lastResize = cols, rows, wpx, hpx, now
}

// isMac reports whether application shortcuts use Cmd.
var isMac = runtime.GOOS == "darwin"

// applyInput applies the collected input once per frame: pointer and
// wheel, then keys and text in order. It returns the bytes for the
// program; the caller sends them after unlocking the emulator, so a
// program that is slow to read its input never holds up the read loop.
// v is locked.
func (w *ViewW) applyInput(v *vt.Terminal, r geom.Rect) []effect {
	if w.done {
		return nil
	}
	w.done = true
	vs := w.vs
	p := vs.pend
	vs.pend = pending{}
	modes := v.Modes()
	out := w.reportMouse(v, p, r, nil)
	if modes.MouseTracking == vt.MouseTrackingOff || p.shift || vs.sel.dragging {
		w.pointerInput(v, p, r)
	}
	if p.wheel != 0 || p.wheelX != 0 {
		out = w.wheelInput(v, p, r, out)
	}
	inputStart := len(out)
	out = append(out, w.keyInput(v, p.events)...)
	if exited, _ := w.t.Exited(); exited {
		// Clipboard copies still work after the program exits.
		out = slices.DeleteFunc(out, func(e effect) bool { return !e.isCopy })
		return out
	}
	for _, e := range out[inputStart:] {
		if len(e.send) != 0 {
			w.toLive(v.Screen())
			vs.sel.clear()
			break
		}
	}
	return out
}

func (vs *viewState) setFocus(focused bool) {
	if focused == vs.inputFocused {
		return
	}
	vs.inputFocused = focused
	if !focused {
		vs.mouseButtons = 0
	}
	t := vs.term
	t.mu.Lock()
	defer t.mu.Unlock()
	if focused {
		previous := t.focusedView
		t.focusedView = vs
		if previous != nil {
			return // ownership moved between views of this terminal
		}
	} else {
		if t.focusedView != vs {
			return
		}
		t.focusedView = nil
	}
	if b := vt.EncodeFocus(focused, t.vt.Modes()); len(b) != 0 {
		t.sendInputLocked(b, false)
	}
}

// effect is one result of the frame's input, carried out in order after
// the emulator is unlocked (runEffects): bytes for the program or a copy
// to the clipboard.
type effect struct {
	send   []byte
	typed  bool
	paste  string
	image  bool // a paste shortcut found no clipboard text (OnPasteImage)
	isLink bool
	isCopy bool
	copy   string
}

// runEffects carries out the effects; the emulator is not locked, so
// neither the clipboard nor a slow program holds up the read loop.
func (w *ViewW) runEffects(out []effect) {
	win := w.c.Window()
	for _, e := range out {
		switch {
		case e.isLink:
			w.openLink(e.copy)
			scopewake.Touch(w.c)
		case e.paste != "":
			w.Paste(e.paste)
			scopewake.Touch(w.c)
		case e.image:
			if w.pasteImage != nil && w.pasteImage() {
				scopewake.Touch(w.c)
			}
		case e.isCopy:
			if win != nil {
				win.WriteClipboard(e.copy)
			}
		default:
			w.sendInput(e.send, e.typed)
			if e.typed && w.t.predicting() {
				scopewake.Touch(w.c)
			}
		}
	}
}

// keyInput turns the frame's keys and committed text into bytes for the
// program, running application shortcuts on the way. v is locked.
func (w *ViewW) keyInput(v *vt.Terminal, evs []input.Event) []effect {
	var out []effect
	modes := v.Modes()
	// swallow drops the text the host generates for a key press that was
	// encoded with Ctrl or Alt (or taken as a shortcut), so it is not sent
	// twice.
	swallow := false
	for i, e := range evs {
		switch e := e.(type) {
		case input.KeyEvent:
			if !e.Down {
				if !(e.Key == input.KeyTab && e.Mods.Has(input.ModCtrl)) && shortcutAction(e) == "" {
					if b, ok := vt.EncodeKey(e, modes); ok {
						out = append(out, effect{send: b})
					}
				}
				continue
			}
			swallow = false
			if w.shortcut(v, e, &out) {
				swallow = true
				continue
			}
			if e.Key == input.KeyTab && e.Mods.Has(input.ModCtrl) {
				continue // the toolkit's "leave the terminal" key
			}
			if e.Repeat && modes.NoAutoRepeat {
				swallow = true
				continue
			}
			ev := e
			if ctrl := w.vs.auxCtrl; ctrl != nil && *ctrl && ev.Key.Modifier() == 0 {
				if _, ok := vt.EncodeKey(input.KeyEvent{Key: ev.Key, Mods: ev.Mods | input.ModCtrl, Down: true}, modes); ok {
					ev.Mods |= input.ModCtrl
					*ctrl = false
				}
			}
			if isMac && !w.optionAsMeta {
				ev.Mods &^= input.ModAlt // Option composes characters
			}
			// AltGr arrives as Ctrl+Alt on Windows: when the press also
			// produced text (European layouts type @, € ... this way),
			// the text wins.
			if e.Mods&(input.ModCtrl|input.ModAlt|input.ModShift|input.ModMeta) == input.ModCtrl|input.ModAlt &&
				i+1 < len(evs) && isText(evs[i+1]) {
				continue
			}
			associated := ""
			if modes.KittyKeys&vt.KittyAllKeys != 0 && i+1 < len(evs) && isText(evs[i+1]) &&
				(ev.Key.Rune() != 0 || ev.Key == input.KeyUnknown) {
				associated = evs[i+1].(input.TextInput).Text
			}
			b, ok := vt.EncodeKeyWithText(ev, associated, modes)
			if !ok {
				continue
			}
			out = append(out, effect{send: b})
			swallow = associated != "" || ev.Mods&(input.ModCtrl|input.ModAlt) != 0 || modes.AppKeypad && isNumpad(ev.Key)
		case input.TextInput:
			if swallow {
				swallow = false
				continue
			}
			if !isText(e) {
				continue // control characters arrive as keys
			}
			if ctrl := w.vs.auxCtrl; ctrl != nil && *ctrl {
				rs := []rune(e.Text)
				if len(rs) == 1 {
					if b, ok := vt.EncodeKey(input.KeyEvent{Key: input.KeyForRune(rs[0]), Mods: input.ModCtrl, Down: true}, modes); ok {
						*ctrl = false
						out = append(out, effect{send: b})
						continue
					}
				}
			}
			out = append(out, effect{send: vt.EncodeText(e.Text), typed: true})
		}
	}
	return out
}

func isNumpad(key input.Key) bool {
	return key >= input.KeyNumpad0 && key <= input.KeyNumpadEnter
}

// isText reports whether e is committed text other than a lone control
// character.
func isText(e input.Event) bool {
	t, ok := e.(input.TextInput)
	if !ok || t.Text == "" {
		return false
	}
	return !(len(t.Text) == 1 && (t.Text[0] < 0x20 || t.Text[0] == 0x7f))
}

// shortcutAction names the application shortcut of key press e, or "".
func shortcutAction(e input.KeyEvent) string {
	mods := e.Mods & (input.ModShift | input.ModCtrl | input.ModAlt | input.ModMeta)
	appMods := input.ModCtrl | input.ModShift
	if isMac {
		appMods = input.ModMeta
	}
	switch {
	case mods == appMods && e.Key == input.KeyC, !isMac && mods == input.ModCtrl && e.Key == input.KeyInsert:
		return "copy"
	case e.Key == input.KeyV && e.Code == input.KeyPaste, mods == appMods && e.Key == input.KeyV, !isMac && mods == input.ModShift && e.Key == input.KeyInsert:
		return "paste"
	case mods == appMods && e.Key == input.KeyA:
		return "selectAll"
	case mods == appMods && e.Key == input.KeyK:
		return "clear"
	case mods == input.ModShift && e.Key == input.KeyPageUp:
		return "pageUp"
	case mods == input.ModShift && e.Key == input.KeyPageDown:
		return "pageDown"
	}
	return ""
}

// readPaste reads the clipboard, before the emulator is locked, when
// this frame's input holds a paste shortcut.
func (w *ViewW) readPaste() {
	w.clip = ""
	win := w.c.Window()
	if win == nil {
		return
	}
	for _, e := range w.vs.pend.events {
		if k, ok := e.(input.KeyEvent); ok && k.Down && shortcutAction(k) == "paste" {
			w.clip = win.ReadClipboard()
			return
		}
	}
}

// shortcut runs the application shortcut of key press e, if it is one,
// appending its effects to out. v is locked.
func (w *ViewW) shortcut(v *vt.Terminal, e input.KeyEvent, out *[]effect) bool {
	s := v.Screen()
	_, rows := s.Size()
	action := shortcutAction(e)
	switch action {
	case "":
		return false
	case "pageUp", "pageDown":
		dir := 1
		if action == "pageDown" {
			dir = -1
		}
		if w.t.remote != nil {
			r := w.box.Rect()
			offset, _, visible := w.remoteScroll(s, r)
			w.setRemoteScroll(s, r, offset+dir*max(visible-1, 1))
		} else {
			s.SetViewOffset(s.ViewOffset() + dir*max(rows-1, 1))
		}
	case "copy":
		if txt := w.selectedText(s); txt != "" {
			*out = append(*out, effect{isCopy: true, copy: txt})
		}
	case "paste":
		// The clipboard was read before the lock (readPaste); an empty
		// one pastes nothing, so it neither scrolls nor clears.
		if w.clip != "" {
			*out = append(*out, effect{paste: w.clip})
		} else if w.pasteImage != nil {
			*out = append(*out, effect{image: true})
		}
	case "selectAll":
		w.selectAll(v)
	case "clear":
		w.clear(v)
	}
	return true
}

// clearScreen clears the scrollback and the screen except the cursor's
// line, which moves to the top (xterm.js's Terminal.clear). v is locked.
func clearScreen(v *vt.Terminal) {
	cx, cy, _ := v.Cursor()
	_, rows := v.Screen().Size()
	var b []byte
	if cy > 0 {
		b = append(b, "\x1b["+strconv.Itoa(cy)+"S"...) // scroll the cursor's line to the top
	}
	if rows > 1 {
		b = append(b, "\x1b[2;1H\x1b[J"...) // erase below it
	}
	b = append(b, "\x1b[1;"+strconv.Itoa(cx+1)+"H"...)
	v.Write(b)
	v.Screen().ClearScrollback()
}
