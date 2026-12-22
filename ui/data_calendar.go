package ui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/tangoui/tango/ui/a11y"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

// ---------------------------------------------------------------------------
// Calendar (Ant Calendar / el-calendar)
//
// The page-level calendar with month and year views and custom cell
// content. The pickers' dropdown panel is dtMonthPanel (date_util.go).

// CalendarW is a calendar.
type CalendarW struct {
	_ [0]func()

	c          *Context
	b          *Box
	z          *lazy
	val        *Signal[time.Time]
	mode       *Signal[string]
	full       bool
	cellRender func(d time.Time)
	monthCell  func(m time.Time)
	disabled   func(d time.Time) bool
	header     bool
	changed    bool
	panelCh    bool
	cellH      float32
	rangeA     time.Time // Range: first and last shown day (zero = none)
	rangeB     time.Time
	validA     time.Time // ValidRange: first and last selectable day (zero = none)
	validB     time.Time
	showWeek   bool
	controller string                          // ControllerType: "button" | "select"
	formatter  func(v int, kind string) string // Formatter of the select labels
	th         *theme.Theme                    // Calendar Alias applied
	tk         *theme.CalendarToken
}

type calViewState struct {
	view  time.Time // first day of the shown month
	mode  *Signal[string]
	init  bool
	yearS *Signal[string]
	monS  *Signal[string]
	// Keyboard: the active (roving) date of the month grid and whether
	// focus must move to it once its cell is built.
	kbd     time.Time
	pending bool
	grid    time.Time // month of the grid being built
}

// Calendar adds a calendar bound to *val (zero means today, nothing
// selected). Modifiers apply until the end of the build; the content is
// built then (or at Changed/PanelChanged).
//
//	ui.Calendar(c, &day).CellRender(func(d time.Time) { ... })
//	ui.Calendar(c, &day).Card().DisabledDate(isWeekend)
func Calendar(c *Context, val *Signal[time.Time]) *CalendarW {
	// ConfigProvider.Defaults("Calendar", ...) keys: "fullscreen" (bool;
	// false is the Card form), "showWeek" (bool), "controllerType"
	// ("button" | "select", the Element header).
	if val == nil {
		val = NewSignal[time.Time](*new(time.Time))
	}
	w := &CalendarW{c: c, val: val, full: Prop(c, "Calendar", "fullscreen", true), header: true,
		showWeek: Prop(c, "Calendar", "showWeek", false), controller: Prop(c, "Calendar", "controllerType", "button")}
	w.th = c.ThemeFor(theme.CompCalendar)
	w.tk = &w.th.Components.Calendar
	w.b = c.box("calendar", layout.Column, nil)
	w.z = dataLazy(c, w.b.n, func() {
		c.body(w.b.n, w.build)
	})
	return w
}

// Card uses Ant's compact card mode (fullscreen=false).
func (w *CalendarW) Card() *CalendarW { w.full = false; return w }

// Mode binds the view mode ("month" or "year").
func (w *CalendarW) Mode(m *Signal[string]) *CalendarW { w.mode = m; return w }

// CellRender adds content below the date in month view.
func (w *CalendarW) CellRender(fn func(d time.Time)) *CalendarW { w.cellRender = fn; return w }

// MonthCellRender adds content below the month in year view.
func (w *CalendarW) MonthCellRender(fn func(m time.Time)) *CalendarW {
	w.monthCell = fn
	return w
}

// DisabledDate greys out and blocks dates.
func (w *CalendarW) DisabledDate(fn func(d time.Time) bool) *CalendarW {
	w.disabled = fn
	return w
}

// CellHeight overrides the fullscreen cell height.
func (w *CalendarW) CellHeight(px float32) *CalendarW { w.cellH = px; return w }

// Range shows only the weeks from start to end (Element range): the
// grid starts with start's week and ends with end's week, the header shows
// the range instead of the month navigation, days outside [start, end] are
// greyed out and cannot be picked, and the year view is off. Element asks
// for a start on the first day of a week and an end on the last day, at
// most two months apart; other ranges are padded to whole weeks.
func (w *CalendarW) Range(start, end time.Time) *CalendarW {
	a, b := dtDayUTC(start), dtDayUTC(end)
	if b.Before(a) {
		a, b = b, a
	}
	w.rangeA, w.rangeB = a, b
	return w
}

// ranged reports whether Range is set.
func (w *CalendarW) ranged() bool { return !w.rangeA.IsZero() }

// inRange reports whether d is inside the Range (always true without one).
func (w *CalendarW) inRange(d time.Time) bool {
	if !w.ranged() {
		return true
	}
	d = dtDayUTC(d)
	return !d.Before(w.rangeA) && !d.After(w.rangeB)
}

// ValidRange limits the dates that can be picked and shown (Ant
// validRange): days outside [start, end] are disabled, the header's year
// and month choices and the month navigation stay inside the range.
func (w *CalendarW) ValidRange(start, end time.Time) *CalendarW {
	a, b := dtDayUTC(start), dtDayUTC(end)
	if b.Before(a) {
		a, b = b, a
	}
	w.validA, w.validB = a, b
	return w
}

// valid reports whether day d is inside the ValidRange (always without one).
func (w *CalendarW) valid(d time.Time) bool {
	if w.validA.IsZero() {
		return true
	}
	d = dtDayUTC(d)
	return !d.Before(w.validA) && !d.After(w.validB)
}

// validMonth reports whether month m (its first day) has a valid day.
func (w *CalendarW) validMonth(m time.Time) bool {
	if w.validA.IsZero() {
		return true
	}
	end := m.AddDate(0, 1, -1)
	return !end.Before(w.validA) && !m.After(w.validB)
}

// ShowWeek adds a column of week numbers (ISO weeks) before the days of
// the month view (Ant showWeek).
func (w *CalendarW) ShowWeek(on bool) *CalendarW { w.showWeek = on; return w }

// ControllerType sets the Element header's month navigation: "button"
// (previous / today / next, default) or "select" (year and month selects;
// Element controller-type). The Ant header always uses selects.
func (w *CalendarW) ControllerType(t string) *CalendarW { w.controller = t; return w }

// Formatter formats the labels of the header's year and month selects:
// fn(v, kind) gets the year or the month number (1-12) and kind "year" or
// "month" (Element formatter); empty results fall back to the default.
func (w *CalendarW) Formatter(fn func(v int, kind string) string) *CalendarW {
	w.formatter = fn
	return w
}

// NoHeader hides the header.
func (w *CalendarW) NoHeader() *CalendarW { w.header = false; return w }

// Layout applies layout options to the calendar.
func (w *CalendarW) Layout(o ...layout.Option) *CalendarW { w.b.Style(o...); return w }

// Changed reports a date pick.
func (w *CalendarW) Changed() bool { w.z.run(); return w.changed }

// PanelChanged reports a month/year/mode navigation.
func (w *CalendarW) PanelChanged() bool { w.z.run(); return w.panelCh }

func (w *CalendarW) build() {
	w.changed, w.panelCh = false, false
	c, th, tk := w.c, w.th, w.tk
	el := th.Flavor == theme.Element
	outer := w.b
	st := state[calViewState](c, outer.n.id, func() calViewState {
		return calViewState{mode: NewSignal[string](""), yearS: NewSignal[string](""), monS: NewSignal[string]("")}
	})
	if !st.init {
		base := w.val.Get(w.c)
		if base.IsZero() {
			base = c.now
		}
		st.view = dtMonthUTC(base)
		st.mode.Set("month")
		st.init = true
	}
	mode := st.mode
	if w.mode != nil {
		if w.mode.Get(w.c) == "" {
			w.mode.Set("month")
		}
		mode = w.mode
	}
	if w.ranged() {
		// The range fixes the view: its first month, month mode only.
		st.view = dtMonthUTC(w.rangeA)
		rm := draftSignal[string]("month")
		mode = rm
	}
	clampView := func(m time.Time) time.Time {
		if !w.validA.IsZero() {
			if lo := dtMonthUTC(w.validA); m.Before(lo) {
				m = lo
			}
			if hi := dtMonthUTC(w.validB); m.After(hi) {
				m = hi
			}
		}
		return m
	}
	st.view = clampView(st.view)
	nav := func(t time.Time) {
		st.view = clampView(dtMonthUTC(t))
		w.panelCh = true
		c.touch()
	}
	pick := func(d time.Time) {
		if (w.disabled != nil && w.disabled(d)) || !w.inRange(d) || !w.valid(d) {
			return
		}
		w.val.Set(d)
		w.changed = true
		if !w.ranged() && (d.Month() != st.view.Month() || d.Year() != st.view.Year()) {
			st.view = dtMonthUTC(d)
			w.panelCh = true
		}
		c.touch()
	}
	if !w.full {
		outer.Border(1, tk.MiniBorderColor).Radius(tk.MiniRadius)
	}
	outer.Bg(tk.FullBg)
	if w.header {
		if w.ranged() {
			w.rangeHeader()
		} else if el && w.controller != "select" {
			w.elHeader(st, nav, pick)
		} else if el {
			w.elSelectHeader(st, nav, pick)
		} else {
			w.antHeader(st, mode, nav)
		}
	}
	if mode.Get(w.c) == "year" {
		w.yearGrid(st, mode, nav)
	} else {
		w.monthGrid(st, pick)
	}
}

func (w *CalendarW) antHeader(st *calViewState, mode *Signal[string], nav func(time.Time)) {
	c, tk := w.c, w.tk
	pad := layout.PadVH(12, 0)
	if !w.full {
		pad = layout.PadVH(12, 8)
	}
	size := Middle
	if !w.full {
		size = Small
	}
	loc := c.Locale()
	b := inlineRow(c, func() {
		w.ymSelects(st, nav, size, mode.Get(w.c) == "month")
		mv := draftSignal[string](mode.Get(w.c))
		g := RadioGroup(c, mv, []Option{{Label: loc.Calendar.Month, Value: "month"}, {Label: loc.Calendar.Year, Value: "year"}}).Buttons().Size(size)
		if g.Changed() {
			mode.Set(mv.Get(w.c))
			w.panelCh = true
			c.touch()
		}
	}, pad, layout.Gap(8), layout.End(), layout.Middle())
	if !w.full {
		b.Paint(func(l *paint.List, r geom.Rect) { dataHLine(l, r.X, r.Bottom()-1, r.W, tk.HeaderBorderColor) })
	}
}

// ymSelects builds the year select and (with month) the month select of
// a header; ValidRange limits the choices.
func (w *CalendarW) ymSelects(st *calViewState, nav func(time.Time), size ControlSize, month bool) {
	c, tk := w.c, w.tk
	loc := c.Locale()
	label := func(v int, kind, def string) string {
		if w.formatter != nil {
			if s := w.formatter(v, kind); s != "" {
				return s
			}
		}
		return def
	}
	var years []Option
	y0 := st.view.Year()
	lo, hi := y0-10, y0+10
	if !w.validA.IsZero() {
		lo, hi = w.validA.Year(), w.validB.Year()
	}
	for y := lo; y <= hi; y++ {
		years = append(years, Option{Label: label(y, "year", loc.Year(y)), Value: strconv.Itoa(y)})
	}
	st.yearS.Set(strconv.Itoa(y0))
	if Select(c, st.yearS, years).A11yLabel(loc.Calendar.Year).Size(size).Width(map[bool]float32{true: tk.YearControlWidth, false: tk.YearControlWidthSM}[w.full]).Changed() {
		if y, err := strconv.Atoi(st.yearS.Get(w.c)); err == nil {
			nav(time.Date(y, st.view.Month(), 1, 0, 0, 0, 0, time.UTC))
		}
	}
	if !month {
		return
	}
	var months []Option
	for m := 1; m <= 12; m++ {
		first := time.Date(y0, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
		months = append(months, Option{Label: label(m, "month", loc.Month(m)), Value: strconv.Itoa(m), Disabled: !w.validMonth(first)})
	}
	st.monS.Set(strconv.Itoa(int(st.view.Month())))
	if Select(c, st.monS, months).A11yLabel(loc.Calendar.Month).Size(size).Width(map[bool]float32{true: tk.MonthControlWidth, false: tk.MonthControlWidthSM}[w.full]).Changed() {
		if m, err := strconv.Atoi(st.monS.Get(w.c)); err == nil {
			nav(time.Date(st.view.Year(), time.Month(m), 1, 0, 0, 0, 0, time.UTC))
		}
	}
}

// elSelectHeader is the Element header with controller-type="select":
// the month title and the year and month selects.
func (w *CalendarW) elSelectHeader(st *calViewState, nav func(time.Time), pick func(time.Time)) {
	c, th, tk := w.c, w.th, w.tk
	loc := c.Locale()
	inlineRow(c, func() {
		Text(c, dtMonthTitle(loc, st.view)).Color(th.Text).Layout(layout.Grow(1))
		inlineRow(c, func() {
			w.ymSelects(st, nav, Small, true)
			// select-controller.vue: a small "Today" button after the
			// selects.
			if Button(c, loc.Today).Small().Disabled(!w.valid(c.now)).Clicked() {
				nav(c.now)
				pick(dtDayUTC(c.now))
			}
		}, layout.Middle(), layout.Gap(8))
	}, layout.PadVH(12, 20), layout.Middle()).Paint(func(l *paint.List, r geom.Rect) {
		dataHLine(l, r.X, r.Bottom()-1, r.W, tk.HeaderBorderColor)
	})
}

// rangeHeader shows the Range ("2026-03-02 – 2026-04-12") instead of the
// month navigation.
func (w *CalendarW) rangeHeader() {
	c, th, tk := w.c, w.th, w.tk
	loc := c.Locale()
	title := loc.Date(w.rangeA.Year(), int(w.rangeA.Month()), w.rangeA.Day()) + " " + loc.RangeSeparator + " " +
		loc.Date(w.rangeB.Year(), int(w.rangeB.Month()), w.rangeB.Day())
	pad := layout.PadVH(12, 20)
	if th.Flavor != theme.Element {
		pad = layout.PadVH(12, 8)
	}
	b := inlineRow(c, func() {
		t := Text(c, title).Color(th.Text).Layout(layout.Grow(1))
		t.n.setRole(a11y.RoleHeading)
	}, pad, layout.Middle())
	if th.Flavor == theme.Element || !w.full {
		b.Paint(func(l *paint.List, r geom.Rect) { dataHLine(l, r.X, r.Bottom()-1, r.W, tk.HeaderBorderColor) })
	}
}

func (w *CalendarW) elHeader(st *calViewState, nav func(time.Time), pick func(time.Time)) {
	c, th, tk := w.c, w.th, w.tk
	loc := c.Locale()
	inlineRow(c, func() {
		Text(c, dtMonthTitle(loc, st.view)).Color(th.Text).Layout(layout.Grow(1))
		inlineRow(c, func() {
			if Button(c, loc.PrevMonth).Small().Disabled(!w.validMonth(st.view.AddDate(0, -1, 0))).Clicked() {
				nav(st.view.AddDate(0, -1, 0))
			}
			if Button(c, loc.Today).Small().Disabled(!w.valid(c.now)).Clicked() {
				nav(c.now)
				pick(dtDayUTC(c.now))
			}
			if Button(c, loc.NextMonth).Small().Disabled(!w.validMonth(st.view.AddDate(0, 1, 0))).Clicked() {
				nav(st.view.AddDate(0, 1, 0))
			}
		}, layout.Middle())
	}, layout.PadVH(12, 20), layout.Middle()).Paint(func(l *paint.List, r geom.Rect) {
		dataHLine(l, r.X, r.Bottom()-1, r.W, tk.HeaderBorderColor)
	})
}

func (w *CalendarW) monthGrid(st *calViewState, pick func(time.Time)) {
	c, th, tk := w.c, w.th, w.tk
	el := th.Flavor == theme.Element && w.full // Element grid style
	ws := dtWeekStart(c)
	names := dtWeekNames(c.Locale(), ws)
	start := st.view
	gridStart := dtGridStart(start, ws)
	off := (int(start.Weekday()) - int(ws) + 7) % 7
	cellH := w.cellH
	if cellH == 0 {
		if w.full {
			cellH = tk.FullCellHeight
		} else {
			cellH = tk.MiniCellHeight
		}
	}
	rows := 6
	if w.ranged() {
		// Whole weeks from the range start's week to the range end's.
		gridStart = dtGridStart(w.rangeA, ws)
		rows = int(w.rangeB.Sub(gridStart).Hours()/24)/7 + 1
	} else if el {
		// Element shows only the weeks that contain days of the month.
		last := start.AddDate(0, 1, -1)
		rows = (off + last.Day() + 6) / 7
	}
	pad := layout.PadVH(0, 0)
	if !w.full && !el {
		pad = layout.PadVH(8, 8)
	}
	if el {
		pad = layout.PadVH(12, 20)
	}
	// The roving Tab stop: the date last moved to with the keyboard, else
	// the selected date, today or the 1st of the shown month.
	st.grid = start
	inView := func(d time.Time) bool {
		if w.ranged() {
			return !d.IsZero() && w.inRange(d)
		}
		return d.Year() == start.Year() && d.Month() == start.Month()
	}
	active := start
	if w.ranged() {
		active = w.rangeA
	}
	switch {
	case inView(st.kbd):
		active = st.kbd
	case inView(w.val.Get(w.c)):
		active = w.val.Get(w.c)
	case inView(c.now):
		active = c.now
	}
	grid := inlineColumn(c, func() {
		// weekCell adds the week number cell of a row (ShowWeek): the ISO
		// week of the row's Thursday; an empty cell in the header.
		weekW := tk.WeekColumnWidth
		weekCell := func(first time.Time, header bool) {
			if !w.showWeek {
				return
			}
			if header {
				b := c.add("cal-week-head", "")
				b.ln.Width = weekW
				b.aHidden = true
				return
			}
			var thu time.Time
			for i := 0; i < 7; i++ {
				if d := first.AddDate(0, 0, i); d.Weekday() == time.Thursday {
					thu = d
				}
			}
			_, wn := thu.ISOWeek()
			wl := Text(c, strconv.Itoa(wn)).Color(tk.WeekNumberColor).Align(AlignCenter).Layout(layout.W(weekW))
			if w.full {
				wl.Layout(layout.PadVH(4, 0))
			} else {
				wl.Layout(layout.Self(layout.AlignCenter))
			}
			wl.n.setRole(a11y.RoleRowHeader).setName(p2aWeekLabel(c.Locale(), thu))
		}
		// Weekday header.
		inlineRow(c, func() {
			weekCell(time.Time{}, true)
			for _, nm := range names {
				t := Text(c, nm).Layout(layout.Grow(1), layout.Basis(0))
				t.n.setRole(a11y.RoleColumnHeader)
				switch {
				case el:
					t.Color(th.Text).Align(AlignStart).Layout(layout.PadVH(12, 0))
				case w.full:
					t.Align(AlignEnd).Layout(layout.Padding(geom.Insets{Right: 12, Bottom: 5}))
				case th.Flavor == theme.StyleShadcn:
					// text-muted-foreground text-[0.8rem] font-normal
					t.Size(13).Color(th.TextTertiary).Align(AlignCenter).Layout(layout.PadVH(5, 0))
				default:
					t.Align(AlignCenter).Layout(layout.PadVH(5, 0))
				}
			}
		}).n.setRole(a11y.RoleRow)
		for r := 0; r < rows; r++ {
			inlineRow(c, func() {
				weekCell(gridStart.AddDate(0, 0, r*7), false)
				for col := 0; col < 7; col++ {
					day := gridStart.AddDate(0, 0, r*7+col)
					Key(c, day.Format("20060102"), func() {
						w.dayCell(day, st, cellH, pick, r, col, rows, dtSameDay(day, active))
					})
				}
			}).n.setRole(a11y.RoleRow)
		}
	}, pad)
	grid.n.setRole(a11y.RoleGrid).setName(dtMonthTitle(c.Locale(), start))
}

// calDayKeys moves the keyboard date of the month grid (WAI-ARIA date
// grid: arrows by day / week, Home / End to the week's ends, Page Up /
// Down by month); it reports the new date.
func calDayKeys(c *Context, id ID, day time.Time, ws time.Weekday) (time.Time, bool) {
	to, moved := day, false
	for _, k := range c.KeysFor(id) {
		if !k.Down {
			continue
		}
		wd := (int(to.Weekday()) - int(ws) + 7) % 7
		// Left / Right move visually (the week runs right to left in RTL).
		prev, next := c.inlineKey(k.Key)
		switch {
		case prev:
			to = to.AddDate(0, 0, -1)
			moved = true
			continue
		case next:
			to = to.AddDate(0, 0, 1)
			moved = true
			continue
		}
		switch k.Key {
		case input.KeyUp:
			to = to.AddDate(0, 0, -7)
		case input.KeyDown:
			to = to.AddDate(0, 0, 7)
		case input.KeyHome:
			to = to.AddDate(0, 0, -wd)
		case input.KeyEnd:
			to = to.AddDate(0, 0, 6-wd)
		case input.KeyPageUp:
			to = to.AddDate(0, -1, 0)
		case input.KeyPageDown:
			to = to.AddDate(0, 1, 0)
		default:
			continue
		}
		moved = true
	}
	return to, moved
}

func (w *CalendarW) dayCell(day time.Time, st *calViewState, cellH float32, pick func(time.Time), row, col, rows int, tabStop bool) {
	c, th, tk := w.c, w.th, w.tk
	el := th.Flavor == theme.Element && w.full // Element grid style
	inMonth := day.Month() == st.view.Month()
	out := !w.inRange(day) // outside the Range: greyed and blocked
	if w.ranged() {
		inMonth = !out
	}
	sel := dtSameDay(w.val.Get(w.c), day)
	isToday := dtSameDay(day, c.now)
	dis := (w.disabled != nil && w.disabled(day)) || out || !w.valid(day)
	label := strconv.Itoa(day.Day())
	if w.full && !el {
		label = fmt.Sprintf("%02d", day.Day())
	}
	opts := []layout.Option{layout.Grow(1), layout.Basis(0), layout.H(cellH)}
	switch {
	case el:
		opts = append(opts, layout.Pad(8))
	case w.full:
		opts = append(opts, layout.Margin(geom.Insets{Left: 4, Right: 4}), layout.Padding(geom.Insets{Top: 4, Left: 8, Right: 8}))
	default:
		opts = append(opts, layout.Center())
	}
	cell := c.box("cal-cell", layout.Column, opts)
	cell.n.label = day.Format("2006-01-02")
	cur := input.CursorPointer
	if dis {
		cur = input.CursorNotAllowed
	}
	ia := cell.Focusable(cur)
	loc := c.Locale()
	cell.n.setRole(a11y.RoleCell).setName(loc.Date(day.Year(), int(day.Month()), day.Day())).
		setState(a11y.Selectable).stateIf(sel, a11y.Selected).stateIf(isToday, a11y.Current)
	cell.n.aKbd = true // arrow keys reach every date
	if !tabStop {
		cell.n.noTab = true
	}
	if st.pending && dtSameDay(day, st.kbd) && st.view.Equal(st.grid) {
		st.pending = false
		navFocus(c, cell.n.id)
	}
	if ia.Clicked && !dis {
		pick(day)
		st.kbd = day
	}
	if len(c.keys) != 0 && ia.Focused() {
		if to, ok := calDayKeys(c, cell.n.id, day, dtWeekStart(c)); ok {
			if w.ranged() {
				// Keep the keyboard inside the range.
				if to.Before(w.rangeA) {
					to = w.rangeA
				} else if to.After(w.rangeB) {
					to = w.rangeB
				}
			}
			if !w.validA.IsZero() {
				if to.Before(w.validA) {
					to = w.validA
				} else if to.After(w.validB) {
					to = w.validB
				}
			}
			st.kbd, st.pending = to, true
			if !w.ranged() && (to.Month() != st.view.Month() || to.Year() != st.view.Year()) {
				st.view = dtMonthUTC(to)
				w.panelCh = true
			}
			c.touch()
		}
	}
	cell.n.over = func(l *paint.List, r geom.Rect) {
		if ia.FocusVisible() {

			if !w.full {
				s := shad2bCalDay(th)
				r = geom.Rect{X: r.X + (r.W-s)/2, Y: r.Y + (r.H-s)/2, W: s, H: s}
			} else {
				g := th.FocusRingOffset + th.FocusRingWidth
				r = r.Inset(geom.All(g))
			}
			drawFocusRing(l, th, r, geom.Rad(th.RadiusSM))

		}
	}

	fs := c.style(th.FontSize, text.Regular)
	cell.n.registerScrollPainter("CalendarW.dayCell.func2", func(l *paint.List, r geom.Rect) {
		hov := c.Anim(cell.n.id, "hover", b2f(ia.Hovered() && !dis), th.DurationMid)

		rtl := c.IsRTL()
		fg := tk.ItemColor
		if !inMonth {
			fg = tk.ItemOutColor
		}
		if dis {
			fg = th.TextDisabled
		}
		switch {
		case el:
			bg := theme.Color{}
			if sel {
				bg = tk.ItemActiveBg
			} else if hov > 0 {
				bg = theme.Fade(tk.ItemHoverBg, float64(hov))
			}
			if dis {
				bg = tk.ItemDisabledBg
			}
			l.Fill(r, geom.Radii{}, bg)
			// Grid lines: every cell draws its inline-end and bottom edge,
			// the first row/column also the top/inline-start one (the
			// week runs right to left in RTL).
			bc := tk.ItemBorderColor
			endX, startX := r.Right()-1, r.X
			if rtl {
				endX, startX = r.X, r.Right()-1
			}
			dataVLine(l, endX, r.Y, r.H, bc)
			dataHLine(l, r.X, r.Bottom()-1, r.W, bc)
			if row == 0 {
				dataHLine(l, r.X, r.Y, r.W, bc)
			}
			if col == 0 {
				dataVLine(l, startX, r.Y, r.H, bc)
			}
			if isToday || sel {
				fg = tk.ItemActiveColor
			}
			if !inMonth {
				fg = tk.ItemOutColor
			}
			lay := text.Shape(label, fs, text.Options{NoWrap: true})
			x := r.X + 8
			if rtl {
				x = r.Right() - 8 - lay.Width
			}
			l.Glyphs(geom.Pt(x, r.Y+8), lay.Glyphs, fg)
		case w.full:
			bg := theme.Color{}
			if sel {
				bg = tk.ItemActiveBg
			} else if hov > 0 {
				bg = theme.Fade(tk.ItemHoverBg, float64(hov))
			}
			if dis {
				bg = tk.ItemDisabledBg
			}
			l.Fill(r, geom.Radii{}, bg)
			top := tk.ItemBorderColor
			if isToday || sel {
				top = tk.ItemActiveColor
			}
			l.Fill(geom.Rect{X: r.X, Y: r.Y, W: r.W, H: 2}, geom.Radii{}, top)
			if sel || isToday {
				fg = tk.ItemActiveColor
			}
			if !inMonth {
				fg = tk.ItemOutColor
			}
			lay := text.Shape(label, fs, text.Options{NoWrap: true})
			x := r.Right() - 8 - lay.Width // date at the inline end
			if rtl {
				x = r.X + 8
			}
			l.Glyphs(geom.Pt(x, r.Y+4), lay.Glyphs, fg)
		default:
			s := shad2bCalDay(th)
			in := geom.Rect{X: r.X + (r.W-s)/2, Y: r.Y + (r.H-s)/2, W: s, H: s}
			rad := geom.Rad(tk.DayRadius)
			switch {
			case sel:
				l.Fill(in, rad, tk.DayActiveBg)
				fg = tk.DayActiveColor
			case isToday && tk.DayTodayBg.A > 0:
				l.Fill(in, rad, tk.DayTodayBg)
			case hov > 0:
				l.Fill(in, rad, theme.Fade(tk.DayHoverBg, float64(hov)))
			}
			if isToday && !sel && tk.DayTodayBg.A == 0 {
				l.Stroke(in, rad, 1, tk.DayTodayBorder)
			}
			if !inMonth && !sel && tk.DayOutColor.A > 0 {
				fg = tk.DayOutColor
			}
			lay := text.Shape(strconv.Itoa(day.Day()), fs, text.Options{NoWrap: true})
			l.Glyphs(geom.Pt(in.X+(in.W-lay.Width)/2, in.Y+(in.H-lay.Height)/2), lay.Glyphs, fg)
		}
	})
	if w.cellRender != nil && (w.full || el) {
		cell.Clip()
		cell.inline(func() {
			top := float32(24)
			if el {
				top = 26
			}
			inlineColumn(c, func() { w.cellRender(day) }, layout.Margin(geom.Insets{Top: top}), layout.Gap(4), layout.Grow(1))
		})
	}
	_ = rows
}

func (w *CalendarW) yearGrid(st *calViewState, mode *Signal[string], nav func(time.Time)) {
	c, th, tk := w.c, w.th, w.tk
	el := th.Flavor == theme.Element
	cellH := float32(116)
	if !w.full {
		cellH = 48
	}
	pad := layout.PadVH(0, 0)
	if !w.full {
		pad = layout.PadVH(8, 8)
	}
	thisMonth := dtMonthUTC(c.now)
	loc := c.Locale()
	var cells [12]ID
	grid := inlineColumn(c, func() {
		for r := 0; r < 4; r++ {
			inlineRow(c, func() {
				for col := 0; col < 3; col++ {
					m := time.Date(st.view.Year(), time.Month(r*3+col+1), 1, 0, 0, 0, 0, time.UTC)
					Key(c, m.Format("200601"), func() {
						opts := []layout.Option{layout.Grow(1), layout.Basis(0), layout.H(cellH)}
						if w.full {
							opts = append(opts, layout.Margin(geom.Insets{Left: 4, Right: 4}), layout.Padding(geom.Insets{Top: 4, Left: 8, Right: 8}))
						} else {
							opts = append(opts, layout.Center())
						}
						cell := c.box("cal-month", layout.Column, opts)
						cell.n.label = m.Format("2006-01")
						mdis := !w.validMonth(m)
						cursor := input.CursorPointer
						if mdis {
							cursor = input.CursorNotAllowed
						}
						ia := cell.Focusable(cursor)
						cells[r*3+col] = cell.n.id
						if ia.Clicked && !mdis {
							nav(m)
							mode.Set("month")
						}
						sel := m.Year() == st.view.Year() && m.Month() == st.view.Month()
						now := m.Equal(thisMonth)
						cell.n.setRole(a11y.RoleCell).setName(loc.YearMonth(m.Year(), int(m.Month()))).
							setState(a11y.Selectable).stateIf(sel, a11y.Selected).stateIf(now, a11y.Current).stateIf(mdis, a11y.Disabled)
						cell.n.aKbd = true
						if !sel {
							cell.n.noTab = true
						}
						cell.n.over = func(l *paint.List, rr geom.Rect) {
							if ia.FocusVisible() {

								g := th.FocusRingOffset + th.FocusRingWidth
								drawFocusRing(l, th, rr.Inset(geom.All(g)), geom.Rad(th.RadiusSM))

							}
						}

						label := loc.Month(int(m.Month()))
						fs := c.style(th.FontSize, text.Regular)
						cur := now
						cell.n.paint = func(l *paint.List, rr geom.Rect) {
							hov := c.Anim(cell.n.id, "hover", b2f(ia.Hovered() && !mdis), th.DurationMid)

							col := tk.ItemColor
							if mdis {
								col = th.TextDisabled
							}
							if w.full {
								bg := theme.Color{}
								if sel {
									bg = tk.ItemActiveBg
								} else if hov > 0 {
									bg = theme.Fade(th.ItemHoverBg, float64(hov))
								}
								l.Fill(rr, geom.Radii{}, bg)
								top := th.Split
								if sel || cur {
									top, col = tk.ItemActiveColor, tk.ItemActiveColor
								}
								l.Fill(geom.Rect{X: rr.X, Y: rr.Y, W: rr.W, H: 2}, geom.Radii{}, top)
								lay := text.Shape(label, fs, text.Options{NoWrap: true})
								x := rr.Right() - 8 - lay.Width // month at the inline end
								if c.IsRTL() {
									x = rr.X + 8
								}
								l.Glyphs(geom.Pt(x, rr.Y+4), lay.Glyphs, col)
								return
							}
							lay := text.Shape(label, fs, text.Options{NoWrap: true})
							in := geom.Rect{X: rr.X + (rr.W-lay.Width-16)/2, Y: rr.Y + (rr.H-24)/2, W: lay.Width + 16, H: 24}
							switch {
							case sel:
								l.Fill(in, geom.Rad(th.RadiusSM), tk.DayActiveBg)
								col = tk.DayActiveColor
							case hov > 0:
								l.Fill(in, geom.Rad(th.RadiusSM), theme.Fade(tk.DayHoverBg, float64(hov)))
							}
							if cur && !sel {
								l.Stroke(in, geom.Rad(th.RadiusSM), 1, th.Primary.Base)
							}
							l.Glyphs(geom.Pt(in.X+8, in.Y+(24-lay.Height)/2), lay.Glyphs, col)
						}
						if w.monthCell != nil && w.full {
							cell.Clip().inline(func() {
								inlineColumn(c, func() { w.monthCell(m) }, layout.Margin(geom.Insets{Top: 24}), layout.Gap(4))
							})
						}
					})
				}
			}).n.setRole(a11y.RoleRow)
		}
	}, pad)
	grid.n.setRole(a11y.RoleGrid).setName(loc.Year(st.view.Year()))
	// Arrows move by month (Left / Right) or row (Up / Down) inside the year.
	c.readInput(readKeys)
	if len(c.keys) == 0 {
		return
	}
	for i, id := range cells {
		if id == 0 || !c.focusedOn(id) {
			continue
		}
		to := i
		for _, k := range navKeys(c, id) {
			// Left / Right move visually (rows run right to left in RTL).
			if prev, next := c.inlineKey(k); prev {
				to--
			} else if next {
				to++
			}
			switch k {
			case input.KeyUp:
				to -= 3
			case input.KeyDown:
				to += 3
			case input.KeyHome:
				to = 0
			case input.KeyEnd:
				to = 11
			}
			to = min(11, max(0, to))
		}
		if to != i {
			navFocus(c, cells[to])
		}
	}
	_ = el
}
