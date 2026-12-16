package ui

import (
	"time"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/internal/flexbox"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

// DisabledTimes lists the clock options that cannot be picked on one day
// (the result of a DisabledTime callback: Ant disabledTime). Nil fields
// disable nothing; values are 24-hour.
type DisabledTimes struct {
	_       [0]func()
	Hours   func(h int) bool
	Minutes func(h, m int) bool
	Seconds func(h, m, s int) bool
}

// apply copies the disabled options into a column configuration.
func (d DisabledTimes) apply(cfg *dtTimeCfg) {
	cfg.disH, cfg.disM, cfg.disS = d.Hours, d.Minutes, d.Seconds
}

type dtDateTimeState struct {
	field    dtFieldState
	draft    time.Time
	date     time.Time // day picked in the embedded month panel
	panel    dtPanelState
	ts       dtTimeState
	lastOpen bool
}

// DateTimePickerW is an input whose dropdown combines a month calendar with
// time columns; the value is committed with "确定" or Enter.
type DateTimePickerW struct {
	_ [0]func()

	c       *Context
	f       *dtField
	val     *Signal[time.Time]
	st      *dtDateTimeState
	format  string
	steps   [3]int
	changed bool
	forced  bool
	z       *lazy
	// DisabledDate / DisabledTime / Presets.
	disabledFn func(time.Time) bool
	disTime    func(day time.Time) DisabledTimes
	presets    []DatePreset
	place      Placement // popup placement (Ant placement)
	bounds     dtBounds  // MinDate / MaxDate
	showNow    bool      // the Now footer action (Ant showNow)
	defTime    time.Time // clock of a day picked without one (DefaultTime)
}

// DateTimePicker adds a date-time input bound to *val (zero = empty).
func DateTimePicker(c *Context, val *Signal[time.Time]) *DateTimePickerW {
	w := &DateTimePickerW{c: c, val: val, format: "2006-01-02 15:04:05", showNow: true}
	w.f = dtNewField(c, "datetimepicker", icon.Calendar)
	w.st = State[dtDateTimeState](c, w.f.n.id, nil)
	w.f.st = &w.st.field
	w.f.ph = c.Locale().SelectDateTime
	w.f.display = func() string { return dtFormat(w.val.Get(c), w.format) }
	// ConfigProvider.Defaults("DateTimePicker", ...): "format",
	// "placeholder", "allowClear", "width", "size", "variant",
	// "placement", "showNow".
	def := p2aDefaults(c, "DateTimePicker")
	def.str("format", &w.format)
	def.str("placeholder", &w.f.ph)
	def.flag("allowClear", &w.f.allowClear)
	def.px("width", &w.f.n.ln.Width)
	def.size(&w.f.size)
	def.str("variant", &w.f.variant)
	def.flag("showNow", &w.showNow)
	dtPlaceDefault(c, "DateTimePicker", &w.place)
	w.z = c.lazy(w.f.n, w.finish)
	return w
}

func (w *DateTimePickerW) Placeholder(s string) *DateTimePickerW { w.f.ph = s; return w }

// A11yLabel sets the accessible name (inside a FormItem the item label is
// used; the placeholder is the last resort).
func (w *DateTimePickerW) A11yLabel(s string) *DateTimePickerW { w.f.ed.setName(s); return w }

// Format sets the Go layout (default "2006-01-02 15:04:05"); omitting the
// seconds hides the second column.
func (w *DateTimePickerW) Format(f string) *DateTimePickerW    { w.format = f; return w }
func (w *DateTimePickerW) Steps(h, m, s int) *DateTimePickerW  { w.steps = [3]int{h, m, s}; return w }
func (w *DateTimePickerW) Status(s string) *DateTimePickerW    { w.f.status = s; return w }
func (w *DateTimePickerW) Size(s ControlSize) *DateTimePickerW { w.f.size = s; return w }
func (w *DateTimePickerW) Width(px float32) *DateTimePickerW   { w.f.n.ln.Width = px; return w }
func (w *DateTimePickerW) AllowClear(on bool) *DateTimePickerW { w.f.allowClear = on; return w }

// Variant sets the frame look: "outlined" (default), "filled",
// "borderless" or "underlined".
func (w *DateTimePickerW) Variant(v string) *DateTimePickerW { w.f.variant = v; return w }
func (w *DateTimePickerW) Layout(o ...layout.Option) *DateTimePickerW {
	flexbox.Apply(&w.f.n.ln.Style, o...)
	return w
}

// DisabledDate marks days that cannot be picked (called with UTC
// midnights); typed or preset values on such a day are not committed.
func (w *DateTimePickerW) DisabledDate(fn func(time.Time) bool) *DateTimePickerW {
	w.disabledFn = fn
	return w
}

// DisabledTime disables hours, minutes and seconds per day (Ant
// disabledTime): fn receives the drafted day (UTC midnight) and returns the
// options to grey out in the time columns. A value whose clock is disabled
// cannot be confirmed.
func (w *DateTimePickerW) DisabledTime(fn func(day time.Time) DisabledTimes) *DateTimePickerW {
	w.disTime = fn
	return w
}

// Placement sets where the dropdown opens: BottomStart (default),
// BottomEnd, TopStart or TopEnd (Ant placement); it flips when there is
// no room.
func (w *DateTimePickerW) Placement(p Placement) *DateTimePickerW { w.place = p; return w }

// MinDate limits the pickable days (Ant minDate): earlier days cannot be
// picked, typed or confirmed and the month arrows stop at t's month.
func (w *DateTimePickerW) MinDate(t time.Time) *DateTimePickerW { w.bounds.lo = t; return w }

// MaxDate limits the pickable days (Ant maxDate), like MinDate.
func (w *DateTimePickerW) MaxDate(t time.Time) *DateTimePickerW { w.bounds.hi = t; return w }

// ShowNow toggles the Now action in the footer (Ant showNow, on by
// default).
func (w *DateTimePickerW) ShowNow(on bool) *DateTimePickerW { w.showNow = on; return w }

// DefaultTime is the clock given to a day picked while no time is set
// (Element default-time, Ant showTime.defaultValue; default 00:00:00).
// Only its hour, minute and second are used.
func (w *DateTimePickerW) DefaultTime(t time.Time) *DateTimePickerW { w.defTime = t; return w }

// Presets adds a side list of named date-times (DatePreset.Value, else
// Range[0]) that commit immediately.
func (w *DateTimePickerW) Presets(p ...DatePreset) *DateTimePickerW { w.presets = p; return w }

// Disabled disables the picker.
func (w *DateTimePickerW) Disabled(on bool) *DateTimePickerW {
	if on {
		w.f.setDisabled()
	}
	return w
}

// Open forces the dropdown open (screenshots, tests).
func (w *DateTimePickerW) Open() *DateTimePickerW {
	w.forced = true
	w.st.field.pop.open = true
	return w
}

// IsOpen reports whether the dropdown is shown.
func (w *DateTimePickerW) IsOpen() bool { return w.st.field.pop.open }

// Changed reports a committed value this frame.
func (w *DateTimePickerW) Changed() bool { w.z.run(); return w.changed }

func (w *DateTimePickerW) loc() *time.Location {
	if !w.val.Get(w.c).IsZero() {
		return w.val.Get(w.c).Location()
	}
	return w.c.now.Location()
}

// timeCfg applies the DisabledTime options of t's day to cfg.
func (w *DateTimePickerW) timeCfg(cfg dtTimeCfg, t time.Time) dtTimeCfg {
	if w.disTime != nil && !t.IsZero() {
		w.disTime(dtDayUTC(t)).apply(&cfg)
	}
	return cfg
}

// blocked reports a value on a disabled day or at a disabled clock.
func (w *DateTimePickerW) blocked(t time.Time) bool {
	if t.IsZero() {
		return false
	}
	if w.disabledFn != nil && w.disabledFn(dtDayUTC(t)) {
		return true
	}
	return w.timeCfg(dtTimeCfg{cols: dtTimeCols(w.format)}, t).disabled(t)
}

func (w *DateTimePickerW) commit(t time.Time) {
	if w.blocked(t) {
		return
	}
	if !t.IsZero() && !t.Equal(w.val.Get(w.c)) {
		w.val.Set(t)
		w.changed = true
	}
	w.st.field.pop.open = false
	w.st.field.editing = false
	w.c.invalid = true
}

func (w *DateTimePickerW) finish() {
	c, st, f := w.c, w.st, w.f
	th := c.Theme
	// MinDate / MaxDate act like DisabledDate on days.
	w.disabledFn = w.bounds.limit(w.disabledFn, PickerDate, c.Locale().WeekStart)
	if f.n.ln.Width == 0 {
		f.n.ln.Width = 200
		if th.Flavor == theme.Element {
			f.n.ln.Width = 220
		}
	}
	nav, edited, submitted, cleared := f.process(!w.val.Get(w.c).IsZero())
	if w.forced && !f.disabled && !f.n.disabled {
		st.field.pop.open = true
	}
	if cleared {
		if !w.val.Get(w.c).IsZero() {
			w.val.Set(time.Time{})
			w.changed = true
		}
		return
	}
	if st.field.pop.open && !st.lastOpen {
		st.draft = w.val.Get(w.c)
		st.date = time.Time{}
		if !w.val.Get(w.c).IsZero() {
			st.date = dtDayUTC(w.val.Get(w.c))
		}
		st.ts.syncAll()
		st.ts.col = 0
		st.panel.sync(st.date, c.now)
		f.setText(dtFormat(st.draft, w.format))
	}
	st.lastOpen = st.field.pop.open
	if edited {
		if t, ok := dtParse(st.field.buf, w.format, w.loc()); ok {
			st.draft = t
			st.date = dtDayUTC(t)
			st.ts.syncAll()
			st.panel.sync(st.date, c.now)
		}
	}
	if submitted {
		if t, ok := dtParse(st.field.buf, w.format, w.loc()); ok {
			w.commit(t)
		}
	}
	base := st.draft
	if base.IsZero() {
		base = c.now
		if !st.date.IsZero() {
			base = time.Date(st.date.Year(), st.date.Month(), st.date.Day(), 0, 0, 0, 0, w.loc())
		}
	}
	hh := th.Components.DatePicker.HeaderHeight
	colH := dtPanelHeight(th) - (hh + 4) // the month panel height minus the time header and 4px pad
	cfg := w.timeCfg(dtTimeCfg{cols: dtTimeCols(w.format), steps: w.steps, colH: colH, base: base}, base)
	for _, k := range nav {
		if k.Key == input.KeyEnter {
			t := st.draft
			if p, ok := dtParse(st.field.buf, w.format, w.loc()); ok {
				t = p
			}
			w.commit(t)
			continue
		}
		if dtTimeKey(&st.draft, cfg, &st.ts, k.Key) {
			f.setText(dtFormat(st.draft, w.format))
		}
	}
	if !st.field.pop.open {
		st.lastOpen = false
		return
	}
	// Up / Down step the active time column (Left / Right switch columns);
	// the date is picked with the pointer or typed into the field.
	defer func() { f.ctl, f.act = st.ts.active() }()
	dtStylePanel(c, dtPanel(c, f.n.id, &st.field.pop, w.place, func() {
		Row(c, func() {
			if len(w.presets) > 0 {
				dtPresetList(c, w.presets, func(v time.Time) { w.commit(v) })
			}
			w.panel(cfg, hh)
		})
	}))
}

// panel builds the month panel, the time columns and the footer.
func (w *DateTimePickerW) panel(cfg dtTimeCfg, hh float32) {
	c, st, f := w.c, w.st, w.f
	loc := c.Locale()
	th := c.Theme
	Column(c, func() {
		Row(c, func() {
			if d, ok := dtDatePanel(c, &st.panel, st.date, w.disabledFn, w.bounds, false, nil); ok {
				st.date = d
				clock := st.draft
				if clock.IsZero() {
					clock = w.defTime // no time yet: DefaultTime (zero = midnight)
				}
				st.draft = time.Date(d.Year(), d.Month(), d.Day(), clock.Hour(), clock.Minute(), clock.Second(), 0, w.loc())
				f.setText(dtFormat(st.draft, w.format))
				c.invalid = true
			}
			Column(c, func() {
				tf := "15:04:05"
				if cfg.cols < 3 {
					tf = "15:04"
				}
				s := dtFormat(st.draft, tf)
				hn := c.add("dt-time-head", s)
				hn.ln.Height = hh
				hn.paint = func(l *paint.List, r geom.Rect) {
					l.Fill(geom.Rect{X: r.X, Y: r.Bottom() - 1, W: r.W, H: 1}, geom.Radii{}, th.Components.DatePicker.SplitColor)
					if s == "" {
						return
					}
					wt := text.Weight(th.FontWeightStrong)
					tw := entTextW(c, s, th.FontSize, wt)
					entText(c, l, s, r.X+(r.W-tw)/2, r, th.FontSize, wt, th.Text, 0)
				}
				cfg := w.timeCfg(cfg, st.draft) // the day may have changed above
				if dtTimeColumns(c, &st.draft, cfg, &st.ts) {
					f.setText(dtFormat(st.draft, w.format))
					if st.date.IsZero() {
						st.date = dtDayUTC(st.draft)
					}
				}
			}).Paint(func(l *paint.List, r geom.Rect) {
				x := r.X // divider on the inline-start edge, next to the days
				if c.IsRTL() {
					x = r.Right() - 1
				}
				l.Fill(geom.Rect{X: x, Y: r.Y, W: 1, H: r.H}, geom.Radii{}, th.Components.DatePicker.SplitColor)
			})
		})
		dtFooter(c, func() {
			now := func() time.Time {
				n := c.now.Truncate(time.Second)
				if cfg.cols < 3 {
					n = n.Truncate(time.Minute)
				}
				return n
			}
			if th.Flavor == theme.Element {
				if w.showNow && dtNowAction(c, loc.Now, w.blocked(now()), true) {
					w.commit(now())
				}
				Spacer(c)
				if Button(c, loc.OK).Small().Disabled(w.blocked(st.draft)).Clicked() {
					w.commit(st.draft)
				}
				return
			}
			if w.showNow && dtNowAction(c, loc.Now, w.blocked(now()), false) {
				w.commit(now())
			}
			Spacer(c)
			if Button(c, loc.OK).Primary().Small().Disabled(st.draft.IsZero() || w.blocked(st.draft)).Clicked() {
				w.commit(st.draft)
			}
		})
	})
}
