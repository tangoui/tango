package ui

import (
	"strings"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/theme"
)

// ---------------------------------------------------------------------------
// Conversations (Ant Design X Conversations)

// Conversation is one entry of a Conversations list.
type Conversation struct {
	_ [0]func()

	Key      string
	Title    string     // "" shows Locale.Chat.Untitled
	Time     time.Time  // last activity: groups the list by day unless Group is set
	Group    string     // explicit group label
	Icon     *icon.Icon // leading icon (nil: none)
	Running  bool       // a reply is being generated (spinner)
	Disabled bool
}

type convState struct {
	renaming string // key being renamed
	draft    *Signal[string]
	focusIn  bool        // focus the rename input next frame
	refocus  string      // give focus back to this row after a rename
	lay      *convLayout // row table of the Height form (nil before)
}

// ConversationsW is a list of conversations grouped by time (today,
// yesterday, previous 7 / 30 days, earlier) with selection and hover
// actions to rename (F2) and delete (Delete).
type ConversationsW struct {
	_ [0]func()

	c        *Context
	b        *Box
	st       *convState
	z        *lazy
	loc      *Locale
	items    []Conversation
	active   *Signal[string]
	noGroups bool
	noRename bool
	noDelete bool
	height   float32
	virtual  bool
	req      listScroll

	selected, renamedKey, renamedTitle, deleted string
}

// Conversations adds a conversation list; *active holds the selected key.
// Put it in a Scroll for long lists, or give it Height (and Virtual for
// thousands of conversations).
//
//	cv := ui.Conversations(c, convs, &cur)
//	if k, t, ok := cv.Renamed(); ok { rename(k, t) }
//	if k, ok := cv.Deleted(); ok { remove(k) }
func Conversations(c *Context, items []Conversation, active *Signal[string]) *ConversationsW {
	w := &ConversationsW{c: c, items: items, active: active, loc: c.Locale()}
	w.b = c.box("conversations", layout.Column, nil)
	w.b.n.ln.Gap = 2
	w.b.n.setRole(a11y.RoleListbox).setName(w.loc.Chat.Conversations)
	w.st = state[convState](c, w.b.n.id, func() convState { return convState{draft: NewSignal[string]("")} })
	w.z = c.lazy(w.b.n, w.build)
	return w
}

// NoGroups lists the conversations without group headers.
func (w *ConversationsW) NoGroups() *ConversationsW { w.noGroups = true; return w }

// NoRename hides the rename action.
func (w *ConversationsW) NoRename() *ConversationsW { w.noRename = true; return w }

// NoDelete hides the delete action.
func (w *ConversationsW) NoDelete() *ConversationsW { w.noDelete = true; return w }

// Height fixes the list's height; longer lists scroll inside it. Default
// 0: the list grows with its rows (put it in a Scroll), as before. Call
// it, Virtual and ScrollToKey before Selected, Renamed and Deleted.
func (w *ConversationsW) Height(px float32) *ConversationsW { w.height = max(0, px); return w }

// Virtual builds only the rows in view (and a few past each edge) instead
// of every conversation; it needs Height and is ignored without it. The
// selected row and the row being renamed are always built, and the
// focused row is built on the frame it leaves the view, but focus inside
// a row clipped out of view is lost, as in the non-virtual Height form;
// Up / Down / Home / End move over every conversation and scroll the
// target into view. Rows out of view are missing from the
// accessibility tree (each option reports its position in the whole
// list) and FindText. The group layout is cached by the list's length,
// its first element and the day, and checked against the conversations
// in view every frame, so Time or Group edited in place (a conversation
// moved to today, the slice sorted in place) shows right as it comes into
// view. When the selected key is not in the list (a filtered list without
// the current conversation), every frame scans the list once for it.
func (w *ConversationsW) Virtual() *ConversationsW { w.virtual = true; return w }

// ScrollToKey scrolls the list (needs Height) to the conversation with
// key using align (AlignTop, AlignBottom or AlignAuto) plus offset pixels.
func (w *ConversationsW) ScrollToKey(key string, align string, offset float64) *ConversationsW {
	w.req = listScroll{set: true, key: key, align: align, offset: offset}
	return w
}

// A11yLabel sets the accessible name (default Locale.Chat.Conversations).
func (w *ConversationsW) A11yLabel(s string) *ConversationsW { w.b.n.setName(s); return w }

// Layout applies layout options to the list.
func (w *ConversationsW) Layout(opts ...layout.Option) *ConversationsW {
	w.b.Style(opts...)
	return w
}

// Selected returns the key selected this frame.
func (w *ConversationsW) Selected() (string, bool) { w.z.run(); return w.selected, w.selected != "" }

// Renamed returns the key and new title of a rename committed this frame.
func (w *ConversationsW) Renamed() (key, title string, ok bool) {
	w.z.run()
	return w.renamedKey, w.renamedTitle, w.renamedKey != ""
}

// Deleted returns the key whose delete action was used this frame.
func (w *ConversationsW) Deleted() (string, bool) { w.z.run(); return w.deleted, w.deleted != "" }

// convGroup returns the time group label of t relative to now.
func convGroup(l *Locale, now, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	t = t.In(now.Location())
	switch {
	case !t.Before(today):
		return l.Chat.Today
	case !t.Before(today.AddDate(0, 0, -1)):
		return l.Chat.Yesterday
	case !t.Before(today.AddDate(0, 0, -7)):
		return l.Chat.Last7Days
	case !t.Before(today.AddDate(0, 0, -30)):
		return l.Chat.Last30Days
	}
	return l.Chat.Earlier
}

func (w *ConversationsW) build() {
	c := w.c
	if !w.noGroups && len(w.items) != 0 {
		now := c.Now()
		y, m, d := now.Date()
		c.WakeAt(time.Date(y, m, d+1, 0, 0, 0, 0, now.Location()))
	}
	th := c.ThemeFor(theme.CompChat)
	tk := &th.Components.Chat
	if w.height > 0 {
		w.buildView(th, tk)
		return
	}
	w.buildAll(th, tk)
}

// buildAll builds every row.
func (w *ConversationsW) buildAll(th *theme.Theme, tk *theme.ChatToken) {
	c := w.c
	var nodes []*node
	var ids []ID
	cur := -1
	group := ""
	for i := range w.items {
		it := w.items[i]
		if !w.noGroups {
			g := it.Group
			if g == "" {
				g = convGroup(w.loc, c.now, it.Time)
			}
			if g != group && g != "" {
				group = g
				w.header(th, tk, g, i)
			}
		}
		Key(c, it.Key, func() {
			n := w.item(th, tk, it)
			if n != nil {
				nodes = append(nodes, n)
				ids = append(ids, n.id)
				if w.active != nil && w.active.Get(w.c) == it.Key {
					cur = len(nodes) - 1
				}
			}
		})
	}
	rovingTabStop(nodes, cur)
	if to := rovingStep(c, ids, func(i int) bool { return !nodes[i].disabled }, rovingVertical); to >= 0 {
		navFocus(c, ids[to])
	}
}

// header builds the header of group g above item i.
func (w *ConversationsW) header(th *theme.Theme, tk *theme.ChatToken, g string, i int) {
	c := w.c
	Key(c, "g:"+g, func() {
		in := geom.Insets{Left: 12, Right: 12, Top: 12, Bottom: 4}
		if i == 0 {
			in.Top = 0
		}
		inlineRow(c, func() {
			Text(c, g).Size(th.FontSizeSM).Color(tk.ConvGroupColor).NoWrap()
		}, layout.Padding(in))
	})
}

// item builds one row and returns its node (nil while renaming).
func (w *ConversationsW) item(th *theme.Theme, tk *theme.ChatToken, it Conversation) *node {
	c, st := w.c, w.st
	loc := w.loc
	title := it.Title
	if title == "" {
		title = loc.Chat.Untitled
	}
	if st.renaming == it.Key && !w.noRename {
		w.renameRow(th, tk, it)
		return nil
	}
	row := Row(c, nil, layout.Gap(8), layout.Middle(), layout.H(tk.ConvItemHeight), layout.PadVH(0, 12))
	n := row.n
	sel := w.active != nil && w.active.Get(w.c) == it.Key
	n.label = title
	n.setRole(a11y.RoleOption).setName(title).setState(a11y.Selectable).stateIf(sel, a11y.Selected)
	if it.Disabled {
		n.disabled = true
	}
	ia := c.interact(n, true, input.CursorPointer)
	if st.refocus == it.Key {
		st.refocus = ""
		if c.focusedOn(0) {
			navFocus(c, n.id)
		}
	}
	hovered := func() bool { return ia.Hovered() || c.pointerOver(n.id) }
	row.Radius(tk.ConvItemRadius)
	base := n.paint
	n.paint = func(l *paint.List, r geom.Rect) {
		switch {
		case sel:
			row.Bg(tk.ConvActiveBg)
		case !it.Disabled && hovered():
			row.Bg(tk.ConvHoverBg)
		default:
			row.Bg(theme.Color{})
		}
		base(l, r)
	}
	n.over = func(l *paint.List, r geom.Rect) {
		if ia.FocusVisible() {
			drawFocusRing(l, th, r, geom.Rad(tk.ConvItemRadius))
		}
	}
	if ia.Clicked && !it.Disabled && !sel {
		if w.active != nil {
			w.active.Set(it.Key)
		}
		w.selected = it.Key
		c.touch()
	}
	// Keyboard actions on the focused row.
	for _, k := range msTakeKeys(c, n.id, func(k input.KeyEvent) bool {
		return (k.Key == input.KeyF2 && !w.noRename) || ((k.Key == input.KeyDelete || k.Key == input.KeyBackspace) && !w.noDelete && k.Mods == 0)
	}) {
		if k.Key == input.KeyF2 {
			w.startRename(it.Key, it.Title)
		} else {
			w.deleted = it.Key
		}
	}
	col := th.Text
	switch {
	case it.Disabled:
		col = th.TextDisabled
	case sel:
		col = tk.ConvActiveColor
	}
	c.inlineBody(n, func() {
		if it.Running || it.Icon != nil {
			ic := c.add("conv-icon", "")
			ic.aHidden = true
			ic.ln.Width, ic.ln.Height = 16, 16
			running, glyph := it.Running, it.Icon
			ic.paint = func(l *paint.List, r geom.Rect) {
				if running {
					c.paintIcon(l, icon.Loading, r, th.Primary.Base, spinAngle(c))
					return
				}
				c.paintIcon(l, glyph, r, col, 0)
			}
			if running {
				n.setState(a11y.Busy)
			}
		}
		t := Text(c, title).Color(col).Ellipsis().Layout(layout.Grow(1), layout.Basis(0), layout.MinW(0))
		t.n.aHidden = true
		if (!w.noRename || !w.noDelete) && !it.Disabled {
			wake := c.wakeScope()
			c.body(n, func() { w.rowActions(n, ia, it, wake) })
		}
	})
	return n
}

func (w *ConversationsW) rowActions(n *node, ia Interaction, it Conversation, wake func()) {
	c, loc := w.c, w.loc
	visible := func() bool {
		return ia.Hovered() || c.nodeState(nodePointerBounds, n.id) || c.nodeHasFocus(n)
	}
	show := visible()
	changed := func() bool { return visible() != show }
	c.watchVisual(nodePointerStructure, n.id, changed)
	c.watchVisual(nodeFocusStructure, n.id, changed)
	if !show {
		return
	}
	action := func(ic *icon.Icon, label string) bool {
		var clicked bool
		Tooltip(c, label, func() {
			b := IconButton(c, ic, label).Size(24, 14)
			b.n.noTab, b.n.aKbd = true, true // F2 / Delete on the row
			clicked = b.Clicked()
		})
		return clicked
	}
	if !w.noRename && action(icon.Edit, loc.Chat.Rename) {
		w.startRename(it.Key, it.Title)
		wake()
	}
	if !w.noDelete && action(icon.Delete, loc.Delete) {
		w.deleted = it.Key
	}
}

func (w *ConversationsW) startRename(key, title string) {
	w.st.renaming = key
	w.st.draft.Set(title)
	w.st.focusIn = true
	w.c.touch()
}

func (w *ConversationsW) renameRow(th *theme.Theme, tk *theme.ChatToken, it Conversation) {
	c, st := w.c, w.st
	in := Input(c, st.draft).Size(Small).A11yLabel(w.loc.Chat.Rename).
		Layout(layout.H(tk.ConvItemHeight-4), layout.Margin(geom.Insets{Top: 2, Bottom: 2}))
	id := in.ID()
	if st.focusIn {
		st.focusIn = false
		c.SetFocus(id)
		return
	}
	commit := in.Submitted() || !c.focusedOn(id)
	if c.focusedOn(id) && c.Escape() {
		st.renaming, st.refocus = "", it.Key
		c.SetFocus(0)
		return
	}
	if commit {
		t := strings.TrimSpace(st.draft.Get(w.c))
		if t != "" && t != it.Title {
			w.renamedKey, w.renamedTitle = it.Key, t
		}
		if c.focusedOn(id) {
			st.refocus = it.Key
			c.SetFocus(0)
		}
		st.renaming = ""
		c.touch()
	}
}
