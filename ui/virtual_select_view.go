package ui

import (
	"sort"
	"strings"
)

type virtualSelectView struct {
	source                 View[string, Option]
	view                   View[string, Option]
	grouped                View[string, Option]
	groups, filteredGroups View[string, Group[string, string, Option]]
	exact                  View[string, Option]
	query                  *Signal[string]
	test                   func(string, Option) bool
}

func (m *virtualSelectView) use(source View[string, Option]) {
	if reactiveEqual(m.source, source) {
		return
	}
	m.source = source
	m.query = NewSignal("")
	query := m.query
	m.view = widgetFilter(source, func(c *Context, _ string, option Option) bool {
		return m.matches(query.Get(c), option)
	})
	m.grouped = widgetFilter(source, func(_ *Context, _ string, option Option) bool {
		return option.Group != ""
	})
	m.exact = widgetFilter(source, func(c *Context, _ string, option Option) bool {
		return query.Get(c) == option.Label
	})
	groupKey := func(_ string, option Option) string { return option.Group }
	sameOrder := func(_, _ string) int { return 0 }
	m.groups = groupBy(source, groupKey, sameOrder)
	m.filteredGroups = groupBy(m.view, groupKey, sameOrder)
}

func (m *virtualSelectView) matches(query string, option Option) bool {
	if query == "" {
		return true
	}
	if m.test != nil {
		return m.test(query, option)
	}
	return strings.Contains(strings.ToLower(option.Label), strings.ToLower(query))
}

type virtualSelectGroup struct {
	view       View[string, Option]
	start, end int
	header     bool
}

type virtualSelectRows struct {
	legacy   []fillVSRow
	view     View[string, Option]
	n        int
	existing int
	create   bool
	groups   []virtualSelectGroup
	added    []int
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
	if i >= r.existing {
		return fillVSRow{opt: int32(r.added[i-r.existing]), group: -1, pos: int32(position), local: true}
	}
	if len(r.groups) != 0 {
		at := sort.Search(len(r.groups), func(j int) bool { return i < r.groups[j].end })
		g := r.groups[at]
		j := i - g.start
		if g.header {
			if j == 0 {
				return fillVSRow{opt: fillVSHeader, group: int32(at)}
			}
			j--
		}
		return fillVSRow{key: g.view.KeyAt(c, j), opt: int32(j), group: int32(at), pos: int32(j + 1)}
	}
	return fillVSRow{key: r.view.KeyAt(c, i), opt: int32(i), group: -1, pos: int32(position)}
}

func (r virtualSelectRows) indexOf(c *Context, key string, added []Option) int {
	offset := 0
	if r.create {
		offset = 1
	}
	if len(r.groups) == 0 {
		if i := r.view.IndexOf(c, key); i >= 0 {
			return offset + i
		}
	} else {
		for _, group := range r.groups {
			if i := group.view.IndexOf(c, key); i >= 0 {
				if group.header {
					i++
				}
				return offset + group.start + i
			}
		}
	}
	for i, index := range r.added {
		if added[index].Value == key {
			return offset + r.existing + i
		}
	}
	return -1
}

func (w *VirtualSelectW) viewRows() virtualSelectRows {
	c, st, model := w.c, w.st, w.view
	q := w.query()
	model.test = w.filterFn
	model.query.Set(q)
	view, groups := model.source, model.groups
	if q != "" && w.remote == nil {
		view, groups = model.view, model.filteredGroups
	}
	rows := virtualSelectRows{view: view, existing: view.Len(c)}
	st.glabels, st.gsize = st.glabels[:0], st.gsize[:0]
	if model.grouped.Len(c) != 0 {
		rows.existing = 0
		for i := range groups.Len(c) {
			key, group := groups.At(c, i)
			n := group.Items.Len(c)
			start := rows.existing
			rows.existing += n
			if key != "" {
				rows.existing++
			}
			st.glabels = append(st.glabels, key)
			st.gsize = append(st.gsize, int32(n))
			rows.groups = append(rows.groups, virtualSelectGroup{group.Items, start, rows.existing, key != ""})
		}
	}
	exact := false
	for i, item := range st.created {
		if _, replaced := model.source.Get(c, item.Value); replaced {
			continue
		}
		if w.remote != nil || model.matches(q, item) {
			rows.added = append(rows.added, i)
		}
		exact = exact || item.Label == q
	}
	rows.create = w.allowCreate && q != "" && !exact && model.exact.Len(c) == 0
	rows.n = rows.existing + len(rows.added)
	if rows.create {
		rows.n++
	}
	w.viewSize = rows.n
	return rows
}

func (w *VirtualSelectW) drawOption(rows virtualSelectRows, at int, selected map[string]bool, height float32) {
	row := rows.at(w.c, at)
	if rows.view != nil && row.opt >= 0 && !row.local {
		Scope(w.c, row.key, func() { w.row(at, row, selected, height) })
	} else {
		w.row(at, row, selected, height)
	}
}
