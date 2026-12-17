package ui

import "strings"

type virtualSelectView struct {
	source View[string, Option]
	view   View[string, Option]
	query  *Signal[string]
	test   func(string, Option) bool
}

func (m *virtualSelectView) use(source View[string, Option]) {
	if reactiveEqual(m.source, source) {
		return
	}
	m.source = source
	m.query = NewSignal("")
	query := m.query
	m.view = widgetFilter(source, func(c *Context, _ string, option Option) bool {
		q := query.Get(c)
		if q == "" {
			return true
		}
		if m.test != nil {
			return m.test(q, option)
		}
		return strings.Contains(strings.ToLower(option.Label), strings.ToLower(q))
	})
}

type virtualSelectRows struct {
	legacy []fillVSRow
	view   View[string, Option]
	n      int
	create bool
}

func (r virtualSelectRows) len() int { return r.n }

func (r virtualSelectRows) at(c *Context, i int) fillVSRow {
	if r.view == nil {
		return r.legacy[i]
	}
	position := i + 1
	if r.create {
		if i == 0 {
			return fillVSRow{opt: fillVSCreate, group: -1, pos: 1}
		}
		i--
	}
	return fillVSRow{key: r.view.KeyAt(c, i), opt: int32(i), group: -1, pos: int32(position)}
}

func (w *VirtualSelectW) viewRows() virtualSelectRows {
	model := w.view
	q := w.query()
	model.test = w.filterFn
	if w.remote == nil {
		model.query.Set(q)
	}
	view := model.source
	if q != "" && w.remote == nil {
		view = model.view
	}
	n := view.Len(w.c)
	create := false
	if w.allowCreate && q != "" {
		_, exists := model.source.Get(w.c, q)
		create = !exists
		if create {
			n++
		}
	}
	w.viewSize = n
	return virtualSelectRows{view: view, n: n, create: create}
}

func (w *VirtualSelectW) drawOption(rows virtualSelectRows, at int, selected map[string]bool, height float32) {
	row := rows.at(w.c, at)
	if rows.view != nil && row.opt >= 0 {
		Scope(w.c, row.key, func() { w.row(at, row, selected, height) })
	} else {
		w.row(at, row, selected, height)
	}
}
