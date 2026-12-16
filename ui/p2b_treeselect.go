package ui

// TreeSelect: lazy loading (LoadData + TreeSelectNode.IsLeaf, the same
// polling contract as Tree.LoadData), a virtual dropdown for long trees
// (only the visible rows are built, as in VirtualTree) and the checked
// strategy of checkable mode.

import (
	"maps"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/layout"
)

// LoadData enables lazy loading with Tree's contract: expanding a node
// that has no Children and is not IsLeaf calls fn(value) every frame until
// it returns false (true = still loading); the application appends the
// children to its node slice meanwhile. A spinner replaces the switcher.
func (w *TreeSelectW) LoadData(fn func(value string) bool) *TreeSelectW { w.loadData = fn; return w }

// ShowCheckedStrategy chooses the tags of Checkable mode (default
// ShowChild: checked leaves; ShowParent: a fully checked parent replaces
// its children; ShowAll: every checked node). By default the bound value
// holds the checked leaves and Checked returns the strategy's values; with
// StrategyValue(true) the bound value itself follows the strategy (Ant).
func (w *TreeSelectW) ShowCheckedStrategy(s CheckedStrategy) *TreeSelectW { w.strategy = s; return w }

// StrategyValue makes the bound value of Checkable mode follow the checked
// strategy, as Ant's value does: with ShowParent a fully checked parent is
// stored instead of its leaves, with ShowAll parents and leaves are both
// stored. Values written by the application are read the same way (a
// parent value checks its whole subtree). Default false: the value holds
// the checked leaves whatever the strategy (lossless with lazy loading and
// disabled nodes, and what earlier versions stored).
func (w *TreeSelectW) StrategyValue(on bool) *TreeSelectW { w.stratVal = on; return w }

// ExpandedKeys binds the expanded nodes of the dropdown to *keys
// (controlled treeExpandedKeys): the tree shows exactly these nodes open,
// and expanding or collapsing (pointer, keyboard, opening on the current
// value, search) writes the new list back in tree order. DefaultExpandAll
// only seeds an empty list at the first frame.
func (w *TreeSelectW) ExpandedKeys(keys *Signal[[]string]) *TreeSelectW { w.expKeys = keys; return w }

// ExpandChanged reports that the bound ExpandedKeys changed this frame.
func (w *TreeSelectW) ExpandChanged() bool { w.z.run(); return w.expChange }

// expandIn replaces the retained expansion with the bound keys.
func (w *TreeSelectW) expandIn() {
	m := make(map[string]bool, len(w.expKeys.Get(w.c)))
	for _, k := range w.expKeys.Get(w.c) {
		m[k] = true
	}
	if w.verSet && !maps.Equal(m, w.st.expanded) {
		w.st.expGen++
	}
	w.st.expanded = m
}

// expandOut writes the expansion back to the bound keys: expanded nodes in
// tree order, then keys of nodes not in the tree (yet) in their old order.
func (w *TreeSelectW) expandOut() {
	var out []string
	seen := map[string]bool{}
	var walk func(ns []TreeSelectNode)
	walk = func(ns []TreeSelectNode) {
		for i := range ns {
			if w.st.expanded[ns[i].Value] {
				out = append(out, ns[i].Value)
				seen[ns[i].Value] = true
			}
			walk(ns[i].Children)
		}
	}
	if w.verSet {
		out = w.indexedExpanded()
		for _, k := range out {
			seen[k] = true
		}
	} else {
		walk(w.nodes)
	}
	for _, k := range w.expKeys.Get(w.c) {
		if !seen[k] && w.st.expanded[k] && w.find(k) == nil {
			out = append(out, k)
			seen[k] = true
		}
	}
	old := w.expKeys.Get(w.c)
	same := len(old) == len(out)
	for i := 0; same && i < len(out); i++ {
		same = old[i] == out[i]
	}
	if !same {
		w.expKeys.Set(out)
		w.expChange = true
	}
}

// Virtual forces the virtual dropdown on or off (default: more than 100
// visible rows).
func (w *TreeSelectW) Virtual(on bool) *TreeSelectW {
	w.virtual = -1
	if on {
		w.virtual = 1
	}
	return w
}

// ListHeight sets the maximum dropdown height with or without virtual
// scrolling (Ant listHeight, 256).
func (w *TreeSelectW) ListHeight(px float32) *TreeSelectW { w.listH = px; return w }

// Checked returns the selected values; in Checkable mode they follow the
// checked strategy (the values shown as tags).
func (w *TreeSelectW) Checked() []string {
	w.z.run()
	if w.checkable {
		return append([]string(nil), w.chipVals...)
	}
	if w.multiple() {
		return append([]string(nil), w.vals.Get(w.c)...)
	}
	if w.val.Get(w.c) == "" {
		return nil
	}
	return []string{w.val.Get(w.c)}
}

// treeSelectDefaults applies ConfigProvider.Defaults("TreeSelect", ...):
// size, status, allowClear, showSearch, placeholder, treeDefaultExpandAll,
// maxTagCount, virtual, listHeight, showCheckedStrategy, strategyValue.
func (w *TreeSelectW) treeSelectDefaults() {
	c, b := w.c, w.box
	shad2aTreeSize(c, "TreeSelect", &b.size)
	if v, ok := p2bStr(c, "TreeSelect", "status"); ok && b.status == "" {
		b.status = v
	}
	if v, ok := p2bBool(c, "TreeSelect", "strategyValue"); ok {
		w.stratVal = v
	}
	if v, ok := p2bBool(c, "TreeSelect", "allowClear"); ok {
		b.allowClear = v
	}
	if v, ok := p2bBool(c, "TreeSelect", "showSearch"); ok {
		b.search = v
	}
	if v, ok := p2bStr(c, "TreeSelect", "placeholder"); ok {
		b.placeholder = v
	}
	if v, ok := p2bBool(c, "TreeSelect", "treeDefaultExpandAll"); ok {
		w.expandAll = v
	}
	if v, ok := p2bNum(c, "TreeSelect", "maxTagCount"); ok {
		b.maxCount = int(v)
	}
	if v, ok := p2bBool(c, "TreeSelect", "virtual"); ok {
		w.virtual = -1
		if v {
			w.virtual = 0 // automatic (long lists)
		}
	}
	if v, ok := p2bNum(c, "TreeSelect", "listHeight"); ok {
		w.listH = float32(v)
	}
	w.strategy = p2bStrategy(c, "TreeSelect", w.strategy)
}

// pendingLazy reports a node whose children are still to be loaded.
func (w *TreeSelectW) pendingLazy(nd *TreeSelectNode) bool {
	return w.loadData != nil && !nd.IsLeaf && len(nd.Children) == 0 && !w.st.loaded[nd.Value]
}

// expandable reports whether nd shows a switcher.
func (w *TreeSelectW) expandable(nd *TreeSelectNode) bool {
	return len(nd.Children) > 0 || w.pendingLazy(nd)
}

// isLoading reports a node whose children are being loaded.
func (w *TreeSelectW) isLoading(v string) bool { return w.st.loading[v] }

// setExpanded opens or closes nd, starting a load when needed.
func (w *TreeSelectW) setExpanded(nd *TreeSelectNode, on bool) {
	w.setExpansion(nd.Value, on)
	if on && w.pendingLazy(nd) {
		if w.st.loading == nil {
			w.st.loading = map[string]bool{}
		}
		w.st.loading[nd.Value] = true
	}
	w.c.invalid = true
}

// pollLoads runs LoadData for loading nodes until it reports done.
func (w *TreeSelectW) pollLoads() {
	st := w.st
	if w.loadData == nil || len(st.loading) == 0 {
		return
	}
	if st.loaded == nil {
		st.loaded = map[string]bool{}
	}
	for v := range st.loading {
		nd := w.find(v)
		if nd == nil || len(nd.Children) > 0 || !w.loadData(v) {
			delete(st.loading, v)
			st.loaded[v] = true
			w.c.invalid = true
			if nd != nil {
				w.inheritCheck(nd)
			}
		}
	}
	if len(st.loading) > 0 {
		w.c.WakeAt(w.c.now.Add(50 * time.Millisecond)) // keep polling
	}
}

// inheritCheck hands the check of a lazy node that was checked before its
// children loaded down to the new children (the node was never a leaf).
func (w *TreeSelectW) inheritCheck(nd *TreeSelectNode) {
	if !w.checkable || w.strictly || len(nd.Children) == 0 || !contains(w.vals.Get(w.c), nd.Value) {
		return
	}
	vals := remove(w.vals.Get(w.c), nd.Value)
	set := map[string]bool{}
	for _, v := range vals {
		set[v] = true
	}
	for _, l := range tsLeaves(nd, true, nil) {
		if !set[l] {
			vals = append(vals, l)
		}
	}
	w.vals.Set(vals)
	w.changed = true
}

// chips returns the tag labels and node values of a checkable selection
// by the checked strategy.
func (w *TreeSelectW) chips() (labels, vals []string) {
	set := w.valueSet()
	if w.strategy == ShowChild || w.strictly {
		for _, v := range w.currentValues() {
			if nd := w.find(v); nd != nil {
				labels = append(labels, nd.Label)
			} else {
				labels = append(labels, v)
			}
			vals = append(vals, v)
		}
		return
	}
	var walk func(ns []TreeSelectNode)
	walk = func(ns []TreeSelectNode) {
		for i := range ns {
			nd := &ns[i]
			s := w.checkState(nd, set)
			if s == tsOff {
				continue
			}
			if s == tsOn {
				labels = append(labels, nd.Label)
				vals = append(vals, nd.Value)
				if w.strategy == ShowParent {
					continue
				}
			}
			walk(nd.Children)
		}
	}
	walk(w.nodes)
	return
}

// removeChip unchecks the subtree of tag value v.
func (w *TreeSelectW) removeChip(v string) {
	nd := w.find(v)
	if nd == nil || w.strictly {
		w.vals.Set(remove(w.vals.Get(w.c), v))
		w.changed = true
		return
	}
	for _, l := range tsLeaves(nd, false, nil) {
		w.vals.Set(remove(w.vals.Peek(), l))
	}
	w.changed = true
}

func (w *TreeSelectW) listHeight() float32 {
	return selectListHeight(w.listH, 256)
}

// virtualOn reports whether the dropdown builds only its visible rows.
func (w *TreeSelectW) virtualOn(n int) bool {
	switch {
	case w.virtual > 0:
		return true
	case w.virtual < 0:
		return false
	}
	return n > p2bVirtualMin
}

// virtualList builds the visible window of rows into a fixed-height
// viewport (VirtualTree's approach: extent = rows × row height, rows
// placed from base offset).
func (w *TreeSelectW) virtualList(rows tsDropdownRows, set map[string]bool) {
	c, st := w.c, w.st
	rh := w.rowH()
	total := float64(rows.count) * float64(rh)
	h := min(float64(w.listHeight()), total)
	sb := fillViewport(c, "ts-vlist", []layout.Option{layout.H(float32(h))})
	sb.n.setRole(a11y.RoleTree).setName(w.box.popupName()).stateIf(w.multiple(), a11y.Multiselectable)
	w.box.listID = sb.n.id
	sb.s.extent.Y = total
	view := fillViewH(sb, float32(h))
	fillClampOff(sb, total, view)
	if (!st.listShown || st.active != st.shown || st.shownH != rh) && st.active >= 0 && st.active < rows.count {
		fillReveal(c, sb, float64(st.active)*float64(rh), float64(rh), view)
	}
	moved := c.pointerPos() != st.ptr
	first, end := fillSpan(sb.s.off.Y, view, float64(rh), rows.count, 3)
	sb.s.base.Y = float64(first) * float64(rh)
	keep := st.active
	sb.Body(func() {
		rows.visit(first, end, func(i int, row tsRow) {
			Key(c, row.nd.Value, func() { w.row(i, row, set) })
		})
	})
	if !moved {
		st.active = keep // rows scrolling under a still pointer keep the highlight
	}
	st.shown, st.listShown, st.shownH = st.active, true, rh
}
