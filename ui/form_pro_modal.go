package ui

import (
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
)

// ModalFormW is a ProForm inside a Modal (Ant Design Pro ModalForm): the
// dialog's OK button submits (spinning while OnFinish runs) and the dialog
// closes once the values are saved.
type ModalFormW struct {
	_ [0]func()

	c        *Context
	open     *Signal[bool]
	title    string
	fields   []ProField
	vals     *Signal[ProValues]
	onFinish func(vals ProValues, done func(error))
	width    float32
	cols     int
	drawer   bool
	finished bool
	keep     bool
	readonly bool
}

type modalFormState struct {
	busy        bool
	submit      bool
	wasOpen     bool
	initialized bool
	initial     ProValues
}

// ModalForm starts a dialog form bound to open; chain options, then Show.
//
// ConfigProvider.Defaults("ModalForm" / "DrawerForm", ...) keys: "width",
// "columns" (number).
func ModalForm(c *Context, open *Signal[bool], title string, fields []ProField) *ModalFormW {
	return (needShow(c, &ModalFormW{c: c, open: open, title: title, fields: fields, cols: 1, width: 800, keep: true})).defaults("ModalForm")
}

func (m *ModalFormW) defaults(comp string) *ModalFormW {
	if v, ok := p2bNum(m.c, comp, "width"); ok && v > 0 {
		m.width = float32(v)
	}
	if n, ok := proPropInt(m.c, comp, "columns"); ok && n > 0 {
		m.cols = n
	}
	return m
}

// DrawerForm is ModalForm in a right-side drawer (Ant Design Pro
// DrawerForm).
func DrawerForm(c *Context, open *Signal[bool], title string, fields []ProField) *ModalFormW {
	return (needShow(c, &ModalFormW{c: c, open: open, title: title, fields: fields, cols: 1, drawer: true, width: 800, keep: true})).defaults("DrawerForm")
}

// Values binds the values.
func (m *ModalFormW) Values(v *Signal[ProValues]) *ModalFormW { m.vals = v; return m }

// OnFinish receives the validated values; call done (from any goroutine)
// when saved. A nil error closes the dialog.
func (m *ModalFormW) OnFinish(fn func(vals ProValues, done func(error))) *ModalFormW {
	m.onFinish = fn
	return m
}

// Width sets the dialog width (drawer: its size).
func (m *ModalFormW) Width(px float32) *ModalFormW { m.width = px; return m }

// Columns lays the fields out in n grid columns.
func (m *ModalFormW) Columns(n int) *ModalFormW { m.cols = max(1, n); return m }

// KeepValues keeps the values after closing (the default, as in Pro v3).
func (m *ModalFormW) KeepValues() *ModalFormW { m.keep = true; return m }

// DestroyOnHidden resets the field values when the form is opened again
// (Pro modalProps/drawerProps.destroyOnHidden). By default values survive.
func (m *ModalFormW) DestroyOnHidden(on bool) *ModalFormW { m.keep = !on; return m }

// Readonly shows the values read-only (a details dialog): the drawer
// drops its OK button and the modal's OK just closes it.
func (m *ModalFormW) Readonly(on bool) *ModalFormW { m.readonly = on; return m }

// Finished reports a completed submit (the dialog just closed), once.
func (m *ModalFormW) Finished() bool { return m.finished }

// Show builds the dialog (nothing while closed).
func (m *ModalFormW) Show() *ModalFormW {
	m.c.didShow(m)
	c := m.c
	loc := c.Locale()
	st := state[modalFormState](c, hashID(c.scope, "modal-form", m.title), nil)
	if m.vals == nil {
		m.vals = *state(c, hashID(c.scope, "modal-form-vals", m.title), func() *Signal[ProValues] { return NewSignal(ProValues{}) })
	}
	if m.open.Get(m.c) && !st.initialized {
		st.initialized = true
		before := m.vals.Get(c)
		initial := before.Clone()
		proInitial(m.fields, initial)
		publishProValues(m.vals, before, initial)
		st.initial = initial
	}
	if !m.open.Get(m.c) && st.wasOpen && !m.keep {
		m.vals.Set(st.initial.Clone())
	}
	st.wasOpen = m.open.Get(m.c)
	var pf *ProFormW
	form := func() {
		pf = ProForm(c, m.fields).Values(m.vals).Columns(m.cols).NoSubmitter().Readonly(m.readonly)
		if m.onFinish != nil {
			pf.OnFinish(m.onFinish)
		}
		pf.Show()
		if st.submit {
			st.submit = false
			pf.Submit()
		}
		st.busy = pf.Submitting()
		if pf.Finished() {
			m.finished = true
			m.open.Set(false)
			c.touch()
		}
	}
	if m.drawer {
		d := Drawer(c, m.open, m.title)
		if m.width > 0 {
			d.Size(m.width)
		}
		d.Footer(func() {
			if Button(c, loc.Cancel).Clicked() {
				m.open.Set(false)
				c.touch()
			}
			if !m.readonly && Button(c, loc.OK).Primary().Loading(st.busy).Clicked() {
				st.submit = true
				c.touch()
			}
		})
		d.Body(form)
		return m
	}
	md := Modal(c, m.open, m.title).ConfirmLoading(st.busy)
	if m.width > 0 {
		md.Width(m.width)
	}
	// The footer and the form exchange submit status in the same build.
	c.assembleInline(func() {
		md.Body(func() { inlineColumn(c, form, layout.Padding(geom.Insets{Top: 12})) })
	})
	if md.Ok() {
		if m.readonly {
			m.open.Set(false)
		} else {
			st.submit = true
		}
		c.touch()
	}
	return m
}
