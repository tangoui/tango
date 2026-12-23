package ui

import (
	"math"
	"strconv"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

// StepItem is one entry of Steps.
type StepItem struct {
	_ [0]func()

	Title    string
	SubTitle string
	// Description is the text under the title.
	//
	// Deprecated: use Content (antd 6 items[].content).
	Description string
	Content     string     // text under the title (antd 6 content); wins over Description
	Icon        *icon.Icon // custom icon replaces the numbered circle
	Status      string     // override: "wait", "process", "finish", "error"
	Disabled    bool       // not clickable
}

// StepsW shows progress through a sequence: horizontal / vertical, dot
// style, small size, label placement, custom icons and clickable steps.
type StepsW struct {
	_ [0]func()

	c         *Context
	items     []StepItem
	current   int
	cur       *Signal[int]
	status    string
	vertical  bool
	dot       bool
	size      ControlSize
	sizeSet   bool
	labelVert bool
	changed   bool
	finish    string  // Element finish-status ("finish" or "success")
	nav       bool    // navigation type (Element simple)
	percent   float64 // progress of the current step (<0: none)
	kind      string  // "inline" or "panel"; "" for the default and navigation types
	dotFn     func(l *paint.List, d StepDot)
	th        *theme.Theme      // c.ThemeFor(theme.CompSteps), set by Show
	tk        *theme.StepsToken // &th.Components.Steps
	src       []StepItem        // the items as given (items holds the displayed ones)
	initial   int               // Initial: number of the first step - 1
	maxCount  int               // MaxCount (>= 3; 0: all)
	origin    []int             // display index -> index in src (-1: ellipsis); nil: identity
	outlined  bool              // Variant("outlined")
}

// Steps starts a step bar; chain options, then Show:
//
//	ui.Steps(c, items).Current(1).Status("error").Show()
//
// ConfigProvider.Defaults("Steps", ...) keys: "type" ("default" |
// "navigation" | "inline" | "panel" | "dot"), "size" (ControlSize or
// "small"), "orientation" / "direction" ("vertical"), "titlePlacement" /
// "labelPlacement" ("vertical"), "variant" ("filled" | "outlined"),
// "progressDot" (bool), "maxCount" (int). The antd 6 names (orientation,
// titlePlacement, type "dot", items[].content) win over the deprecated
// ones.
//
// Out-of-range Current values are kept: below 0 every step waits, past
// the last one every step is finished (antd).
func Steps(c *Context, items []StepItem) *StepsW {
	s := needShow(c, &StepsW{c: c, items: items, src: items, finish: "finish", percent: -1})
	s.Type(Prop(c, "Steps", "type", ""))
	if v, ok := c.ConfigProp("Steps", "size"); ok {
		if sz, ok := v.(ControlSize); ok {
			s.size, s.sizeSet = sz, true
		}
	}
	if Prop(c, "Steps", "labelPlacement", "") == "vertical" {
		s.labelVert = true
	}
	s.defaults() // size names, direction, progressDot
	if v := Prop(c, "Steps", "orientation", ""); v != "" {
		s.Orientation(v)
	}
	if v := Prop(c, "Steps", "titlePlacement", ""); v != "" {
		s.TitlePlacement(v)
	}
	s.Variant(Prop(c, "Steps", "variant", ""))
	s.MaxCount(Prop(c, "Steps", "maxCount", 0))
	return s
}

// Orientation lays the steps out "horizontal" (default) or "vertical"
// (antd 6 orientation; direction is its deprecated name).
func (s *StepsW) Orientation(o string) *StepsW { s.vertical = o == "vertical"; return s }

// TitlePlacement puts the titles beside the icons ("horizontal", default)
// or under them ("vertical"; antd 6 titlePlacement, labelPlacement
// deprecated). Dot steps always put them under.
func (s *StepsW) TitlePlacement(p string) *StepsW {
	s.labelVert = p == "vertical" || s.dot
	return s
}

// Variant picks "filled" (default) or "outlined" icons (antd 6 variant:
// outlined icons are rings in the status color on the container
// background, the current one on a light primary fill).
func (s *StepsW) Variant(v string) *StepsW { s.outlined = v == "outlined"; return s }

// Initial numbers the steps from initial+1; Current, Clickable and the
// bound value count from it too (antd initial).
func (s *StepsW) Initial(n int) *StepsW { s.initial = n; return s }

// MaxCount shows at most n steps (n >= 3; antd 6.7 maxCount): the first,
// the last and the current step stay, the nearest ones fill the other
// slots and each hidden range becomes a disabled ellipsis step whose
// status sums it up (error if any hidden step failed, finish if all are
// done).
func (s *StepsW) MaxCount(n int) *StepsW {
	s.maxCount = 0
	if n >= 3 {
		s.maxCount = n
	}
	return s
}

// prepare maps the given items to the displayed ones (Content, MaxCount)
// and the current value to a display index.
func (s *StepsW) prepare() {
	rel := s.current - s.initial
	items := make([]StepItem, len(s.src))
	for i, it := range s.src {
		items[i] = it
		if it.Content != "" {
			items[i].Description = it.Content
		}
	}
	s.items, s.origin, s.current = items, nil, rel
	n := len(items)
	if s.maxCount < 3 || n <= s.maxCount {
		return
	}
	// antd steps/useDisplaySteps.js getCollapsedIndexes.
	safe := max(0, min(rel, n-1))
	keep := map[int]bool{0: true, safe: true, n - 1: true}
	for d := 1; len(keep) < s.maxCount && d < n; d++ {
		for _, i := range []int{safe - d, safe + d, d, n - 1 - d} {
			if len(keep) >= s.maxCount {
				break
			}
			if i >= 0 && i < n {
				keep[i] = true
			}
		}
	}
	var disp []StepItem
	prev := -1
	for i := 0; i < n; i++ {
		if !keep[i] {
			continue
		}
		if prev >= 0 && i-prev > 1 {
			st := "wait"
			if i-1 < rel {
				st = "finish"
			}
			for _, h := range s.src[prev+1 : i] {
				if h.Status == "error" {
					st = "error"
				}
			}
			disp = append(disp, StepItem{Title: s.c.Locale().More, Icon: icon.More, Status: st, Disabled: true})
			s.origin = append(s.origin, -1)
		}
		disp = append(disp, items[i])
		s.origin = append(s.origin, i)
		prev = i
	}
	s.items, s.current = disp, rel
	for d, o := range s.origin {
		if o == rel {
			s.current = d
		}
	}
}

// num is the number shown in display step i.
func (s *StepsW) num(i int) string {
	if s.origin != nil {
		i = s.origin[i]
	}
	return strconv.Itoa(s.initial + i + 1)
}

// pick moves the bound current step to display step i (a click).
func (s *StepsW) pick(i int) {
	if s.origin != nil {
		i = s.origin[i]
	}
	if v := s.initial + i; s.cur.Get(s.c) != v {
		s.cur.Set(v)
		s.changed = true
		s.c.touch()
	}
}

// Type selects "default", "navigation" (Ant type="navigation": steps as
// tabs with chevrons, the current one underlined; Element's simple steps
// look the same way in the Element theme; "simple" is accepted too),
// "inline" (see Inline) or "panel" (see Panel).
func (s *StepsW) Type(t string) *StepsW {
	s.nav = t == "navigation" || t == "simple"
	s.kind = ""
	if t == "inline" || t == "panel" {
		s.kind = t
	}
	if t == "dot" {
		s.Dot()
	}
	return s
}

// Inline uses the inline type (Ant type="inline"): a compact row of small
// dots on a line with the titles under them, sized to its content so it
// fits inside list rows and cards. Descriptions are not drawn; they stay
// in the accessible description.
func (s *StepsW) Inline() *StepsW { return s.Type("inline") }

// Panel uses the panel type (Ant type="panel"): every step is an
// arrow-shaped panel sharing the row, the current one highlighted.
func (s *StepsW) Panel() *StepsW { return s.Type("panel") }

// StepDot describes one dot to a custom dot renderer (DotRender).
type StepDot struct {
	_      [0]func()
	Index  int         // 0-based step index
	Status string      // "wait", "process", "finish", "error" or the finish status ("success")
	Title  string      // the step's title
	Rect   geom.Rect   // the area of the default dot; draw around its center
	Color  theme.Color // the default dot color for Status
	// Default draws the standard dot, so a renderer can decorate it.
	Default func()
}

// DotRender uses the dot style with dots drawn by fn (Ant progressDot as a
// function). fn gets the step index and status with the dot's rectangle,
// and may call d.Default to draw the standard dot first. It also draws
// the dots of the inline type.
//
//	ui.Steps(c, items).Current(1).DotRender(func(l *paint.List, d ui.StepDot) {
//		d.Default()
//		if d.Status == "process" {
//			p := d.Rect.Center()
//			l.StrokePath(paint.NewPath().Circle(p.X, p.Y, 8), paint.StrokeStyle{Width: 1}, d.Color)
//		}
//	})
func (s *StepsW) DotRender(fn func(l *paint.List, d StepDot)) *StepsW {
	s.dotFn = fn
	if s.kind != "inline" {
		s.Dot()
	}
	return s
}

// Percent shows the progress (0..100) of the current step as a ring
// around its icon (Ant percent).
func (s *StepsW) Percent(p float64) *StepsW { s.percent = max(0, min(100, p)); return s }

// Current sets the 0-based current step.
func (s *StepsW) Current(i int) *StepsW { s.current = i; return s }

// Clickable binds the current step and lets the user click any step.
func (s *StepsW) Clickable(cur *Signal[int]) *StepsW { s.cur = cur; s.current = cur.Get(s.c); return s }

// Status sets the status of the current step ("process", "error", "finish", "wait").
func (s *StepsW) Status(st string) *StepsW { s.status = st; return s }

// FinishStatus sets the status shown by finished steps ("success" paints
// them green, Element finish-status).
func (s *StepsW) FinishStatus(st string) *StepsW { s.finish = st; return s }

// Vertical stacks the steps.
//
// Deprecated: use Orientation("vertical") (antd 6 orientation).
func (s *StepsW) Vertical() *StepsW { s.vertical = true; return s }

// Dot uses the dot style (labels under the dots).
//
// Deprecated: use Type("dot") (antd 6 type="dot", progressDot deprecated).
func (s *StepsW) Dot() *StepsW { s.dot = true; s.labelVert = true; return s }

// Small uses the small size.
func (s *StepsW) Small() *StepsW { s.size, s.sizeSet = Small, true; return s }

// Size sets the size (Small or Middle).
func (s *StepsW) Size(sz ControlSize) *StepsW { s.size, s.sizeSet = sz, true; return s }

// LabelVertical puts titles under the icons.
//
// Deprecated: use TitlePlacement("vertical").
func (s *StepsW) LabelVertical() *StepsW { s.labelVert = true; return s }

// Changed reports a click on another step.
func (s *StepsW) Changed() bool { return s.changed }

func (s *StepsW) statusOf(i int) string {
	it := s.items[i]
	if it.Status != "" {
		return it.Status
	}
	switch {
	case i < s.current:
		return s.finish
	case i == s.current:
		if s.status != "" {
			return s.status
		}
		return "process"
	}
	return "wait"
}

type stepColors struct {
	iconBg, iconFg, iconBorder theme.Color
	title, desc, tail          theme.Color
}

func (s *StepsW) colors(st string, hover bool) stepColors {
	tk := s.tk
	var k stepColors
	switch st {
	case "process":
		k = stepColors{tk.ProcessIconBg, tk.ProcessIconColor, tk.ProcessIconBorderColor, tk.ProcessTitleColor, tk.ProcessDescriptionColor, tk.TailColor}
	case "finish":
		k = stepColors{tk.FinishIconBg, tk.FinishIconColor, tk.FinishIconBorderColor, tk.FinishTitleColor, tk.FinishDescriptionColor, tk.FinishTailColor}
	case "success":
		k = stepColors{tk.SuccessIconBg, tk.SuccessIconColor, tk.SuccessIconBorderColor, tk.SuccessTitleColor, tk.SuccessDescriptionColor, tk.SuccessTailColor}
	case "error":
		k = stepColors{tk.ErrorIconBg, tk.ErrorIconColor, tk.ErrorIconBorderColor, tk.ErrorTitleColor, tk.ErrorDescriptionColor, tk.TailColor}
	default:
		k = stepColors{tk.WaitIconBg, tk.WaitIconColor, tk.WaitIconBorderColor, tk.WaitTitleColor, tk.WaitDescriptionColor, tk.TailColor}
	}
	outlined := s.outlined && tk.OutlinedIconBg.A > 0
	if outlined {
		// antd outlined variant (themes whose icons are rings already
		// leave OutlinedIconBg zero).
		col := s.dotColor(st)
		if st == "success" {
			col = tk.SuccessIconColor
		}
		k.iconBg, k.iconFg, k.iconBorder = tk.OutlinedIconBg, col, col
		if s.th.Flavor == theme.StyleArco && st == "wait" {
			// steps-circle-color-item-icon-text_wait; the dot retains its fill token.
			k.iconFg = s.th.TextSecondary
		}
		if st == "process" {
			k.iconBg = tk.OutlinedActiveIconBg
		}
	}
	if !hover || st == "process" {
		return k
	}
	if outlined {
		// antd status.js outlined hover: colorPrimaryHover ring and glyph
		// (colorErrorHover for a failed step), texts colorPrimaryHover.
		hc := tk.OutlinedHoverColor
		if st == "error" {
			hc = tk.OutlinedErrorHoverColor
		}
		k.iconFg, k.iconBorder = hc, hc
		k.title, k.desc = tk.HoverColor, tk.HoverColor
		if st == "error" {
			k.title, k.desc = hc, hc
		}
		return k
	}
	// Which parts of a clickable step follow the pointer differs by design
	// system: Element highlights waiting steps only; shadcn the title (and
	// a waiting step's icon); Ant the title and description (and a waiting
	// step's icon).
	switch s.th.Flavor {
	case theme.Element:
		if st == "wait" {
			k.title, k.desc, k.iconFg, k.iconBorder = tk.HoverColor, tk.HoverColor, tk.HoverColor, tk.HoverIconBorderColor
		}
	case theme.StyleShadcn:
		k.title = tk.HoverColor
		if st == "wait" {
			k.iconFg, k.iconBorder = tk.HoverColor, tk.HoverIconBorderColor
		}
	default:
		k.title, k.desc = tk.HoverColor, tk.HoverColor
		if st == "wait" {
			// antd filled: colorPrimary glyph, transparent border.
			k.iconFg, k.iconBorder = tk.FinishIconColor, tk.HoverIconBorderColor
		}
		if tk.HoverIconBg.A > 0 && (st == "wait" || st == "finish") {
			k.iconBg = tk.HoverIconBg
		}
	}
	return k
}

// dotColor is the color of a dot or custom icon in Ant / shadcn steps.
func (s *StepsW) dotColor(st string) theme.Color {
	switch st {
	case "process", "finish":
		return s.tk.DotActiveColor
	case "error":
		return s.tk.DotErrorColor
	}
	return s.tk.DotWaitColor
}

// Show builds the steps.
func (s *StepsW) Show() *StepsW {
	s.c.didShow(s)
	c := s.c
	if !s.sizeSet {
		if sz, ok := c.ComponentSize(); ok && sz == Small {
			s.size = Small
		}
	}
	if s.cur != nil {
		s.current = s.cur.Get(s.c)
	}
	s.prepare()
	s.th = c.ThemeFor(theme.CompSteps)
	s.tk = &s.th.Components.Steps
	dir := layout.Row
	if s.vertical {
		dir = layout.Column
	}
	b := c.box("steps", dir, nil)
	b.n.setRole(a11y.RoleList).setName(c.Locale().Steps)
	if s.vertical {
		b.n.setState(a11y.Vertical)
	} else {
		b.n.setState(a11y.Horizontal)
	}
	b.n.ln.Align = layout.AlignStart
	if s.vertical {
		b.n.ln.Align = layout.AlignStretch
	}
	switch {
	case s.vertical:
	case s.kind == "inline":
		b.Style(layout.Self(layout.AlignStart)) // sized to the content (inline-flex)
	case s.kind == "panel":
		b.Style(layout.AlignItems(layout.AlignStretch), layout.Gap(s.tk.PanelGap))
	}
	if s.nav && !s.vertical {
		b.n.ln.Align = layout.AlignStretch
		if navEl(c) {
			// Element simple: a light rounded strip, 13px / 8% padding.
			b.n.ln.Padding = geom.VH(13, 0)
			if r, ok := c.RectOf(b.n.id); ok {
				b.n.ln.Padding.Left, b.n.ln.Padding.Right = r.W*0.08, r.W*0.08
			}
			b.Bg(s.tk.NavBg).Radius(s.tk.NavRadius)
		}
	}
	b.inline(func() {
		for i := range s.items {
			switch {
			case s.vertical:
				s.item(i)
			case s.kind == "inline":
				s.inlineItem(i)
			case s.kind == "panel":
				s.panelItem(i)
			case s.nav:
				s.navItem(i)
			default:
				s.item(i)
			}
		}
	})
	return s
}

// stepSem marks step node n (shared by both step styles).
func (s *StepsW) stepSem(n *node, i int, it StepItem) {
	c := s.c
	n.setRole(a11y.RoleListItem).setName(it.Title).stateIf(i == s.current, a11y.Current)
	if s.statusOf(i) == "error" {
		n.setState(a11y.Invalid)
	}
	if s.cur != nil {
		n.setRole(a11y.RoleButton).setName(it.Title)
		if it.Disabled {
			n.disabled = true
		}
	}
	if c.a11yOn {
		pos, size := i+1, len(s.items)
		pct := s.percent
		cur := i == s.current
		n.fill(semFunc(func(sn *a11y.Node) {
			sn.PosInSet, sn.SetSize = pos, size
			if it.SubTitle != "" && it.Description != "" {
				sn.Description = it.SubTitle + " " + it.Description
			} else {
				sn.Description = it.SubTitle + it.Description
			}
			if cur && pct >= 0 {
				sn.Value = strconv.FormatFloat(pct, 'f', -1, 64) + "%"
			}
		}))
	}
}

// drawPercent paints the progress ring of the current step around ir.
func (s *StepsW) drawPercent(l *paint.List, ir geom.Rect) {
	tk := s.tk
	cx, cy := ir.X+ir.W/2, ir.Y+ir.H/2
	rad := ir.W/2 + 4
	l.StrokePath(paint.NewPath().Circle(cx, cy, rad), paint.StrokeStyle{Width: 2}, tk.ProgressTrailColor)
	if s.percent > 0 {
		l.StrokePath(paint.NewPath().Arc(cx, cy, rad, -math.Pi/2, 2*math.Pi*s.percent/100), paint.StrokeStyle{Width: 2, Cap: paint.CapRound}, tk.ProgressColor)
	}
}

// navItem builds a step of the navigation type: icon and title centered
// in an equal share of the row, a chevron toward the next step and the
// current step underlined (Ant); Element's simple style puts the chevron
// in the gap and has no underline.
func (s *StepsW) navItem(i int) {
	c, th, tk := s.c, s.th, s.tk
	el := navEl(c)
	it := s.items[i]
	last := i == len(s.items)-1
	n := c.add("step", it.Title)
	s.stepSem(n, i, it)
	small := s.size == Small
	tst := c.style(tk.NavTitleFontSize, text.Regular)
	is, nfs := tk.NavIconSize, tk.NavIconFontSize
	if small {
		tst = c.style(tk.NavTitleFontSizeSM, text.Regular)
		is, nfs = tk.NavIconSizeSM, tk.NavIconFontSizeSM
	}
	sst := c.style(th.FontSize, text.Regular)
	dst := c.style(tk.DescriptionFontSize, text.Regular)
	clickable := s.cur != nil && !it.Disabled
	var ia Interaction
	if clickable {
		ia = c.interact(n, true, input.CursorPointer)
		if ia.Clicked {
			s.pick(i)
		}
	}
	n.setName(it.Title)
	contentW := func() float32 {
		w := text.Width(it.Title, tst)
		if it.SubTitle != "" {
			w += 8 + text.Width(it.SubTitle, sst)
		}
		if it.Description != "" {
			w = max(w, text.Width(it.Description, dst))
		}
		return is + 8 + w
	}
	padV := float32(12)
	if el {
		padV = 0
	}
	n.ln.Measure = func(_, _ float32) geom.Size {
		h := max(is, tst.LineHeight)
		if it.Description != "" {
			h = max(is, tst.LineHeight+dst.LineHeight)
		}
		return geom.Size{W: contentW() + 32, H: h + 2*padV}
	}
	n.ln.Grow, n.ln.Shrink, n.ln.MinW = 1, 1, 0
	if el && last {
		n.ln.Grow = 0
	}
	cur := i == s.current
	n.registerScrollPainter("StepsW.navItem.func3", func(l *paint.List, r geom.Rect) {
		l.Transform(geom.Translate(r.X, r.Y))
		defer l.Pop()
		r.X, r.Y = 0, 0
		st := s.statusOf(i)
		hov := clickable && ia.Hovered() && !cur
		k := s.colors(st, hov)
		cw := contentW()
		x := r.X + (r.W-cw)/2
		if el {
			x = r.X
		}
		x = max(r.X, x)
		top := r.Y + padV
		h := r.H - 2*padV
		ir := geom.Rect{X: x, Y: top + (min(h, max(is, tst.LineHeight))-is)/2, W: is, H: is}
		if it.Description != "" {
			ir.Y = top
		}
		// Positions are worked out left to right; px / pr mirror them in
		// RTL (icon, then title towards the end, chevron at the end).
		px, pr := stepsMirror(c, r)
		irL := ir
		ir = pr(ir)
		// Icon.
		switch {
		case it.Icon != nil:
			c.paintIcon(l, it.Icon, ir.Expand(-2), k.iconFg, 0)
		case el:
			l.Stroke(ir, geom.Rad(is/2), 1, k.iconBorder)
			switch st {
			case "finish", "success":
				icon.Draw(l, icon.Check, ir.Expand(-3), k.iconFg, 0)
			case "error":
				icon.Draw(l, icon.Close, ir.Expand(-3), k.iconFg, 0)
			default:
				lay := navLabel(c, s.num(i), nfs, text.Regular)
				l.Glyphs(geom.Pt(ir.X+(ir.W-lay.Width)/2, ir.Y+(ir.H-lay.Height)/2), lay.Glyphs, k.iconFg)
			}
		default:
			l.Fill(ir, geom.Rad(is/2), k.iconBg)
			switch st {
			case "finish", "success":
				icon.Draw(l, icon.Check, ir.Expand(-is*0.27), k.iconFg, 0)
			case "error":
				icon.Draw(l, icon.Close, ir.Expand(-is*0.27), k.iconFg, 0)
			default:
				lay := navLabel(c, s.num(i), nfs, text.Regular)
				l.Glyphs(geom.Pt(ir.X+(ir.W-lay.Width)/2, ir.Y+(ir.H-lay.Height)/2), lay.Glyphs, k.iconFg)
			}
		}
		if cur && s.percent >= 0 && !el {
			s.drawPercent(l, ir)
		}
		// Title, sub title, description.
		tx := irL.Right() + 8
		ty := top + (min(h, max(is, tst.LineHeight))-tst.LineHeight)/2
		if it.Description != "" {
			ty = top
		}
		tl := text.Shape(it.Title, tst, c.textOpts(text.Options{NoWrap: true, Ellipsis: true, MaxWidth: max(0, r.Right()-tx-16)}))
		l.Glyphs(geom.Pt(px(tx, tl.Width), ty), tl.Glyphs, k.title)
		if it.SubTitle != "" {
			sub := text.Shape(it.SubTitle, sst, c.textOpts(text.Options{NoWrap: true}))
			l.Glyphs(geom.Pt(px(tx+tl.Width+8, sub.Width), ty+(tst.LineHeight-sub.Height)/2), sub.Glyphs, tk.SubTitleColor)
		}
		if it.Description != "" {
			dl := text.Shape(it.Description, dst, c.textOpts(text.Options{NoWrap: true, Ellipsis: true, MaxWidth: max(0, r.Right()-tx-16)}))
			l.Glyphs(geom.Pt(px(tx, dl.Width), ty+tst.LineHeight), dl.Glyphs, k.desc)
		}
		// Chevron toward the next step (mirrored in RTL).
		if !last {
			col := tk.NavArrowColor
			ax := r.Right() - 6
			if el {
				ax = r.Right() - 16
			}
			cy := r.Y + r.H/2
			p := paint.NewPath().MoveTo(px(ax-5, 0), cy-9).LineTo(px(ax+1, 0), cy).LineTo(px(ax-5, 0), cy+9)
			l.StrokePath(p, paint.StrokeStyle{Width: 1}, col)
		}
		// The current step is underlined (Ant).
		if !el {
			a := c.Anim(n.id, "ink", b2f(cur), th.DurationMid)
			if a > 0 {
				w := r.W * a
				l.Fill(geom.Rect{X: r.X + (r.W-w)/2, Y: r.Bottom() - 2, W: w, H: 2}, geom.Radii{}, tk.NavInkBarColor)
			}
		}
		if clickable && ia.FocusVisible() {
			l.Stroke(r.Expand(-1), geom.Rad(th.RadiusSM), 2, th.FocusRing)
		}
	})
}

// stepsMirror returns helpers that map an x (or rectangle) worked out left
// to right inside r to its physical position: unchanged in LTR, reflected
// about r's center in RTL. Text keeps its shape; only its origin moves.
func stepsMirror(c *Context, r geom.Rect) (px func(x, w float32) float32, pr func(geom.Rect) geom.Rect) {
	px = func(x, _ float32) float32 { return x }
	if c.IsRTL() {
		px = func(x, w float32) float32 { return 2*r.X + r.W - x - w }
	}
	pr = func(q geom.Rect) geom.Rect { q.X = px(q.X, q.W); return q }
	return
}

func (s *StepsW) iconSize() float32 {
	if s.size == Small {
		return s.tk.IconSizeSM
	}
	return s.tk.IconSize
}

func (s *StepsW) item(i int) {
	c, th, tk := s.c, s.th, s.tk
	el := navEl(c)
	it := s.items[i]
	last := i == len(s.items)-1
	n := c.add("step", it.Title)
	small := s.size == Small
	titleSize, nfs := tk.TitleFontSize, tk.IconFontSize
	if small {
		titleSize, nfs = tk.TitleFontSizeSM, tk.IconFontSizeSM
	}
	titleW := text.Regular
	tst := c.style(titleSize, titleW)
	dst := c.style(tk.DescriptionFontSize, text.Regular)
	sst := c.style(th.FontSize, text.Regular)
	is := s.iconSize()
	if s.dot {
		is = tk.DotSize
	}
	vertLabels := (s.labelVert || el) && !s.vertical
	clickable := s.cur != nil && !it.Disabled
	var ia Interaction
	// Steps are list items; clickable ones are buttons (numbered within
	// the list by semantics) and the current step is marked Current.
	s.stepSem(n, i, it)
	if clickable {
		ia = c.interact(n, true, input.CursorPointer)
		if ia.Clicked {
			s.pick(i)
		}
	}
	n.setName(it.Title)
	descMaxW := tk.DescriptionMaxWidth
	if s.vertical {
		n.ln.Measure = func(maxW, _ float32) geom.Size {
			h := max(is, tst.LineHeight)
			if it.Description != "" {
				lay := text.Shape(it.Description, dst, text.Options{MaxWidth: max(40, maxW-is-16)})
				h = tst.LineHeight + lay.Height
				if el {
					h += 4
				}
			}
			if !last {
				h += 24
				if s.dot {
					h += 0
				}
			}
			if s.dot && !last {
				h = max(h, 22+24)
			}
			return geom.Size{W: maxW, H: max(h, is)}
		}
	} else {
		n.ln.Measure = func(_, _ float32) geom.Size {
			tw := text.Width(it.Title, tst)
			if it.SubTitle != "" {
				tw += 8 + text.Width(it.SubTitle, sst)
			}
			dw := float32(0)
			if it.Description != "" {
				dw = min(descMaxW, text.Width(it.Description, dst))
			}
			if vertLabels {
				w := max(tw, dw, is)
				h := is + 8 + tst.LineHeight
				if el {
					h = is + 14 + tst.LineHeight
				}
				if it.Description != "" {
					h += dst.LineHeight * 2
				}
				if !el {
					w = max(w, 140)
				}
				return geom.Size{W: w, H: h}
			}
			w := is + 8 + max(tw, dw)
			h := max(is, tst.LineHeight)
			if it.Description != "" {
				lay := text.Shape(it.Description, dst, text.Options{MaxWidth: descMaxW})
				h = max(is, tst.LineHeight) + lay.Height
			}
			return geom.Size{W: w + 16, H: h}
		}
		if !last || (vertLabels && !el) {
			n.ln.Grow = 1
			n.ln.Shrink = 1
			n.ln.MinW = 0
			if !vertLabels {
				n.ln.Margin.Right = 16
			}
		}
	}
	id := n.id
	n.registerScrollPainter("StepsW.item.func3", func(l *paint.List, r geom.Rect) {
		l.Transform(geom.Translate(r.X, r.Y))
		defer l.Pop()
		r.X, r.Y = 0, 0
		st := s.statusOf(i)
		hov := clickable && ia.Hovered() && i != s.current
		k := s.colors(st, hov)
		_ = c.Anim(id, "hover", b2f(hov), th.DurationMid)
		var ir geom.Rect
		switch {
		case s.vertical:
			ir = geom.Rect{X: r.X, Y: r.Y, W: is, H: is}
			if s.dot {
				ir = geom.Rect{X: r.X + 4, Y: r.Y + 7, W: 8, H: 8}
			}
		case vertLabels:
			cx := r.X + r.W/2
			if el {
				cx = r.X + is/2
			}
			ir = geom.Rect{X: cx - is/2, Y: r.Y, W: is, H: is}
			if s.dot {
				ir.Y = r.Y + 2
			}
		default:
			ir = geom.Rect{X: r.X, Y: r.Y, W: is, H: is}
		}
		// Positions are worked out left to right; px / pr mirror them in
		// RTL (the layout mirrors the order of the steps).
		px, pr := stepsMirror(c, r)
		// Tail line.
		if !last {
			lineW := tk.TailWidth
			if s.dot && !s.vertical {
				lineW = tk.DotTailWidth
			}
			switch {
			case s.vertical:
				x := ir.X + ir.W/2 - lineW/2
				y0 := ir.Bottom() + 4
				if el {
					y0 = ir.Bottom()
				}
				y1 := r.Bottom() - 4
				if el {
					y1 = r.Bottom()
				}
				l.Fill(pr(geom.Rect{X: x, Y: y0, W: lineW, H: y1 - y0}), geom.Rad(lineW/2), k.tail)
			case vertLabels:
				y := ir.Y + ir.H/2 - lineW/2
				x0 := ir.Right() + 8
				x1 := r.Right() + (r.W)/2 - 8
				if el {
					x0, x1 = ir.Right(), r.Right()
				}
				if s.dot {
					x0, x1 = ir.Right()+6, r.Right()+r.W/2-6
				}
				nx := x1
				if el {
					nx = r.Right()
				}
				l.Fill(pr(geom.Rect{X: x0, Y: y, W: max(0, nx-x0), H: lineW}), geom.Rad(lineW/2), k.tail)
			}
		}
		// Icon.
		irL := ir
		ir = pr(ir)
		switch {
		case s.dot:
			d := tk.DotSize
			if st == "process" {
				d = tk.DotCurrentSize
			}
			col := k.iconFg
			if !el {
				col = s.dotColor(st)
			}
			s.paintDot(l, ir, d, col, i, st)
		case it.Icon != nil:
			col := k.iconFg
			if !el {
				col = s.dotColor(st)
			}
			c.paintIcon(l, it.Icon, ir.Expand(-2), col, 0)
		case el:
			l.Fill(ir, geom.Rad(is/2), k.iconBg)
			l.Stroke(ir, geom.Rad(is/2), 2, k.iconBorder)
			switch st {
			case "finish", "success":
				icon.Draw(l, icon.Check, ir.Expand(-6), k.iconFg, 0)
			case "error":
				icon.Draw(l, icon.Close, ir.Expand(-6), k.iconFg, 0)
			default:
				lay := navLabel(c, s.num(i), nfs, text.Semibold)
				l.Glyphs(geom.Pt(ir.X+(ir.W-lay.Width)/2, ir.Y+(ir.H-lay.Height)/2), lay.Glyphs, k.iconFg)
			}
		default:
			if i == s.current && s.percent >= 0 && !s.dot {
				s.drawPercent(l, ir)
			}
			l.Fill(ir, geom.Rad(is/2), k.iconBg)
			if k.iconBorder.A > 0 {
				l.Stroke(ir, geom.Rad(is/2), 1, k.iconBorder) // outlined / hovered steps
			}
			switch st {
			case "finish", "success":
				icon.Draw(l, icon.Check, ir.Expand(-is*0.27), k.iconFg, 0)
			case "error":
				icon.Draw(l, icon.Close, ir.Expand(-is*0.27), k.iconFg, 0)
			default:
				lay := navLabel(c, s.num(i), nfs, text.Regular)
				l.Glyphs(geom.Pt(ir.X+(ir.W-lay.Width)/2, ir.Y+(ir.H-lay.Height)/2), lay.Glyphs, k.iconFg)
			}
		}
		// Texts.
		ir = irL
		tw := text.Shape(it.Title, func() text.Style {
			x := tst
			if el && st == "process" {
				x.Weight = text.Bold
			}
			return x
		}(), c.textOpts(text.Options{NoWrap: true}))
		var tx, ty float32
		switch {
		case s.vertical:
			tx = ir.Right() + 16
			if el {
				tx = ir.Right() + 10
			}
			if s.dot {
				tx = r.X + 28
			}
			ty = r.Y + (is-tst.LineHeight)/2
			if s.dot {
				ty = r.Y
			}
			if el {
				ty = r.Y + (is-tst.LineHeight)/2
			}
		case vertLabels:
			tx = ir.X + ir.W/2 - tw.Width/2
			if el {
				tx = r.X
			}
			ty = ir.Bottom() + 8
			if el {
				ty = ir.Bottom() + 6
			}
		default:
			tx = ir.Right() + 8
			ty = r.Y + (is-tst.LineHeight)/2
		}
		l.Glyphs(geom.Pt(px(tx, tw.Width), ty), tw.Glyphs, k.title)
		endX := tx + tw.Width
		if it.SubTitle != "" {
			sub := text.Shape(it.SubTitle, sst, c.textOpts(text.Options{NoWrap: true}))
			l.Glyphs(geom.Pt(px(endX+8, sub.Width), ty+(tst.LineHeight-sub.Height)/2), sub.Glyphs, tk.SubTitleColor)
			endX += 8 + sub.Width
		}
		if it.Description != "" {
			maxW := descMaxW
			if s.vertical {
				maxW = r.Right() - tx
			}
			if vertLabels && !el {
				maxW = r.W
			}
			lay := text.Shape(it.Description, dst, c.textOpts(text.Options{MaxWidth: maxW}))
			dx := tx
			if vertLabels && !el {
				dx = ir.X + ir.W/2 - lay.Width/2
			}
			dy := ty + tst.LineHeight
			if el && s.vertical {
				dy += 2
			}
			l.Glyphs(geom.Pt(px(dx, lay.Width), dy), lay.Glyphs, k.desc)
		}
		// Ant horizontal: tail after the title (into the gap towards the
		// next step).
		if !last && !s.vertical && !vertLabels {
			lx := endX + 16
			l.Fill(pr(geom.Rect{X: lx, Y: ty + tst.LineHeight/2, W: max(0, r.Right()+16-lx), H: 1}), geom.Radii{}, k.tail)
		}
		if clickable && ia.FocusVisible() {
			l.Stroke(r.Expand(2), geom.Rad(th.RadiusSM), 2, th.FocusRing)
		}
	})
}

// paintDot draws the dot of step i centered in ir: the custom renderer
// when one is set, else a d-wide circle in col.
func (s *StepsW) paintDot(l *paint.List, ir geom.Rect, d float32, col theme.Color, i int, st string) {
	def := func() {
		l.Path(paint.NewPath().Circle(ir.X+ir.W/2, ir.Y+ir.H/2, d/2), col)
	}
	if s.dotFn == nil {
		def()
		return
	}
	s.dotFn(l, StepDot{Index: i, Status: st, Title: s.items[i].Title, Rect: ir, Color: col, Default: def})
}

// markColor is the dot color of a step: the status color of the icon in
// Element, the dot tokens elsewhere.
func (s *StepsW) markColor(st string, k stepColors) theme.Color {
	if s.th.Flavor == theme.Element {
		return k.iconFg
	}
	return s.dotColor(st)
}

// stepClick makes step node n clickable when the steps are and returns its
// interaction.
func (s *StepsW) stepClick(n *node, i int, it StepItem) (Interaction, bool) {
	if s.cur == nil || it.Disabled {
		return Interaction{}, false
	}
	ia := s.c.interact(n, true, input.CursorPointer)
	if ia.Clicked {
		s.pick(i)
	}
	return ia, true
}

// tailColor is the color of the connector leaving step i.
func (s *StepsW) tailColor(i int) theme.Color {
	switch s.statusOf(i) {
	case "finish":
		return s.tk.FinishTailColor
	case "success":
		return s.tk.SuccessTailColor
	}
	return s.tk.TailColor
}

// inlineItem builds a step of the inline type: a small dot on a line
// running through the row, the title centered under it.
func (s *StepsW) inlineItem(i int) {
	c, th, tk := s.c, s.th, s.tk
	it := s.items[i]
	last := i == len(s.items)-1
	n := c.add("step", it.Title)
	s.stepSem(n, i, it)
	ia, clickable := s.stepClick(n, i, it)
	tst := c.style(tk.InlineTitleFontSize, text.Regular)
	dotRow := max(tk.InlineDotSize, tk.InlineDotCurrentSize) + 4
	n.ln.Measure = func(_, _ float32) geom.Size {
		w := max(text.Width(it.Title, tst), dotRow)
		return geom.Size{W: w + 2*tk.InlinePaddingX, H: 2*tk.InlinePaddingY + dotRow + 2 + tst.LineHeight}
	}
	n.paint = func(l *paint.List, r geom.Rect) {
		st := s.statusOf(i)
		hov := clickable && ia.Hovered() && i != s.current
		k := s.colors(st, hov)
		under := th.BgContainer
		if hov {
			l.Fill(r, geom.Rad(tk.InlineRadius), tk.InlineHoverBg)
			under = theme.Over(tk.InlineHoverBg, th.BgContainer)
		}
		cy := r.Y + tk.InlinePaddingY + dotRow/2
		sp := c.inline(r)
		lw := tk.TailWidth
		// The line runs through the whole row: the half towards the
		// previous step continues its connector, the other half leaves
		// this one (logical halves; mirrored in RTL).
		if i > 0 {
			l.Fill(sp.Rect(0, cy-lw/2, r.W/2, lw), geom.Radii{}, s.tailColor(i-1))
		}
		if !last {
			l.Fill(sp.Rect(r.W/2, cy-lw/2, r.W/2, lw), geom.Radii{}, s.tailColor(i))
		}
		d := tk.InlineDotSize
		if st == "process" {
			d = tk.InlineDotCurrentSize
		}
		cx := r.X + r.W/2
		ir := geom.Rect{X: cx - dotRow/2, Y: cy - dotRow/2, W: dotRow, H: dotRow}
		// A ring of the background separates the dot from the line.
		l.Path(paint.NewPath().Circle(cx, cy, d/2+2), under)
		s.paintDot(l, ir, d, s.markColor(st, k), i, st)
		tl := text.Shape(it.Title, tst, c.textOpts(text.Options{NoWrap: true, Ellipsis: true, MaxWidth: max(0, r.W-2*tk.InlinePaddingX)}))
		l.Glyphs(geom.Pt(r.X+(r.W-tl.Width)/2, cy+dotRow/2+2), tl.Glyphs, k.title)
		if clickable && ia.FocusVisible() {
			drawFocusRing(l, th, r, geom.Rad(tk.InlineRadius))
		}
	}
}

// panelItem builds a step of the panel type: an arrow-shaped panel with
// the icon, title and description; the current step is highlighted.
func (s *StepsW) panelItem(i int) {
	c, th, tk := s.c, s.th, s.tk
	el := th.Flavor == theme.Element
	it := s.items[i]
	first, last := i == 0, i == len(s.items)-1
	n := c.add("step", it.Title)
	s.stepSem(n, i, it)
	ia, clickable := s.stepClick(n, i, it)
	tst := c.style(th.FontSize, text.Regular)
	dst := c.style(tk.DescriptionFontSize, text.Regular)
	is := tk.PanelIconSize
	aw := tk.PanelArrowWidth
	// Content starts after the notch of the previous panel and ends before
	// this panel's own point.
	lead, trail := tk.PanelPaddingX, tk.PanelPaddingX
	if !first {
		lead += aw
	}
	if !last {
		trail += aw
	}
	n.ln.Measure = func(_, _ float32) geom.Size {
		w := text.Width(it.Title, tst)
		h := tst.LineHeight
		if it.Description != "" {
			w = max(w, text.Width(it.Description, dst))
			h += dst.LineHeight
		}
		return geom.Size{W: lead + is + 8 + w + trail, H: 2*tk.PanelPaddingY + max(is, h)}
	}
	n.ln.Grow, n.ln.Shrink, n.ln.MinW = 1, 1, 0
	n.paint = func(l *paint.List, r geom.Rect) {
		st := s.statusOf(i)
		hov := clickable && ia.Hovered() && i != s.current
		k := s.colors(st, hov)
		bg := tk.PanelBg
		switch {
		case i == s.current && st == "error":
			bg = tk.PanelErrorBg
		case i == s.current:
			bg = tk.PanelActiveBg
		case hov:
			bg = tk.PanelHoverBg
		}
		// Shape, worked out left to right and mirrored in RTL: a notch
		// where the previous panel's point enters, a point into the next.
		px, _ := stepsMirror(c, r)
		top, bot, mid := r.Y, r.Bottom(), r.Y+r.H/2
		x0, x1 := r.X, r.Right()
		p := paint.NewPath().MoveTo(px(x0, 0), top)
		if last {
			p.LineTo(px(x1, 0), top).LineTo(px(x1, 0), bot)
		} else {
			p.LineTo(px(x1-aw, 0), top).LineTo(px(x1, 0), mid).LineTo(px(x1-aw, 0), bot)
		}
		p.LineTo(px(x0, 0), bot)
		if !first {
			p.LineTo(px(x0+aw, 0), mid)
		}
		p.Close()
		// Only the outer corners of the row are rounded.
		rad := geom.Radii{}
		if first {
			rad.TL, rad.BL = tk.PanelRadius, tk.PanelRadius
		}
		if last {
			rad.TR, rad.BR = tk.PanelRadius, tk.PanelRadius
		}
		if c.IsRTL() {
			rad = geom.Radii{TL: rad.TR, TR: rad.TL, BR: rad.BL, BL: rad.BR}
		}
		l.Clip(r, rad)
		l.Path(p, bg)
		l.Pop()
		// Icon, title and description from the inline start.
		sp := c.inline(r)
		ch := tst.LineHeight
		if it.Description != "" {
			ch += dst.LineHeight
		}
		s.panelIcon(l, sp.Rect(lead, r.Y+(r.H-is)/2, is, is), i, st, k, el)
		tx := lead + is + 8
		maxW := max(0, r.W-tx-trail)
		ty := r.Y + (r.H-ch)/2
		tl := text.Shape(it.Title, tst, c.textOpts(text.Options{NoWrap: true, Ellipsis: true, MaxWidth: maxW}))
		l.Glyphs(geom.Pt(sp.X(tx, tl.Width), ty), tl.Glyphs, k.title)
		if it.Description != "" {
			dl := text.Shape(it.Description, dst, c.textOpts(text.Options{NoWrap: true, Ellipsis: true, MaxWidth: maxW}))
			l.Glyphs(geom.Pt(sp.X(tx, dl.Width), ty+tst.LineHeight), dl.Glyphs, k.desc)
		}
		if clickable && ia.FocusVisible() {
			drawFocusRing(l, th, r, rad)
		}
	}
}

// panelIcon draws the numbered (or check / cross / custom) icon of a panel
// step in ir.
func (s *StepsW) panelIcon(l *paint.List, ir geom.Rect, i int, st string, k stepColors, el bool) {
	c, tk := s.c, s.tk
	it := s.items[i]
	is := ir.W
	if it.Icon != nil {
		c.paintIcon(l, it.Icon, ir.Expand(-2), s.markColor(st, k), 0)
		return
	}
	l.Fill(ir, geom.Rad(is/2), k.iconBg)
	if k.iconBorder.A > 0 {
		bw := float32(1)
		if el {
			bw = tk.TailWidth
		}
		l.Stroke(ir, geom.Rad(is/2), bw, k.iconBorder)
	}
	switch st {
	case "finish", "success":
		icon.Draw(l, icon.Check, ir.Expand(-is*0.27), k.iconFg, 0)
	case "error":
		icon.Draw(l, icon.Close, ir.Expand(-is*0.27), k.iconFg, 0)
	default:
		lay := navLabel(c, s.num(i), tk.IconFontSizeSM, text.Regular)
		l.Glyphs(geom.Pt(ir.X+(ir.W-lay.Width)/2, ir.Y+(ir.H-lay.Height)/2), lay.Glyphs, k.iconFg)
	}
}
