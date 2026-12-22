package ui

import (
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/internal/flexbox"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

// navAbsRect computes the absolute rectangle of n from the solved layout
// (valid after layout even when n was not painted because it scrolled
// out of view).
func navAbsRect(n *node) geom.Rect {
	r := n.ln.Rect
	for p := n.parent; p != nil; p = p.parent {
		if s := p.scroll; s != nil {
			ox, oy := s.shift(p.ln.Rect.Size(), p.ln.Content)
			r.X -= ox
			r.Y -= oy
		}
		r.X += p.ln.Rect.X
		r.Y += p.ln.Rect.Y
	}
	return r
}

// ---------------------------------------------------------------------------
// Affix

type affixState struct {
	affixed bool
	changed bool // a paint-time transition for the next build
}

// AffixW pins its content to the viewport (or to a scroll container) once
// it would scroll past OffsetTop / OffsetBottom.
type AffixW struct {
	_ [0]func()

	c         *Context
	top       float32
	bottom    float32
	hasTop    bool
	hasBottom bool
	target    ID
	st        *affixState
	changed   bool
}

// Affix starts a pinned block (default: offset top 0 in the window). Give
// it Target(scrollBox.ID()) when the page scrolls inside a container.
//
// ConfigProvider.Defaults("Affix", ...) keys: "offsetTop", "offsetBottom"
// (numbers). Element's position="bottom" + offset is OffsetBottom.
func Affix(c *Context) *AffixW {
	a := &AffixW{c: c}
	if v, ok := p2bNum(c, "Affix", "offsetTop"); ok {
		a.OffsetTop(float32(v))
	}
	if v, ok := p2bNum(c, "Affix", "offsetBottom"); ok {
		a.OffsetBottom(float32(v))
	}
	return a
}

// OffsetTop pins the content this far below the top of the viewport.
func (a *AffixW) OffsetTop(px float32) *AffixW { a.top, a.hasTop = px, true; return a }

// OffsetBottom pins the content this far above the bottom of the viewport.
func (a *AffixW) OffsetBottom(px float32) *AffixW { a.bottom, a.hasBottom = px, true; return a }

// Target uses a scroll container (ScrollBox.ID()) as viewport.
func (a *AffixW) Target(id ID) *AffixW { a.target = id; return a }

// Affixed reports whether the content is currently pinned.
func (a *AffixW) Affixed() bool { return a.st != nil && a.st.affixed }

// Changed reports a pin state change on the first build after it was detected.
func (a *AffixW) Changed() bool { return a.changed }

func (a *AffixW) view() geom.Rect {
	c := a.c
	if a.target != 0 {
		if r, ok := c.nextPaintRect(a.target); ok {
			return r
		}
		if r, ok := c.RectOf(a.target); ok {
			return r
		}
	}
	return geom.Rect{W: c.Size().W, H: c.Size().H}
}

// want reports whether content laid out at r should be pinned, and where.
func (a *AffixW) want(r geom.Rect) (bool, float32) {
	v := a.view()
	if !a.hasTop && !a.hasBottom {
		a.hasTop = true
	}
	if a.hasTop && r.Y < v.Y+a.top {
		return true, v.Y + a.top
	}
	if a.hasBottom && r.Bottom() > v.Bottom()-a.bottom {
		return true, v.Bottom() - a.bottom - r.H
	}
	return false, r.Y
}

// Body builds the pinned content.
func (a *AffixW) Body(fn func()) *AffixW {
	c := a.c
	ph := c.add("affix", "")
	ph.ln.Dir = layout.Column
	a.st = state[affixState](c, ph.id, nil)
	a.changed, a.st.changed = a.st.changed, false
	wake := c.wakeScope()
	if !a.st.affixed {
		// In flow: content scrolls with the page until it reaches the edge.
		navBodyScoped(c, ph, ph.id, fn)
		ov := inlineOverlay(c, OverlayOptions{Place: ScreenFill}, func() {})
		ov.n.hit, ov.n.blocks = false, false
		c.afterLayout(ov.n, func() {
			if on, _ := a.want(navAbsRect(ph)); on && !a.st.affixed && !c.checkingLayoutShadow() {
				a.st.affixed, a.st.changed = true, true
				wake()
				c.transitioning = true
			}
		})
		return a
	}
	// Pinned: a placeholder keeps the space; the content lives in a layer.
	var clip, inner *node
	ov := inlineOverlay(c, OverlayOptions{Place: ScreenFill}, func() {
		clip = c.add("affix-clip", "")
		clip.ln.Absolute, clip.ln.Pos = true, flexbox.Pos{Left: 0, Top: 0, Right: layout.Unset, Bottom: layout.Unset}
		clip.ln.Width, clip.ln.Height = 1, 1
		clip.clip = true
		c.body(clip, func() {
			inner = c.add("affix-inner", "")
			inner.ln.Absolute, inner.ln.Pos = true, flexbox.Pos{Left: 0, Top: 0, Right: layout.Unset, Bottom: layout.Unset}
			navBodyScoped(c, inner, ph.id, fn)
		})
	})
	ov.n.hit, ov.n.blocks = false, false
	ph.ln.Measure = func(maxW, maxH float32) geom.Size {
		return c.measureSubtree(ph, inner, maxW, geom.Inf, maxW < geom.Inf, false)
	}
	c.afterLayout(ov.n, func() {
		r := navAbsRect(ph)
		on, y := a.want(r)
		if !on && a.st.affixed && !c.checkingLayoutShadow() {
			a.st.affixed, a.st.changed = false, true
			wake()
			c.transitioning = true
		}
		v := a.view()
		if a.target == 0 {
			v = geom.Rect{W: c.Size().W, H: c.Size().H}
		}
		c.placeLayoutRect(clip, v)
		c.solveLayoutBox(inner, r.W, r.H)
		c.placeLayoutRect(inner, geom.Rect{X: r.X - v.X, Y: y - v.Y, W: r.W, H: r.H})
	})
	return a
}

// ---------------------------------------------------------------------------
// Anchor

// AnchorItem is one link of an Anchor; Key matches an AnchorSection.
type AnchorItem struct {
	Key, Title string
	Children   []AnchorItem
}

type anchorRegistry struct {
	ids map[string]ID
}

var anchorRegKey = hashID("anchor-registry")

func (c *Context) anchorReg() *anchorRegistry {
	r := state[anchorRegistry](c, anchorRegKey, func() anchorRegistry { return anchorRegistry{ids: map[string]ID{}} })
	return r
}

// AnchorSectionW is the section AnchorSection returns; it embeds the
// section's Box.
type AnchorSectionW struct {
	_ [0]func()

	*Box
}

// AnchorSection wraps a block of page content that an Anchor link with the
// same key scrolls to and highlights.
func AnchorSection(c *Context, key string, fn func(), opts ...layout.Option) *AnchorSectionW {
	b := c.box("anchor-section", layout.Column, opts)
	c.anchorReg().ids[key] = b.n.id
	return &AnchorSectionW{Box: b.Body(fn)}
}

type anchorState struct {
	active  string
	clicked string // pinned while the smooth scroll runs
}

// AnchorW is an in-page table of contents that follows scrolling.
type AnchorW struct {
	_ [0]func()

	c          *Context
	items      []AnchorItem
	target     ID
	offset     float32
	bounds     float32
	horizontal bool
	noInk      bool
	rail       int // Type: 0 theme default, 1 underline (rail), 2 default (no rail)
	current    func(active string) string
	shown      string // highlighted key this frame (after CurrentAnchor)
	st         *anchorState
	clicked    string
	changed    bool
}

// Anchor starts a table of contents; call Target with the scroll container
// holding the AnchorSections, then Show.
func Anchor(c *Context, items []AnchorItem) *AnchorW {
	a := needShow(c, &AnchorW{c: c, items: items, bounds: c.ThemeFor(theme.CompAnchor).Components.Anchor.Bounds})
	// ConfigProvider.Defaults("Anchor", ...) keys: "targetOffset" /
	// "offsetTop", "bounds" (numbers), "direction" ("vertical" |
	// "horizontal"), "type" ("default" | "underline").
	a.Direction(Prop(c, "Anchor", "direction", ""))
	a.Type(Prop(c, "Anchor", "type", ""))
	if v, ok := p2bNum(c, "Anchor", "targetOffset"); ok {
		a.offset = float32(v)
	} else if v, ok := p2bNum(c, "Anchor", "offsetTop"); ok {
		a.offset = float32(v)
	}
	if v, ok := p2bNum(c, "Anchor", "bounds"); ok {
		a.bounds = float32(v)
	}
	return a
}

// Target sets the scroll container (ScrollBox.ID()).
func (a *AnchorW) Target(id ID) *AnchorW { a.target = id; return a }

// TargetOffset scrolls sections this far below the container top (fixed
// headers) and uses it for the active test.
func (a *AnchorW) TargetOffset(px float32) *AnchorW { a.offset = px; return a }

// Horizontal lays links out in a row with a bottom ink bar.
func (a *AnchorW) Horizontal() *AnchorW { a.horizontal = true; return a }

// Direction lays the links out "vertical" (default) or "horizontal"
// (antd direction, Element direction).
func (a *AnchorW) Direction(d string) *AnchorW { a.horizontal = d == "horizontal"; return a }

// Bounds sets how close (px) a section's top must come to the offset line
// to become active (antd bounds 5, Element bound 15; default from
// AnchorToken.Bounds).
func (a *AnchorW) Bounds(px float32) *AnchorW { a.bounds = px; return a }

// Type picks Element's look: "underline" draws the rail with a thin
// marker, "default" only a rounded marker. "" follows the theme (Ant and
// shadcn draw the rail, Element does not).
func (a *AnchorW) Type(t string) *AnchorW {
	a.rail = map[string]int{"underline": 1, "default": 2}[t]
	return a
}

// CurrentAnchor customizes the highlighted link (antd getCurrentAnchor):
// fn gets the key scrolling selected and returns the key to highlight.
func (a *AnchorW) CurrentAnchor(fn func(active string) string) *AnchorW { a.current = fn; return a }

// NoInk hides the ink rail (Element "underline" off).
func (a *AnchorW) NoInk() *AnchorW { a.noInk = true; return a }

// Active returns the highlighted key.
func (a *AnchorW) Active() string { return a.shown }

// Clicked returns the key clicked this frame.
func (a *AnchorW) Clicked() string { return a.clicked }

// Changed reports that the active link changed this frame.
func (a *AnchorW) Changed() bool { return a.changed }

func flattenAnchor(items []AnchorItem, level int, out *[]anchorFlat) {
	for _, it := range items {
		*out = append(*out, anchorFlat{it, level})
		flattenAnchor(it.Children, level+1, out)
	}
}

type anchorFlat struct {
	it    AnchorItem
	level int
}

// computeActive picks the last section whose top passed the offset line.
func (a *AnchorW) computeActive(flat []anchorFlat) string {
	c := a.c
	view, ok := c.RectOf(a.target)
	if !ok {
		view = geom.Rect{W: c.Size().W, H: c.Size().H}
	}
	reg := c.anchorReg()
	line := view.Y + a.offset + a.bounds
	best, bestY := "", float32(-1e9)
	for _, f := range flat {
		id, ok := reg.ids[f.it.Key]
		if !ok {
			continue
		}
		r, ok := c.RectOf(id)
		if !ok {
			continue
		}
		if r.Y <= line && r.Y >= bestY {
			best, bestY = f.it.Key, r.Y
		}
	}
	if best == "" && len(flat) > 0 {
		if s := scrollStateOf(c, a.target); s != nil && s.off.Y <= 0 {
			return flat[0].it.Key
		}
	}
	return best
}

// Show builds the anchor.
func (a *AnchorW) Show() *AnchorW {
	a.c.didShow(a)
	c := a.c
	th := c.ThemeFor(theme.CompAnchor)
	tk := &th.Components.Anchor
	var flat []anchorFlat
	flattenAnchor(a.items, 0, &flat)
	b := c.box("anchor", layout.Column, nil)
	b.n.setRole(a11y.RoleNavigation).setName(c.Locale().A11y.Navigation)
	a.st = state[anchorState](c, b.n.id, nil)
	if a.target != 0 {
		navScrollStep(c, a.target)
		if s := scrollStateOf(c, a.target); s != nil {
			painted := s.painted.Y
			wake := c.wakeScope()
			b.Paint(func(_ *paint.List, _ geom.Rect) {
				if s.off.Y != painted {
					wake()
					c.transitioning = true
				}
			})
		}
		tw := state[navScrollTween](c, hashID(a.target, "scroll-tween"), nil)
		if !tw.active {
			a.st.clicked = ""
		}
	}
	prev := a.st.active
	if a.st.clicked != "" {
		a.st.active = a.st.clicked
	} else if act := a.computeActive(flat); act != "" {
		a.st.active = act
	}
	// The highlighted key: CurrentAnchor maps the computed one each frame
	// (antd getCurrentAnchor gets the internal value, not its own output).
	shown := a.st.active
	if a.current != nil {
		shown = a.current(a.st.active)
	}
	a.shown = shown
	var nodes []*node
	var active *node
	link := func(f anchorFlat) {
		it := f.it
		n := c.add("anchor-link", it.Title)
		nodes = append(nodes, n)
		st := c.style(tk.FontSize, text.Regular)
		indent := tk.LinkPaddingInlineStart * float32(1+f.level)
		if a.horizontal {
			indent = 0
		}
		lh := 22 + 2*tk.LinkPaddingBlock
		if f.level > 0 {
			lh = 22 + 2*tk.LinkPaddingBlockNested // antd anchorPaddingBlockSecondary
		}
		n.ln.Measure = func(maxW, _ float32) geom.Size {
			if a.horizontal {
				return geom.Size{W: text.Width(it.Title, st), H: lh}
			}
			return geom.Size{W: indent + text.Width(it.Title, st), H: lh}
		}
		n.ln.NoStretch = a.horizontal
		ia := c.interact(n, true, input.CursorPointer)
		isActive := it.Key == shown
		if isActive {
			active = n
		}
		n.setRole(a11y.RoleLink).stateIf(isActive, a11y.Current)
		if f.level > 0 && c.a11yOn {
			lv := f.level + 1
			n.fill(semFunc(func(s *a11y.Node) { s.Level = lv }))
		}
		if ia.Clicked {
			a.clicked = it.Key
			a.st.clicked = it.Key
			if id, ok := c.anchorReg().ids[it.Key]; ok && a.target != 0 {
				if s := scrollStateOf(c, a.target); s != nil {
					sr, ok1 := c.RectOf(id)
					vr, ok2 := c.RectOf(a.target)
					if ok1 && ok2 {
						navScrollTo(c, a.target, float32(s.off.Y)+sr.Y-vr.Y-a.offset, tk.ScrollDuration)
					}
				}
			}
			c.touch()
		}
		n.registerScrollPainter("AnchorW.Show.func2.3", func(l *paint.List, r geom.Rect) {
			col := tk.LinkColor
			if ia.Hovered() {
				col = tk.LinkHoverColor
			}
			if isActive {
				col = tk.LinkActiveColor
			}
			lay := text.Shape(it.Title, st, c.textOpts(text.Options{NoWrap: true, Ellipsis: true, MaxWidth: r.W - indent}))
			l.Glyphs(geom.Pt(c.inline(r).X(indent, lay.Width), r.Y+(r.H-lay.Height)/2), lay.Glyphs, col)
			if ia.FocusVisible() {
				l.Stroke(r, geom.Rad(th.RadiusSM), 2, th.FocusRing)
			}
		})
	}
	if a.horizontal {
		b.n.ln.Dir = layout.Row
		b.n.ln.Gap = tk.HorizontalGap
	} else {
		b.n.ln.Padding = geom.Insets{Top: tk.PaddingBlock, Bottom: tk.PaddingBlock}
	}
	b.inline(func() {
		for _, f := range flat {
			link(f)
		}
	})
	id := b.n.id
	b.PaintOver(func(l *paint.List, r geom.Rect) {
		if a.noInk && !a.horizontal {
			return
		}
		if a.horizontal {
			navHLine(l, r.X, r.Bottom()-1, r.W, tk.RailColor)
			if active != nil {
				// Logical offset of the active link from the start edge.
				s := c.inline(r)
				off := s.Off(active.abs.X)
				if s.rtl {
					off = s.Off(active.abs.Right())
				}
				x := c.Anim(id, "ink-x", off, th.DurationSlow)
				w := c.Anim(id, "ink-w", active.abs.W, th.DurationSlow)
				l.Fill(s.Rect(x, r.Bottom()-tk.RailWidth, w, tk.RailWidth), geom.Radii{}, tk.InkBarColor)
			}
			return
		}
		rail := tk.RailWidth
		showRail := tk.ShowRail
		iw, ih, irad := tk.InkWidth, tk.InkHeight, tk.InkRadius
		switch a.rail {
		case 1: // Element underline: the rail and a thin square marker
			showRail, iw, irad = true, rail, 0
		case 2:
			showRail = false
		}
		if iw == 0 {
			iw = rail
		}
		// The rail runs along the start edge.
		sp := c.inline(r)
		if showRail {
			l.Fill(geom.Rect{X: sp.X(0, rail), Y: r.Y, W: rail, H: r.H}, geom.Radii{}, tk.RailColor)
		}
		if active != nil {
			y := c.Anim(id, "ink-y", active.abs.Y-r.Y, th.DurationSlow)
			h := ih
			if h == 0 {
				h = 22 // antd: as tall as the link title
			}
			l.Fill(geom.Rect{X: sp.X(0, iw), Y: r.Y + y + (active.abs.H-h)/2, W: iw, H: h}, geom.Rad(min(irad, iw/2)), tk.InkBarColor)
		}
	})
	a.changed = prev != "" && prev != a.st.active
	return a
}
