package ui

import (
	"github.com/tangoui/tango/ui/layout"
)

// CheckAllW is the select-all group CheckAll returns.
type CheckAllW struct {
	_ [0]func()

	changed bool
}

// Changed reports whether the selection changed this frame.
func (w *CheckAllW) Changed() bool { return w.changed }

// CheckAll renders a "全选" checkbox (indeterminate when only part of the
// options is selected) above a checkbox group bound to *selected. Disabled
// options keep their state. Changed on the result reports a selection
// change.
func CheckAll(c *Context, selected *Signal[[]string], opts []Option) *CheckAllW {
	return &CheckAllW{changed: checkAll(c, c.Locale().SelectAll, selected, opts)}
}

func checkAll(c *Context, label string, selected *Signal[[]string], opts []Option) bool {
	changed := false
	inlineColumn(c, func() {
		enabled, on := 0, 0
		values := selected.Get(c)
		in := newSelIndex(&values)
		for _, o := range opts {
			if o.Disabled {
				continue
			}
			enabled++
			if in.has(o.Value) {
				on++
			}
		}
		all := enabled > 0 && on == enabled
		if checkbox(c, label, all).Indeterminate(on > 0 && !all).Disabled(enabled == 0).Changed() {
			changed = true
			selected.Set(caSetAll(selected.Get(c), opts, !all))
		}
		if CheckboxGroup(c, selected, opts).Changed() {
			changed = true
		}
	}, layout.Gap(8))
	return changed
}

// caSetAll checks (on) or unchecks every enabled option, keeping disabled
// options and unknown values untouched and the option order stable.
func caSetAll(sel []string, opts []Option, on bool) []string {
	enabled := map[string]bool{}
	for _, o := range opts {
		if !o.Disabled {
			enabled[o.Value] = true
		}
	}
	var out []string
	for _, v := range sel {
		if !enabled[v] {
			out = append(out, v)
		}
	}
	if on {
		for _, o := range opts {
			if !o.Disabled {
				out = append(out, o.Value)
			}
		}
	}
	return out
}
