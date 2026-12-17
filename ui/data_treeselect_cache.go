package ui

import (
	"slices"
	"sort"
	"strings"
)

type tsDataKey struct {
	first   *TreeSelectNode
	n       int
	version widgetSliceVersion
}

type tsIndexEntry struct {
	node             *TreeSelectNode
	parent           string
	hasParent        bool
	order, pos, size int
}

type tsRowsKey struct {
	query           string
	expGen, virtual int
}

type tsDataCache struct {
	key     tsDataKey
	index   map[string]tsIndexEntry
	rowsKey tsRowsKey
	rowsOK  bool
	rows    tsDropdownRows
}

func (w *TreeSelectW) cached() bool { return w.dataVersion.source != nil }

func (w *TreeSelectW) syncData() {
	st := w.st
	key := tsDataKey{n: len(w.nodes), version: w.dataVersion}
	if key.n > 0 {
		key.first = &w.nodes[0]
	}
	if st.data != nil && st.data.key == key {
		return
	}
	st.clearRows()
	d := &tsDataCache{key: key, index: make(map[string]tsIndexEntry, key.n)}
	order := 0
	var walk func([]TreeSelectNode, string, bool)
	walk = func(nodes []TreeSelectNode, parent string, hasParent bool) {
		for i := range nodes {
			nd := &nodes[i]
			if _, exists := d.index[nd.Value]; !exists {
				d.index[nd.Value] = tsIndexEntry{nd, parent, hasParent, order, i + 1, len(nodes)}
			}
			order++
			walk(nd.Children, nd.Value, true)
		}
	}
	walk(w.nodes, "", false)
	st.data = d
}

func (st *tsState) clearRows() {
	clear(st.rows)
	st.rows = st.rows[:0]
	clear(st.spans)
	st.spans = st.spans[:0]
}

func (w *TreeSelectW) find(value string) *TreeSelectNode {
	if w.view != nil && w.nodes == nil {
		if node, ok := w.view.get(w.c, value); ok {
			node = treeSelectNodeWithChildren(value, node, nil)
			return &node
		}
		return nil
	}
	if w.cached() {
		return w.st.data.index[value].node
	}
	return tsFind(w.nodes, value)
}

func (w *TreeSelectW) setExpansion(value string, on bool) {
	if w.view != nil {
		w.view.setOpen(w.c, value, on, false)
		return
	}
	st := w.st
	if w.cached() && st.expanded[value] != on {
		st.expGen++
	}
	st.expanded[value] = on
}

func (w *TreeSelectW) cachedRows() tsDropdownRows {
	d := w.st.data
	key := tsRowsKey{query: strings.TrimSpace(w.box.st.query), expGen: w.st.expGen, virtual: w.virtual}
	if w.filterFn != nil && key.query != "" {
		d.rowsOK = false // custom predicates may depend on state outside the tree
		return w.buildDropdownRows()
	}
	if !d.rowsOK || d.rowsKey != key {
		d.rows = w.buildDropdownRows()
		d.rows.indexed = true
		d.rowsKey, d.rowsOK = key, true
	}
	return d.rows
}

func (w *TreeSelectW) navigationRows() tsDropdownRows {
	if w.view != nil && strings.TrimSpace(w.box.st.query) == "" {
		return w.dropdownRows()
	}
	if w.cached() && (w.filterFn == nil || strings.TrimSpace(w.box.st.query) == "") {
		return w.cachedRows()
	}
	rows := w.rows()
	return tsDropdownRows{flat: rows, count: len(rows)}
}

func (r tsDropdownRows) spanAt(i int) int {
	return sort.Search(len(r.spans), func(j int) bool {
		s := r.spans[j]
		return i < s.first+s.end-s.start
	})
}

func (r tsDropdownRows) at(i int) tsRow {
	if r.view != nil {
		w := r.view
		return w.viewRow(w.view.at(w.c, i), true)
	}
	if r.spans == nil {
		return r.flat[i]
	}
	s := r.spans[r.spanAt(i)]
	return tsRow{nd: &s.nodes[s.start+i-s.first], depth: s.depth, parent: s.parent}
}

func (w *TreeSelectW) indexedExpanded() []string {
	idx := w.st.data.index
	var out []string
	for value, on := range w.st.expanded {
		if on && idx[value].node != nil {
			out = append(out, value)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return idx[a].order - idx[b].order })
	return out
}
