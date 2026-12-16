package ui

import "slices"

// Tree Height + DataVersion: the cache that makes a Height tree's frame
// follow the viewport instead of the node count (see TreeW.DataVersion).
// Without DataVersion, the viewport still reads the current tree on
// every frame.
//
// Everything cached is derived (maps of keys, pointers into the caller's
// nodes, flattened rows); no TreeNode is copied, so titles, Disabled and
// the other fields are always read live. What the cache keeps is the
// structure: which nodes exist under which parent, which are shown, and
// their check states. A structural change made in place (same top-level
// slice, same length) shows only after DataVersion changes.

// treeDataKey identifies the node data: the top-level slice (identity and
// length) and the DataVersion. nodes (&nodes[0]) keeps the caller's
// previous slice reachable until the key is replaced or the tree's state
// is dropped: the price of never matching a new slice at a reused address.
type treeDataKey struct {
	nodes *TreeNode
	n     int
	ver   int
}

// treeVisKey identifies the input of the Filter visibility map besides the
// data (a FilterMethod function is assumed to depend only on the keyword
// and the node: change DataVersion when its result changes otherwise).
type treeVisKey struct {
	search string
	fn     bool
}

type treeVerCache struct {
	data   treeDataKey
	dataOK bool
	// Data-derived: key → parent key, key → node (a pointer into the
	// caller's nodes).
	parents map[string]string
	index   map[string]*TreeNode

	// Filter visibility (w.visible) and its generation.
	visKey treeVisKey
	visOK  bool
	vis    map[string]bool
	visGen int

	// Flattened visible rows, built for the expanded keys exp (a copy) and
	// the visibility generation visGen; rowIdx maps a key to its row.
	rowsOK  bool
	exp     []string
	rowsVis int
	rows    []treeFlatRow
	rowIdx  map[string]int

	// Check states for the checked keys chk (a copy) and strict.
	chkOK      bool
	chk        []string
	strict     bool
	full, half map[string]bool
}

// DataVersion turns on the cache for a virtual scrolling tree and tells
// it that its nodes were modified in place. The tree keeps the parent
// map, Filter visibility, flattened visible rows and check states
// between frames while the top-level nodes slice (identity and length),
// v, the expanded keys, the search
// keyword and the checked keys stay the same, so a frame costs O(rows in
// view) instead of O(nodes). Titles and the other node fields are read
// live; a structural change made in place (children added, removed or
// replaced, keys changed, a title edit that changes a Filter match) shows
// only after v changes (or with a new slice). The check states, parents'
// checked and half-checked marks included, are cached too: a child's
// Disabled or DisableCheckbox changed in place (which changes how checks
// cascade) also needs a change of v. Without DataVersion the tree
// rebuilds all of this every frame, as before.
func (w *TreeW) DataVersion(v int) *TreeW { w.version, w.verSet = v, true; return w }

// cached reports whether the Height + DataVersion cache is in use.
func (w *TreeW) cached() bool { return w.verSet && w.height > 0 && w.virtual }

// syncData drops the cache when the node data changed and returns it with
// the data-derived maps built.
func (w *TreeW) syncData() *treeVerCache {
	vc := &w.st.vc
	k := treeDataKey{n: len(w.nodes), ver: w.version}
	if len(w.nodes) > 0 {
		k.nodes = &w.nodes[0]
	}
	if vc.dataOK && vc.data == k {
		return vc
	}
	*vc = treeVerCache{data: k, dataOK: true, visGen: vc.visGen + 1,
		parents: map[string]string{}, index: map[string]*TreeNode{}}
	treeWalk(w.nodes, func(n *TreeNode, path []string) {
		if len(path) > 0 {
			vc.parents[n.Key] = path[len(path)-1]
		}
		vc.index[n.Key] = n // the last of equal keys, as find
	})
	return vc
}

// cachedVisible returns the Filter visibility map for the current search
// (the same map as show's uncached walk).
func (w *TreeW) cachedVisible(vc *treeVerCache) map[string]bool {
	k := treeVisKey{search: w.search, fn: w.filterFn != nil}
	if vc.visOK && vc.visKey == k {
		return vc.vis
	}
	vis := map[string]bool{}
	treeWalk(w.nodes, func(n *TreeNode, path []string) {
		if w.matches(n) {
			vis[n.Key] = true
			for _, p := range path {
				vis[p] = true
			}
		}
	})
	vc.visKey, vc.visOK, vc.vis = k, true, vis
	vc.visGen++
	return vis
}

// rowsNow returns the flattened visible rows: flatRows itself without the
// cache, the cached rows while their inputs are unchanged with it.
func (w *TreeW) rowsNow() []treeFlatRow {
	if !w.cached() {
		old := w.st.flat
		w.st.flat = w.flattenWithExpandedSet(old[:0])
		if len(w.st.flat) < len(old) {
			clear(old[len(w.st.flat):])
		}
		return w.st.flat
	}
	vc := &w.st.vc
	gen := 0
	if w.visible != nil {
		gen = vc.visGen
	}
	if vc.rowsOK && vc.rowsVis == gen && slices.Equal(vc.exp, w.expanded.Get(w.c)) {
		return vc.rows
	}
	rows := w.flattenWithExpandedSet(nil)
	idx := make(map[string]int, len(rows))
	for i, r := range rows {
		if _, dup := idx[r.nd.Key]; !dup {
			idx[r.nd.Key] = i // the first, as treeFlatIndex
		}
	}
	vc.rowsOK, vc.rowsVis, vc.rows, vc.rowIdx = true, gen, rows, idx
	vc.exp = append(vc.exp[:0], w.expanded.Get(w.c)...)
	return rows
}

func (w *TreeW) flattenWithExpandedSet(dst []treeFlatRow) []treeFlatRow {
	w.indexExpanded()
	rows := w.flatRows(dst)
	w.expIdx = nil
	return rows
}

func (w *TreeW) indexExpanded() {
	if len(w.expanded.Get(w.c)) >= 8 {
		w.expIdx = make(map[string]bool, len(w.expanded.Get(w.c)))
		for _, k := range w.expanded.Get(w.c) {
			w.expIdx[k] = true
		}
	}
}

// indexSpanExpansion checks the live expansion keys before sharing the
// membership index across builds. The tree nodes themselves are read live.
func (w *TreeW) indexSpanExpansion() {
	keys := w.expanded.Get(w.c)
	if len(keys) < 8 {
		return
	}
	st := w.st
	if !slices.Equal(st.spanExp, keys) {
		if st.spanExpIdx == nil {
			st.spanExpIdx = make(map[string]bool, len(keys))
		} else {
			clear(st.spanExpIdx)
		}
		for _, k := range keys {
			st.spanExpIdx[k] = true
		}
		old := st.spanExp
		st.spanExp = append(old[:0], keys...)
		if len(st.spanExp) < len(old) {
			clear(old[len(st.spanExp):])
		}
	}
	w.expIdx = st.spanExpIdx
}

// rowIndex is treeFlatIndex(rows, key) for rows returned by rowsNow.
func (w *TreeW) rowIndex(rows []treeFlatRow, key string) int {
	if !w.cached() || key == "" {
		return treeFlatIndex(rows, key)
	}
	if i, ok := w.st.vc.rowIdx[key]; ok {
		return i
	}
	return -1
}

// cachedChecks returns treeConduct's (or CheckStrictly's) check states for
// the checked keys, reusing them while the keys and strict are unchanged.
func (w *TreeW) cachedChecks(vc *treeVerCache) (full, half map[string]bool) {
	if vc.chkOK && vc.strict == w.strict && slices.Equal(vc.chk, w.checked.Get(w.c)) {
		return vc.full, vc.half
	}
	if w.strict {
		full, half = map[string]bool{}, map[string]bool{}
		for _, k := range w.checked.Get(w.c) {
			full[k] = true
		}
	} else {
		full, half = treeConduct(w.nodes, w.checked.Get(w.c))
	}
	vc.chkOK, vc.strict, vc.full, vc.half = true, w.strict, full, half
	vc.chk = append(vc.chk[:0], w.checked.Get(w.c)...)
	return full, half
}
