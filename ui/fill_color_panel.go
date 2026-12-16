package ui

// ColorPickerPanel: the ColorPicker panel as an embeddable widget without
// trigger or popup (Element Plus el-color-picker-panel). The saturation /
// value square, hue and alpha bars, preset swatches and Ant's inputs are
// the ColorPicker's own builders (entry_color.go), driven through a
// ColorPickerW that is never shown as a trigger.

import (
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/theme"
)

// ColorPickerPanelW is an inline color panel bound to a color.
type ColorPickerPanelW struct {
	_ [0]func()

	c      *Context
	cp     *ColorPickerW
	box    *Box
	border bool
	off    bool
	z      *lazy
}

// ColorPickerPanel adds an inline color panel bound to *val; changes apply
// immediately in every design system (there is no confirm step).
//
//	ui.ColorPickerPanel(c, &col).Presets(theme.Hex("#409eff"), theme.Hex("#67c23a"))
func ColorPickerPanel(c *Context, val *Signal[theme.Color]) *ColorPickerPanelW {
	w := &ColorPickerPanelW{c: c, border: true}
	w.box = c.box("fill-colorpanel", layout.Column, nil)
	w.box.n.ln.NoStretch = true
	cp := &ColorPickerW{c: c, val: val, status: c.itemStatus, loc: c.Locale(), size: c.defaultSize(), n: w.box.n, gcol: draftSignal(theme.Color{})}
	cp.cpTheme(c)
	cp.presetName = cp.loc.ColorPicker.Presets
	cp.st = state(c, hashID(w.box.n.id, "fill-cp"), func() cpState { return cpState{format: NewSignal[string]("hex")} })
	cp.configDefaults() // Defaults("ColorPicker", ...): size, allowClear, disabledAlpha, format
	w.cp = cp
	w.z = c.lazy(w.box.n, w.build)
	return w
}

// ColorPickerPanelGradient adds an inline panel bound to a linear
// gradient: the stop bar and angle input of ColorPickerGradient above the
// editors of the selected stop's color. ColorPickerPanel (single color)
// is unchanged.
//
//	ui.ColorPickerPanelGradient(c, &g).NoAlpha()
func ColorPickerPanelGradient(c *Context, val *Signal[theme.Gradient]) *ColorPickerPanelW {
	w := ColorPickerPanel(c, draftSignal(theme.Color{}))
	w.cp.grad = val
	w.cp.gradient = val.Get(c)
	w.cp.gradLoad()
	return w
}

// Presets adds preset swatches (Element predefine, Ant presets).
func (w *ColorPickerPanelW) Presets(cols ...theme.Color) *ColorPickerPanelW {
	w.cp.presets = cols
	return w
}

// PresetGroups shows several titled preset groups (see
// ColorPickerW.PresetGroups).
func (w *ColorPickerPanelW) PresetGroups(groups ...ColorPresetGroup) *ColorPickerPanelW {
	w.cp.groups = groups
	return w
}

// PresetLabel names the preset group (Ant).
func (w *ColorPickerPanelW) PresetLabel(s string) *ColorPickerPanelW { w.cp.presetName = s; return w }

// DisabledFormat leaves the format select out (Ant disabledFormat).
func (w *ColorPickerPanelW) DisabledFormat(on bool) *ColorPickerPanelW {
	w.cp.noFormat = on
	return w
}

// NoAlpha hides the alpha bar and input.
func (w *ColorPickerPanelW) NoAlpha() *ColorPickerPanelW { w.cp.noAlpha = true; return w }

// Format sets the value text format: "hex" (default), "rgb", "hsb" or
// "hsv".
func (w *ColorPickerPanelW) Format(f string) *ColorPickerPanelW { w.cp.Format(f); return w }

// AllowClear adds the "no color" control (Ant).
func (w *ColorPickerPanelW) AllowClear() *ColorPickerPanelW { w.cp.allowClear = true; return w }

// Border toggles the panel border (default on).
func (w *ColorPickerPanelW) Border(on bool) *ColorPickerPanelW { w.border = on; return w }

// Disabled turns the panel off.
func (w *ColorPickerPanelW) Disabled(on bool) *ColorPickerPanelW {
	if on {
		w.off = true
	}
	return w
}

// Changed reports a new color this frame.
func (w *ColorPickerPanelW) Changed() bool { w.z.run(); return w.cp.changed }

// ID returns the panel's ID.
func (w *ColorPickerPanelW) ID() ID { return w.box.n.id }

func (w *ColorPickerPanelW) build() {
	c, th, cp := w.c, w.cp.th, w.cp
	if cp.grad != nil {
		cp.gradLoad()
	}
	cp.sync(false)
	h0 := cp.st.hsva
	el := th.Flavor == theme.Element
	n := w.box.n
	if w.border {
		rad := th.RadiusLG
		if el {
			rad = th.Radius
		}
		w.box.Bg(th.BgElevated).Radius(rad).Border(1, th.BorderSecondary)
	}
	tk := cp.tk
	body := func() {
		if el {
			inlineColumn(c, w.element, layout.Pad(tk.PanelPadding), layout.Gap(8), layout.W(tk.PanelWidth))
		} else {
			inlineColumn(c, cp.panelAnt, layout.Pad(tk.PanelPadding), layout.Gap(12), layout.W(tk.PanelWidth))
		}
	}
	c.inlineBody(n, func() { Disabled(c, w.off, body) })
	if w.off {
		w.box.Opacity(0.55)
	}
	// Element's builders keep a draft; the panel commits it at once.
	if el && cp.st.hsva != h0 {
		if col := theme.FromHSVA(cp.st.hsva); col != cp.val.Get(w.c) {
			cp.val.Set(col)
			cp.changed = true
		}
		cp.st.synced = cp.val.Get(w.c)
	}
	if cp.grad != nil {
		cp.gradStore()
	}
}

// element lays out Element's panel: square + vertical hue, alpha bar,
// presets and the value input (no confirm buttons).
func (w *ColorPickerPanelW) element() {
	c, cp := w.c, w.cp
	st := cp.st
	if cp.grad != nil {
		cp.gradientEditor()
	}
	cp.elPalette()
	if !cp.noAlpha {
		cp.bar("alpha", false, 0, cp.tk.BarHeight)
	}
	cp.presetsElement()
	if st.ids[0] == 0 || !c.focusedOn(st.ids[0]) {
		st.bufs[0] = cp.formatHSVA(st.hsva)
	}
	inlineRow(c, func() {
		in := draftInput(c, &st.bufs[0]).Size(Small).Layout(layout.Grow(1))
		st.ids[0] = in.ID()
		fillSem(c, in.ed, a11y.RoleTextbox, c.Locale().ColorPicker.Value)
		if in.Submitted() || in.Changed() {
			if v, err := theme.ParseColor(st.bufs[0]); err == nil {
				cp.applyColor(v)
			}
		}
	}, layout.Middle())
}
