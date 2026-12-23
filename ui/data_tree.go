package ui

import (
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/tangoui/tango/ui/a11y"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

// TreeNode is one node of a Tree. Keys must be unique in the whole tree.
type TreeNode struct {
	Key             string
	Title           string
	Children        []TreeNode
	IsLeaf          bool // never expandable (relevant with LoadData)
	Disabled        bool
	DisableCheckbox bool
	Icon            *icon.Icon // shown with ShowIcon; nil uses folder/file
}

// Tree drop positions reported by Dropped and accepted by TreeMove.
const (
	TreeDropBefore = -1
	TreeDropInside = 0
	TreeDropAfter  = 1
)

type treeDrag struct {
	key    string
	src    ID
	active bool
	over   string
	pos    int
}

type treeState struct {
	expanded   *Signal[[]string]
	selected   *Signal[[]string]
	checked    *Signal[[]string]
	loading    map[string]bool
	loaded     map[string]bool
	lastSearch string
	expandInit bool // DefaultExpandAll applied
	drag       treeDrag
	targets    map[ID]string // click target -> key (previous build)
	rows       map[string]ID // key -> row id (previous build)
	cursor     string        // keyboard focus row
	vc         treeVerCache
	view       widgetTree[TreeNode]
	nestedView nestedTreeWidget[TreeNode]
	flat       []treeFlatRow // scratch for the unversioned viewport
	spans      []treeRowSpan // scratch for consecutive unfiltered siblings
	rootEnds   []int         // end row of each expanded root's group
	spanExp    []string
	spanExpIdx map[string]bool

	checkRefreshes uint64
}

// TreeW is a hierarchical list with expand, select, check, drag and search.
type TreeW struct {
	_ [0]func()

	c          *Context
	th         *theme.Theme     // ThemeFor(CompTree)
	tk         *theme.TreeToken // &th.Components.Tree
	nodes      []TreeNode
	st         *treeState
	view       *widgetTree[TreeNode]
	legacyView bool
	expanded   *Signal[[]string]
	selected   *Signal[[]string]
	checked    *Signal[[]string]
	checkable  bool
	strict     bool
	showLine   bool
	showIcon   bool
	block      bool
	draggable  bool
	multiple   bool
	expClick   bool
	noSelect   bool // Selectable(false)
	disabled   bool
	expandAll  bool
	accordion  bool
	chkClick   bool
	chkLeaf    bool
	switcher   *icon.Icon
	filterFn   func(keyword string, n *TreeNode) bool
	allowDrag  func(key string) bool
	allowDrop  func(drag, drop string, pos int) bool
	emptyText  string
	emptySet   bool
	expSet     bool
	loadData   func(key string) bool
	search     string
	filter     bool

	full, half map[string]bool
	checkKeys  []string
	visible    map[string]bool
	parents    map[string]string
	targets    map[ID]string
	rows       map[string]ID

	selCh, checkCh, expCh bool
	dropped               bool
	dropDrag, dropOn      string
	dropPos               int
	box                   *Box
	treeIA                Interaction
	aName                 string
	height                float32 // >0: scrolling viewport height
	virtual               bool
	sb                    *ScrollBox
	built                 int  // rows built by the last Show
	reveal                bool // the keyboard moved the cursor this build
	dataVersion           widgetSliceVersion
	// Set while the cache is in use: key → node (find) and, while the
	// cache flattens the rows, the expanded keys as a set (isExpanded).
	index  map[string]*TreeNode
	expIdx map[string]bool
}

// Tree starts a tree over nodes; configure with modifiers and call Show.
//
// The tree is one Tab stop. Keyboard: Up/Down move the focused row,
// Home/End jump to the first/last row, Right expands (or enters the first
// child), Left collapses (or returns to the parent), Enter selects, Space
// checks when Checkable and selects otherwise.
func Tree(c *Context, nodes []TreeNode) *TreeW {
	id := c.newID("tree", "")
	st := state(c, id, func() treeState {
		return treeState{loading: map[string]bool{}, loaded: map[string]bool{}, checked: NewSignal[[]string](nil), expanded: NewSignal[[]string](nil), selected: NewSignal[[]string](nil)}
	})
	w := needShow(c, &TreeW{c: c, nodes: nodes, st: st, dataVersion: c.widgetSliceVersion(nodes)})
	w.useTheme()
	w.expanded = st.expanded
	w.selected = st.selected
	w.checked = st.checked
	// ConfigProvider.Defaults("Tree", ...) keys: "showLine", "showIcon",
	// "blockNode", "checkable", "multiple", "draggable", "selectable",
	// "defaultExpandAll", "accordion", "checkOnClickNode",
	// "checkOnClickLeaf", "height" (scrolling viewport, px) and "virtual"
	// (default true, false builds every visible row inside the viewport).
	w.showLine = Prop(c, "Tree", "showLine", false)
	w.showIcon = Prop(c, "Tree", "showIcon", false)
	w.block = Prop(c, "Tree", "blockNode", false)
	w.checkable = Prop(c, "Tree", "checkable", false)
	w.multiple = Prop(c, "Tree", "multiple", false)
	w.draggable = Prop(c, "Tree", "draggable", false)
	w.noSelect = !Prop(c, "Tree", "selectable", true)
	w.expandAll = Prop(c, "Tree", "defaultExpandAll", false)
	w.accordion = Prop(c, "Tree", "accordion", false)
	w.chkClick = Prop(c, "Tree", "checkOnClickNode", false)
	w.chkLeaf = Prop(c, "Tree", "checkOnClickLeaf", false)
	w.virtual = Prop(c, "Tree", "virtual", true)
	if h, ok := p2bNum(c, "Tree", "height"); ok && h > 0 {
		w.height = float32(h)
	}
	return w
}

// TreeOf builds a tree over keyed nodes. The view supplies the child
// branches. A nil expansion collection keeps expansion local to the tree.
func TreeOf(c *Context, tree TreeView[string, TreeNode], expanded *Collection[string, struct{}]) *TreeW {
	w := Tree(c, nil)
	w.st.view.use(tree, expanded)
	w.view = &w.st.view
	return w
}

// Height turns the tree into a scrolling viewport of px. By default it
// builds only the rows in view (Ant height / virtual) and expands or
// collapses without a height animation. Set virtual: false in
// ConfigProvider.Defaults("Tree", ...) to build every expanded branch
// inside the scroll area. The virtual tree walks and flattens the nodes
// when the data changes, at O(n). Use TreeOf for large data.
// VirtualTree also supports custom row renderers and Range.
func (w *TreeW) Height(px float32) *TreeW { w.height = max(0, px); return w }

// Built returns how many rows the last Show built. With virtual scrolling
// it counts the viewport rows and overscan.
func (w *TreeW) Built() int {
	w.observeInput()
	return w.built
}

func (w *TreeW) observeInput() {
	if w.box != nil && w.height > 0 && w.virtual {
		w.c.observeSubtreeInput(w.box.n, false)
	}
}

// A11yLabel sets the tree's accessible name (inside a FormItem the item
// label is used).
func (w *TreeW) A11yLabel(s string) *TreeW { w.aName = s; return w }

// Expanded binds the expanded keys to the app.
func (w *TreeW) Expanded(keys *Signal[[]string]) *TreeW { w.expanded = keys; return w }

// Selected binds the selected keys to the app.
func (w *TreeW) Selected(keys *Signal[[]string]) *TreeW { w.selected = keys; return w }

// Checkable shows checkboxes bound to checked keys.
func (w *TreeW) Checkable(checked *Signal[[]string]) *TreeW {
	w.checkable = true
	if checked != nil {
		w.checked = checked
	}
	return w
}

// CheckStrictly disables parent/child check cascading.
func (w *TreeW) CheckStrictly() *TreeW { w.strict = true; return w }

// ShowLine draws connecting lines (Ant).
func (w *TreeW) ShowLine() *TreeW { w.showLine = true; return w }

// ShowIcon draws node icons before titles.
func (w *TreeW) ShowIcon() *TreeW { w.showIcon = true; return w }

// BlockNode stretches titles to the full row width.
func (w *TreeW) BlockNode() *TreeW { w.block = true; return w }

// Draggable enables drag-to-reorder; read the result with Dropped.
func (w *TreeW) Draggable() *TreeW { w.draggable = true; return w }

// Multiple allows selecting several nodes.
func (w *TreeW) Multiple() *TreeW { w.multiple = true; return w }

// Selectable turns selection on or off (antd selectable, default true).
// An unselectable tree still expands, checks and drags.
func (w *TreeW) Selectable(on bool) *TreeW { w.noSelect = !on; return w }

// Disabled disables the whole tree (antd disabled): no selection,
// expansion, checking, dragging or keyboard focus.
func (w *TreeW) Disabled(on bool) *TreeW { w.disabled = on; return w }

// DefaultExpandAll expands every parent node the first time the tree is
// shown (antd defaultExpandAll, Element default-expand-all).
func (w *TreeW) DefaultExpandAll() *TreeW { w.expandAll = true; return w }

// Accordion keeps one node expanded per level: expanding a node collapses
// its expanded siblings (Element accordion).
func (w *TreeW) Accordion() *TreeW { w.accordion = true; return w }

// CheckOnClick toggles the checkbox when a checkable node's title is
// clicked (Element check-on-click-node).
func (w *TreeW) CheckOnClick(on bool) *TreeW { w.chkClick = on; return w }

// CheckOnClickLeaf toggles the checkbox when a checkable leaf's title is
// clicked (Element check-on-click-leaf, on by default there; antd
// selects instead, so it is off by default here: turn it on per tree or
// with Defaults("Tree", Props{"checkOnClickLeaf": true})).
func (w *TreeW) CheckOnClickLeaf(on bool) *TreeW { w.chkLeaf = on; return w }

// SwitcherIcon replaces the expand switcher (antd switcherIcon, Element
// icon). Draw it pointing down: it turns -90° while collapsed.
func (w *TreeW) SwitcherIcon(ic *icon.Icon) *TreeW { w.switcher = ic; return w }

// FilterMethod replaces the title-contains match used by Search and Filter
// (antd filterTreeNode, Element filter-node-method).
func (w *TreeW) FilterMethod(fn func(keyword string, n *TreeNode) bool) *TreeW {
	w.filterFn = fn
	return w
}

// AllowDrag decides which nodes can be dragged (antd draggable.nodeDraggable,
// Element allow-drag).
func (w *TreeW) AllowDrag(fn func(key string) bool) *TreeW { w.allowDrag = fn; return w }

// AllowDrop decides where a dragged node may land (antd allowDrop, Element
// allow-drop); pos is TreeDropBefore / Inside / After.
func (w *TreeW) AllowDrop(fn func(drag, drop string, pos int) bool) *TreeW {
	w.allowDrop = fn
	return w
}

// EmptyText shows s when the tree has no rows to show (Element
// empty-text; antd shows nothing). The Element theme shows Locale.NoData
// by default (TreeToken.ShowEmptyText).
func (w *TreeW) EmptyText(s string) *TreeW { w.emptyText, w.emptySet = s, true; return w }

// ExpandOnClick toggles expansion when the title is clicked (Element's
// expand-on-click-node, on by default with the Element theme).
func (w *TreeW) ExpandOnClick(on bool) *TreeW { w.expClick, w.expSet = on, true; return w }

// LoadData enables lazy loading: expanding a non-leaf node without children
// calls fn(key) every frame until it returns false (still loading = true);
// a spinner replaces the switcher meanwhile.
func (w *TreeW) LoadData(fn func(key string) bool) *TreeW { w.loadData = fn; return w }

// Search highlights titles containing keyword and, when the keyword
// changes, expands the parents of every match.
func (w *TreeW) Search(keyword string) *TreeW { w.search = keyword; return w }

// Filter hides nodes that neither match the search keyword nor contain a
// match (Element's filter-node-method).
func (w *TreeW) Filter() *TreeW { w.filter = true; return w }

// SelectChanged / CheckChanged / ExpandChanged report changes in the last Show.
func (w *TreeW) SelectChanged() bool { w.observeInput(); return w.selCh }
func (w *TreeW) CheckChanged() bool  { w.observeInput(); return w.checkCh }
func (w *TreeW) ExpandChanged() bool { w.observeInput(); return w.expCh }

// Dropped reports a completed drag in the last Show: the dragged key, the
// key it was dropped on and the position (TreeDropBefore/Inside/After).
func (w *TreeW) Dropped() (drag, drop string, pos int, ok bool) {
	w.observeInput()
	return w.dropDrag, w.dropOn, w.dropPos, w.dropped
}

// HalfChecked returns the keys drawn half-checked after the last Show.
func (w *TreeW) HalfChecked() []string {
	w.observeInput()
	var out []string
	treeWalk(w.nodes, func(n *TreeNode, _ []string) {
		if w.half[n.Key] {
			out = append(out, n.Key)
		}
	})
	return out
}

// Layout applies layout options to the tree (after Show).
func (w *TreeW) Layout(o ...layout.Option) *TreeW {
	if w.box != nil {
		w.box.Style(o...)
	}
	return w
}

// ---------------------------------------------------------------------------
// Pure helpers (tested directly).

// treeWalk visits nodes depth-first with the keys of their ancestors.
func treeWalk(nodes []TreeNode, fn func(n *TreeNode, path []string)) {
	var rec func(ns []TreeNode, path []string)
	rec = func(ns []TreeNode, path []string) {
		for i := range ns {
			fn(&ns[i], path)
			if len(ns[i].Children) > 0 {
				rec(ns[i].Children, append(path[:len(path):len(path)], ns[i].Key))
			}
		}
	}
	rec(nodes, nil)
}

func treeCheckable(n *TreeNode) bool { return !n.Disabled && !n.DisableCheckbox }

// treeConduct resolves checked keys with parent/child cascading: checked
// parents check their whole subtree, a parent is checked when all its
// checkable children are, and half-checked when only some descendants are.
func treeConduct(nodes []TreeNode, keys []string) (full, half map[string]bool) {
	in := map[string]bool{}
	for _, k := range keys {
		in[k] = true
	}
	full, half = map[string]bool{}, map[string]bool{}
	var down func(ns []TreeNode, forced bool)
	down = func(ns []TreeNode, forced bool) {
		for i := range ns {
			n := &ns[i]
			on := (forced && treeCheckable(n)) || in[n.Key]
			if on {
				full[n.Key] = true
			}
			down(n.Children, on)
		}
	}
	down(nodes, false)
	var up func(n *TreeNode)
	up = func(n *TreeNode) {
		all, some, cnt := true, false, 0
		for i := range n.Children {
			ch := &n.Children[i]
			up(ch)
			if !treeCheckable(ch) {
				continue
			}
			cnt++
			if full[ch.Key] {
				some = true
			} else {
				all = false
				if half[ch.Key] {
					some = true
				}
			}
		}
		if cnt == 0 {
			return
		}
		if all && treeCheckable(n) {
			full[n.Key] = true
		} else {
			delete(full, n.Key)
			if some {
				half[n.Key] = true
			}
		}
	}
	for i := range nodes {
		up(&nodes[i])
	}
	return full, half
}

// treeToggleCheck returns the new checked keys after toggling key.
func treeToggleCheck(nodes []TreeNode, checked []string, key string, on, strict bool) []string {
	if strict {
		if on {
			if !contains(checked, key) {
				return append(checked, key)
			}
			return checked
		}
		return remove(checked, key)
	}
	full, _ := treeConduct(nodes, checked)
	if on {
		full[key] = true
	} else {
		delete(full, key)
		treeWalk(nodes, func(n *TreeNode, path []string) {
			if n.Key == key {
				for _, p := range path {
					delete(full, p)
				}
			}
			for _, p := range path {
				if p == key {
					delete(full, n.Key)
				}
			}
		})
	}
	var keys []string
	treeWalk(nodes, func(n *TreeNode, _ []string) {
		if full[n.Key] {
			keys = append(keys, n.Key)
		}
	})
	full, _ = treeConduct(nodes, keys)
	keys = keys[:0]
	treeWalk(nodes, func(n *TreeNode, _ []string) {
		if full[n.Key] {
			keys = append(keys, n.Key)
		}
	})
	return keys
}

// treeSearchParents returns the ancestors of every node whose title
// contains keyword, in tree order.
func treeSearchParents(nodes []TreeNode, keyword string) []string {
	if keyword == "" {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	treeWalk(nodes, func(n *TreeNode, path []string) {
		if strings.Contains(n.Title, keyword) {
			for _, p := range path {
				if !seen[p] {
					seen[p] = true
					out = append(out, p)
				}
			}
		}
	})
	return out
}

// TreeMove returns a copy of nodes with the node drag moved before, inside
// (as first child) or after the node drop. Moving a node into its own
// subtree is ignored.
func TreeMove(nodes []TreeNode, drag, drop string, pos int) []TreeNode {
	if drag == drop {
		return nodes
	}
	inside := false
	treeWalk(nodes, func(n *TreeNode, path []string) {
		if n.Key == drop {
			for _, p := range path {
				if p == drag {
					inside = true
				}
			}
		}
	})
	if inside {
		return nodes
	}
	var moved *TreeNode
	var cut func(ns []TreeNode) []TreeNode
	cut = func(ns []TreeNode) []TreeNode {
		out := make([]TreeNode, 0, len(ns))
		for _, n := range ns {
			if n.Key == drag {
				m := n
				moved = &m
				continue
			}
			n.Children = cut(n.Children)
			out = append(out, n)
		}
		return out
	}
	rest := cut(nodes)
	if moved == nil {
		return nodes
	}
	done := false
	var put func(ns []TreeNode) []TreeNode
	put = func(ns []TreeNode) []TreeNode {
		out := make([]TreeNode, 0, len(ns)+1)
		for _, n := range ns {
			if !done && n.Key == drop {
				done = true
				switch pos {
				case TreeDropBefore:
					out = append(out, *moved, n)
				case TreeDropAfter:
					out = append(out, n, *moved)
				default:
					n.Children = append([]TreeNode{*moved}, n.Children...)
					out = append(out, n)
				}
				continue
			}
			n.Children = put(n.Children)
			out = append(out, n)
		}
		return out
	}
	res := put(rest)
	if !done {
		return nodes
	}
	return res
}

// ---------------------------------------------------------------------------
// Build

// useTheme captures the Tree theme and token of the build scope.
func (w *TreeW) useTheme() {
	w.th = w.c.ThemeFor(theme.CompTree)
	w.tk = &w.th.Components.Tree
}

// look returns the captured theme and token (captured now when the TreeW
// was made without Tree, as a painter).
func (w *TreeW) look() (*theme.Theme, *theme.TreeToken) {
	if w.th == nil {
		w.useTheme()
	}
	return w.th, w.tk
}

func (w *TreeW) el() bool {
	th, _ := w.look()
	return th.Flavor == theme.Element
}

func (w *TreeW) shad() bool {
	th, _ := w.look()
	return th.Flavor == theme.StyleShadcn
}

// metrics are the row height, the gap under a row, the indent per level
// and the switcher column width.
func (w *TreeW) metrics() (rowH, gap, indent, sw float32) {
	_, tk := w.look()
	return tk.TitleHeight, tk.NodeGap, tk.IndentSize, tk.SwitcherSize
}

func (w *TreeW) isExpanded(k string) bool {
	if w.view != nil {
		return w.view.open(w.c, k)
	}
	if w.expIdx != nil {
		return w.expIdx[k] // rowsNow: the same keys as a set
	}
	return contains(w.expanded.Get(w.c), k)
}

func (w *TreeW) setExpanded(k string, on bool) {
	if on == w.isExpanded(k) {
		return
	}
	if w.view != nil {
		w.view.setOpen(w.c, k, on, w.accordion)
		if w.legacyView {
			entries := w.view.expanded.Peek()
			keys := make([]string, len(entries))
			for i, entry := range entries {
				keys[i] = entry.Key
			}
			w.expanded.Set(keys)
		}
		w.expCh = true
		return
	}
	w.expIdx = nil
	if on {
		if w.accordion {
			// Collapse the expanded siblings of k.
			p := w.parentKeys()[k]
			sibs := w.nodes
			if p != "" {
				if pn := w.find(p); pn != nil {
					sibs = pn.Children
				}
			}
			for i := range sibs {
				if sibs[i].Key != k {
					w.expanded.Set(remove(w.expanded.Peek(), sibs[i].Key))
				}
			}
		}
		w.expanded.Set(append(slices.Clone(w.expanded.Peek()), k))
	} else {
		w.expanded.Set(remove(w.expanded.Peek(), k))
	}
	w.expCh = true
	w.c.touch()
}

func (w *TreeW) hasChildren(n *TreeNode) bool {
	if w.view != nil {
		return w.view.children(w.c, n.Key) > 0
	}
	return len(n.Children) > 0
}

func (w *TreeW) expandable(n *TreeNode) bool {
	if w.hasChildren(n) {
		return true
	}
	return w.loadData != nil && !n.IsLeaf && !w.st.loaded[n.Key]
}

func (w *TreeW) matches(n *TreeNode) bool {
	if w.search == "" {
		return false
	}
	if w.filterFn != nil {
		return w.filterFn(w.search, n)
	}
	return strings.Contains(n.Title, w.search)
}

// searchParents returns the ancestors of every match, in tree order.
func (w *TreeW) searchParents() []string {
	if w.filterFn == nil {
		return treeSearchParents(w.nodes, w.search)
	}
	seen := map[string]bool{}
	var out []string
	treeWalk(w.nodes, func(n *TreeNode, path []string) {
		if w.matches(n) {
			for _, p := range path {
				if !seen[p] {
					seen[p] = true
					out = append(out, p)
				}
			}
		}
	})
	return out
}

// Show builds the tree.
func (w *TreeW) Show() *TreeW {
	c := w.c
	c.didShow(w)
	build := func() {
		if w.disabled {
			Disabled(c, true, func() { w.show() })
			return
		}
		w.show()
	}
	if w.height > 0 && w.virtual {
		c.mountClosure(c.cur, c.newID("viewport-tree-scope", ""), build)
	} else {
		build()
	}
	return w
}

func (w *TreeW) show() *TreeW {
	c := w.c
	w.built, w.selCh, w.checkCh, w.expCh, w.dropped, w.reveal = 0, false, false, false, false, false
	if w.legacyView {
		w.view, w.legacyView = nil, false
	}
	st := w.st
	if w.view == nil && len(w.nodes) != 0 && w.height > 0 && w.virtual &&
		!w.draggable && !w.checkable && w.loadData == nil && w.search == "" && !w.filter && !w.expandAll {
		w.view = st.nestedView.sync(c, w.nodes, w.dataVersion, treeNodeView, w.expanded.Get(c))
		w.legacyView = true
	}
	if w.view != nil && (w.checkable && !w.strict || w.draggable || w.search != "") {
		w.nodes = treeSnapshot(c, w.view.tree, treeNodeWithChildren)
	}
	if !w.expSet {
		w.expClick = w.el()
	}
	// Search: auto-expand the parents of matches when the keyword changes.
	if w.search != st.lastSearch {
		st.lastSearch = w.search
		if w.search != "" {
			if w.view != nil {
				setTreeExpansion(w.view.expanded, w.searchParents())
			} else {
				w.expanded.Set(w.searchParents())
			}
			w.expCh = true
		}
	}
	var vc *treeVerCache
	if w.cached() {
		vc = w.syncData()
		w.parents, w.index = vc.parents, vc.index
	} else {
		w.parents = nil
		if w.height <= 0 || !w.virtual || w.draggable || w.loadData != nil || w.filterFn != nil {
			w.parentKeys()
		}
	}
	if vc != nil {
		if w.filter && w.search != "" {
			w.visible = w.cachedVisible(vc)
		}
	} else if w.filter && w.search != "" {
		w.visible = map[string]bool{}
		treeWalk(w.nodes, func(n *TreeNode, path []string) {
			if w.matches(n) {
				w.visible[n.Key] = true
				for _, p := range path {
					w.visible[p] = true
				}
			}
		})
	}
	// Lazy loading bookkeeping: expanded nodes without children load.
	if w.loadData != nil {
		for _, k := range w.expandedKeys() {
			if n := w.find(k); n != nil && !w.hasChildren(n) && !n.IsLeaf && !st.loaded[k] {
				st.loading[k] = true
			}
		}
	}
	for k := range st.loading {
		n := w.find(k)
		if n == nil || w.hasChildren(n) || w.loadData == nil || !w.loadData(k) {
			delete(st.loading, k)
			st.loaded[k] = true
		}
	}
	if len(st.loading) != 0 {
		c.animating = true
	}
	w.dragBegin()
	if w.checkable {
		// A retained viewport rebuilds on scroll without recreating TreeW.
		// The caller supplies fresh nodes on its own rebuild. Live view
		// snapshots and lazy loaders may also change within this scope.
		if w.full == nil || w.view != nil || w.loadData != nil || !slices.Equal(w.checkKeys, w.checked.Get(c)) {
			w.refreshChecks()
		}
	}
	// Dragging already consumed the previous build's row locations.
	w.targets, w.rows = st.targets, st.rows
	if w.rows == nil {
		w.targets, w.rows = make(map[ID]string), make(map[string]ID)
	} else {
		clear(w.targets)
		clear(w.rows)
	}
	w.box = c.box("tree", layout.Column, nil)
	ia := c.interact(w.box.n, true, input.CursorDefault)
	w.box.n.ownKeys = true
	w.box.n.setRole(a11y.RoleTree).setState(a11y.Vertical).stateIf(w.multiple, a11y.Multiselectable).fill(w)
	if w.aName != "" {
		w.box.n.setName(w.aName)
	}
	w.treeIA = ia
	if keys := c.KeysFor(w.box.n.id); len(keys) > 0 {
		if w.view != nil && w.visible == nil {
			w.handleViewKeys(keys)
		} else {
			w.handleKeys(keys)
		}
	}
	if !st.expandInit {
		st.expandInit = true
		if w.expandAll {
			if w.view != nil {
				w.view.expandAll(c)
			} else {
				treeWalk(w.nodes, func(n *TreeNode, _ []string) {
					if len(n.Children) > 0 && !contains(w.expanded.Peek(), n.Key) {
						w.expanded.Set(append(slices.Clone(w.expanded.Peek()), n.Key))
					}
				})
			}
			// rc-tree: defaultExpandAll is the initial state, not an
			// onExpand: ExpandChanged stays false.
		}
	}
	_, tk := w.look()
	empty := w.emptyText
	if !w.emptySet && tk.ShowEmptyText {
		empty = c.Locale().NoData
	}
	switch {
	case empty != "" && w.noRows():
		// Element el-tree__empty-block: the text centered in 60px.
		w.box.inline(func() {
			Row(c, func() { Text(c, empty).Color(tk.EmptyTextColor) }, layout.MinH(60), layout.Center())
		})
	case w.view != nil && w.visible == nil:
		w.showView()
	case w.height > 0:
		w.box.n.ln.ScrollY = true
		w.box.n.ln.Height = w.height
		if w.virtual {
			w.virtualBody()
		} else {
			w.sb = c.finishScroll(w.box, func() { w.level(w.nodes, 0, nil) })
			if w.reveal {
				c.ScrollIntoView(w.box.n.id, w.rows[st.cursor])
			}
		}
	default:
		c.inlineBody(w.box.n, func() { w.level(w.nodes, 0, nil) })
	}
	st.targets, st.rows = w.targets, w.rows
	return w
}

// noRows reports whether the tree shows no row (visibleRows is empty).
func (w *TreeW) noRows() bool {
	if w.view != nil && w.visible == nil {
		return w.view.flat.Len(w.c) == 0
	}
	if w.cached() {
		return len(w.rowsNow()) == 0 // the same rows, flattened
	}
	if w.visible == nil {
		return len(w.nodes) == 0
	}
	for i := range w.nodes {
		if w.visible[w.nodes[i].Key] {
			return false
		}
	}
	return true
}

func (w *TreeW) parentKeys() map[string]string {
	if w.parents == nil {
		w.parents = map[string]string{}
		treeWalk(w.nodes, func(n *TreeNode, path []string) {
			if len(path) > 0 {
				w.parents[n.Key] = path[len(path)-1]
			}
		})
	}
	return w.parents
}

// semantics points the tree at its keyboard row (the focus stays on the
// tree box; screen readers follow ActiveDescendant).
func (w *TreeW) semantics(s *a11y.Node) {
	key := w.st.cursor
	if _, ok := w.rows[key]; !ok {
		key = ""
		if len(w.selected.Get(w.c)) > 0 {
			key = (w.selected.Get(w.c))[0]
		}
	}
	if id, ok := w.rows[key]; ok {
		s.ActiveDescendant = a11y.NodeID(id)
	}
}

// visibleRows lists the rows currently shown (expanded and not filtered
// out), in display order.
func (w *TreeW) visibleRows() []*TreeNode {
	var out []*TreeNode
	if w.cached() {
		// The cached flattened rows hold the same nodes in the same order.
		rows := w.rowsNow()
		out = make([]*TreeNode, len(rows))
		for i, r := range rows {
			out[i] = r.nd
		}
		return out
	}
	var rec func(ns []TreeNode)
	rec = func(ns []TreeNode) {
		for i := range ns {
			n := &ns[i]
			if w.visible != nil && !w.visible[n.Key] {
				continue
			}
			out = append(out, n)
			if len(n.Children) > 0 && w.isExpanded(n.Key) {
				rec(n.Children)
			}
		}
	}
	rec(w.nodes)
	return out
}

func treeIndex(rows []*TreeNode, key string) int {
	for i, n := range rows {
		if n.Key == key {
			return i
		}
	}
	return -1
}

// treeArrow maps the horizontal arrow keys to their LTR meaning: Right
// expands / enters the children and Left collapses / goes to the parent in
// LTR, the other way round in RTL (the keys follow the reading
// direction). Other keys are returned unchanged.
func treeArrow(c *Context, k input.Key) input.Key {
	switch prev, next := c.inlineKey(k); {
	case next:
		return input.KeyRight
	case prev:
		return input.KeyLeft
	}
	return k
}

// handleKeys applies keyboard navigation to the focused tree.
func (w *TreeW) handleKeys(keys []input.KeyEvent) {
	c, st := w.c, w.st
	rows := w.visibleRows()
	if len(rows) == 0 {
		return
	}
	idx := treeIndex(rows, st.cursor)
	for _, k := range keys {
		if !k.Down {
			continue
		}
		if idx < 0 {
			// First key: land on the selected row (or the first one).
			idx = 0
			for i, n := range rows {
				if contains(w.selected.Get(w.c), n.Key) {
					idx = i
					break
				}
			}
			if k.Key == input.KeyUp || k.Key == input.KeyDown {
				continue
			}
		}
		nd := rows[idx]
		switch treeArrow(c, k.Key) {
		case input.KeyDown:
			idx = min(idx+1, len(rows)-1)
		case input.KeyUp:
			idx = max(idx-1, 0)
		case input.KeyHome:
			idx = 0
		case input.KeyEnd:
			idx = len(rows) - 1
		case input.KeyRight:
			switch {
			case w.expandable(nd) && !w.isExpanded(nd.Key):
				w.toggleExpand(nd, true)
			case w.isExpanded(nd.Key) && len(nd.Children) > 0:
				rows = w.visibleRows()
				idx = min(treeIndex(rows, nd.Key)+1, len(rows)-1)
			}
		case input.KeyLeft:
			if w.isExpanded(nd.Key) && (len(nd.Children) > 0 || w.st.loading[nd.Key]) {
				w.toggleExpand(nd, false)
			} else if p, ok := w.parentKeys()[nd.Key]; ok {
				if i := treeIndex(rows, p); i >= 0 {
					idx = i
				}
			}
		case input.KeyEnter:
			w.selectNode(nd)
		case input.KeySpace:
			if w.checkable {
				if !nd.Disabled && !nd.DisableCheckbox {
					on := !w.full[nd.Key]
					w.checked.Set(treeToggleCheck(w.nodes, w.checked.Get(w.c), nd.Key, on, w.strict))
					w.checkCh = true
					w.refreshChecks()
				}
			} else {
				w.selectNode(nd)
			}
		default:
			continue
		}
		rows = w.visibleRows()
		idx = min(idx, len(rows)-1)
	}
	if idx >= 0 && rows[idx].Key != st.cursor {
		st.cursor = rows[idx].Key
		w.reveal = true
		c.touch()
	}
}

// refreshChecks recomputes the drawn check states from *w.checked.
func (w *TreeW) refreshChecks() {
	w.st.checkRefreshes++
	w.checkKeys = append(w.checkKeys[:0], w.checked.Get(w.c)...)
	if w.cached() {
		w.full, w.half = w.cachedChecks(w.syncData())
		return
	}
	if w.strict {
		w.full, w.half = map[string]bool{}, map[string]bool{}
		for _, k := range w.checked.Get(w.c) {
			w.full[k] = true
		}
		return
	}
	w.full, w.half = treeConduct(w.nodes, w.checked.Get(w.c))
}

// selectNode applies a click/Enter on a row title.
func (w *TreeW) selectNode(nd *TreeNode) {
	if nd.Disabled || w.noSelect {
		return
	}
	key := nd.Key
	selected := contains(w.selected.Get(w.c), key)
	if w.multiple {
		if selected {
			w.selected.Set(remove(w.selected.Get(w.c), key))
		} else {
			w.selected.Set(append(slices.Clone(w.selected.Get(w.c)), key))
		}
	} else if selected && !w.el() {
		w.selected.Set((w.selected.Get(w.c))[:0])
	} else {
		w.selected.Set(append(slices.Clone((w.selected.Get(w.c))[:0]), key))
	}
	w.selCh = true
	w.c.touch()
}

func (w *TreeW) find(key string) *TreeNode {
	if w.view != nil && w.nodes == nil {
		if n, ok := w.view.get(w.c, key); ok {
			n.Key, n.Children = key, nil
			return &n
		}
		return nil
	}
	if w.index != nil {
		return w.index[key]
	}
	var out *TreeNode
	treeWalk(w.nodes, func(n *TreeNode, _ []string) {
		if n.Key == key {
			out = n
		}
	})
	return out
}

func (w *TreeW) level(nodes []TreeNode, depth int, lasts []bool) {
	shown := nodes
	if w.visible != nil {
		shown = nil
		for _, n := range nodes {
			if w.visible[n.Key] {
				shown = append(shown, n)
			}
		}
	}
	for i := range shown {
		n := &shown[i]
		l := append(lasts[:len(lasts):len(lasts)], i == len(shown)-1)
		pos := i + 1
		Key(w.c, n.Key, func() {
			w.built++
			w.row(n, depth, l, pos, len(shown))
			if len(n.Children) > 0 {
				collMotion(w.c, "tree-motion", w.isExpanded(n.Key), func() {
					w.level(n.Children, depth+1, l)
				})
			}
		})
	}
}

func (w *TreeW) row(nd *TreeNode, depth int, lasts []bool, pos, size int) {
	c, th, tk := w.c, w.th, w.tk
	el := w.el()
	rowH, gap, indent, sw := w.metrics()
	key := nd.Key
	disabled := nd.Disabled || w.disabled || w.box.n.disabled
	expandable := w.expandable(nd)
	open := w.isExpanded(key)
	loading := w.st.loading[key]
	selected := contains(w.selected.Get(w.c), key)

	rowLabel := ""
	if el {
		rowLabel = nd.Title
	}
	rb := collNamedBox(c, "tree-row", rowLabel, layout.Row, layout.Padding(geom.Insets{Bottom: gap}), layout.H(rowH+gap), layout.Middle())
	if disabled {
		rb.n.disabled = true
	}
	w.rows[key] = rb.n.id
	// Semantics: a tree item (the tree box keeps focus and handles the
	// keys); switcher, checkbox and title are parts of it.
	rb.n.setRole(a11y.RoleTreeItem).setName(nd.Title).stateIf(!w.noSelect, a11y.Selectable).stateIf(selected, a11y.Selected)
	rb.n.stateIf(expandable, a11y.Expandable).stateIf(expandable && open, a11y.Expanded).stateIf(loading, a11y.Busy)
	if w.checkable {
		rb.n.setState(a11y.Checkable).stateIf(w.full[key], a11y.Checked).stateIf(w.half[key] && !w.full[key], a11y.Mixed)
	}
	rb.n.aKbd = true
	if c.a11yOn {
		lv := depth + 1
		rb.n.fill(semFunc(func(s *a11y.Node) {
			s.Level, s.PosInSet, s.SetSize = lv, pos, size
			if !disabled {
				s.Actions |= a11y.Press
			}
		}))
	}
	// Press selects; Expand / Collapse are clicks on the switcher (aTarget).
	a11yPress := false
	if act, _, ok := c.A11yAction(rb.n.id); ok && act == a11y.Press {
		a11yPress = true
	}
	var rowIA Interaction
	if el {
		rowIA = c.interact(rb.n, false, input.CursorPointer)
		if disabled {
			rb.n.cursor = input.CursorNotAllowed
		}
		w.targets[rb.n.id] = key
	}
	var title *node
	var titleIA Interaction
	var sIA Interaction
	c.inlineBody(rb.n, func() {
		if depth > 0 {
			ind := c.add("tree-indent", "")
			ind.ln.Width, ind.ln.Height = float32(depth)*indent, 1
			ind.ln.Shrink = 0
		}
		// Switcher.
		sn := c.add("tree-switcher", "switch:"+key)
		sn.ln.Width, sn.ln.Height, sn.ln.Shrink = sw, rowH, 0
		if expandable && !loading {
			sIA = c.interact(sn, false, input.CursorPointer)
			rb.n.aTarget = sn.id
		}
		sn.aHidden = true
		t := c.Anim(sn.id, "rot", b2f(open), th.DurationMid)
		sn.registerScrollPainterIf("TreeW.row.func2.1", !loading, func(l *paint.List, r geom.Rect) { w.paintSwitcher(l, r, expandable, loading, t) })
		// Checkbox.
		if w.checkable {
			on := w.full[key]
			cb := checkbox(c, "", on).Indeterminate(w.half[key] && !on).Disabled(disabled || nd.DisableCheckbox)
			cb.n.ln.Margin = geom.Insets{Right: 8}
			cb.n.aHidden = true // the tree item is Checkable
			if !el {
				cb.n.ln.Margin.Left = 0
			}
			if cb.Changed() {
				w.checked.Set(treeToggleCheck(w.nodes, w.checked.Get(w.c), key, cb.checked, w.strict))
				w.checkCh = true
			}
		}
		// Title.
		title = c.add("tree-title", nd.Title)
		title.aHidden = true // named by the tree item
		title.ln.Height = rowH
		if w.block || el {
			title.ln.Grow = 1
			title.ln.MinW = 0
		}
		st := c.style(th.FontSize, text.Regular)
		st.LineHeight = rowH
		hasIcon := w.showIcon
		title.ln.Measure = func(_, _ float32) geom.Size {
			wd := text.Width(nd.Title, st) + 8
			if hasIcon {
				wd += 20
			}
			return geom.Size{W: wd, H: rowH}
		}
		if !el {
			titleIA = c.interact(title, false, input.CursorPointer)
			if disabled {
				title.cursor = input.CursorNotAllowed
			}
			w.targets[title.id] = key
			if rb.n.aTarget == 0 {
				rb.n.aTarget = title.id
			}
		}
		if selected && !disabled {
			st.Weight = themeWeight(tk.NodeSelectedFontWeight)
		}
		title.registerScrollPainter("TreeW.row.func2.3", func(l *paint.List, r geom.Rect) {
			hov := titleIA.Hovered() || (w.treeIA.FocusVisible() && w.st.cursor == key)
			hovA := c.Anim(title.id, "hover", b2f(hov && !disabled), th.DurationFast)
			if !el {
				rad := geom.Rad(tk.NodeBorderRadius)
				if selected && !disabled {
					l.Fill(r, rad, tk.NodeSelectedBg)
				} else if hovA > 0 {
					l.Fill(r, rad, theme.Fade(tk.NodeHoverBg, float64(hovA)))
				}
			}
			x := r.X + 4
			col := tk.TitleColor
			if selected {
				col = tk.NodeSelectedColor
			}
			if disabled {
				col = th.TextDisabled
			}
			if hasIcon {
				w.paintNodeIcon(l, nd, treeMirror(geom.Rect{X: x, Y: r.Y + (r.H-16)/2, W: 16, H: 16}, r, c.IsRTL()), open, col)
				x += 20
			}
			w.paintTitle(l, nd.Title, st, x, r, col)
		})
	})
	// Interactions.
	clickIA := titleIA
	if el {
		clickIA = rowIA
	}
	if a11yPress {
		// The click went to the switcher (aTarget): select instead.
		sIA.Clicked, clickIA.Clicked = false, true
	}
	if sIA.Clicked && !w.dragSuppress() {
		w.toggleExpand(nd, !open)
		open = !open
	}
	if clickIA.Clicked && !disabled && !w.dragSuppress() {
		w.selectNode(nd)
		w.st.cursor = key
		c.SetFocus(w.box.n.id)
		if w.expClick && expandable {
			w.toggleExpand(nd, !open)
		}
		if (w.chkClick || (w.chkLeaf && !expandable)) && w.checkable && !nd.DisableCheckbox {
			w.checked.Set(treeToggleCheck(w.nodes, w.checked.Get(w.c), key, !w.full[key], w.strict))
			w.checkCh = true
			w.refreshChecks()
		}
	}
	if el || w.showLine {
		rb.Paint(func(l *paint.List, r geom.Rect) {
			if el {
				rowHov := c.Anim(rb.n.id, "hover", b2f((rowIA.Hovered() || (w.treeIA.FocusVisible() && w.st.cursor == key)) && !disabled), th.DurationFast)
				if selected {
					l.Fill(r, geom.Rad(tk.NodeBorderRadius), tk.NodeSelectedBg)
				} else if rowHov > 0 {
					l.Fill(r, geom.Rad(tk.NodeBorderRadius), theme.Fade(tk.NodeHoverBg, float64(rowHov)))
				}
			}
			if w.showLine {
				w.paintLines(l, r, nd, depth, lasts, open)
			}
		})
	}
	if w.draggable {
		rb.PaintOver(func(l *paint.List, r geom.Rect) { w.paintDrop(l, r, key, title, indent) })
	}
}

func (w *TreeW) toggleExpand(nd *TreeNode, on bool) {
	w.setExpanded(nd.Key, on)
	if on && !w.hasChildren(nd) && w.loadData != nil && !nd.IsLeaf && !w.st.loaded[nd.Key] {
		w.st.loading[nd.Key] = true
		w.c.touch()
	}
}

func (w *TreeW) paintSwitcher(l *paint.List, r geom.Rect, expandable, loading bool, t float32) {
	if !loading && !expandable {
		return
	}
	l.Transform(geom.Translate(r.X, r.Y))
	defer l.Pop()
	r.X, r.Y = 0, 0
	th, tk := w.look()
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	if loading {
		s := float32(14)
		icon.Draw(l, icon.Loading, geom.Rect{X: cx - s/2, Y: cy - s/2, W: s, H: s}, th.Primary.Base, spinAngle(w.c))
		return
	}
	if ic := w.switcher; ic != nil {
		// Custom switcher (antd switcherIcon, 10px): drawn pointing down,
		// turned -90° (towards the reading direction) while collapsed.
		sz := tk.SwitcherIconSize
		w.c.paintIcon(l, ic, geom.Rect{X: cx - sz/2, Y: cy - sz/2, W: sz, H: sz}, tk.SwitcherColor, float64(t-1)*math.Pi/2)
		return
	}
	// The carets point along the reading direction when collapsed:
	// mirrored in RTL (turned down when open either way).
	rtl := w.c.IsRTL()
	if w.shad() {
		treeMirrorX(l, cx, rtl, func() { shad2bTreeChevron(l, tk.SwitcherColor, r, t) })
		return
	}
	if w.el() {
		// Filled caret pointing right, rotating down when open.
		p := paint.NewPath().MoveTo(cx-2.5, cy-5).LineTo(cx+3.5, cy).LineTo(cx-2.5, cy+5).Close()
		treeMirrorX(l, cx, rtl, func() { l.Path(p.Rotated(float64(t)*math.Pi/2, cx, cy), tk.SwitcherColor) })
		return
	}
	if w.showLine {
		// Plus / minus square.
		b := geom.Rect{X: cx - 5.5, Y: cy - 5.5, W: 11, H: 11}
		l.Fill(b, geom.Rad(2), th.BgContainer)
		l.Stroke(b, geom.Rad(2), 1, th.TextTertiary)
		l.Fill(geom.Rect{X: cx - 3, Y: cy - 0.5, W: 6, H: 1}, geom.Radii{}, tk.SwitcherColor)
		if t < 0.5 {
			l.Fill(geom.Rect{X: cx - 0.5, Y: cy - 3, W: 1, H: 6}, geom.Radii{}, tk.SwitcherColor)
		}
		return
	}
	// Ant: filled caret pointing down, rotated -90° when collapsed.
	p := paint.NewPath().MoveTo(cx-4.5, cy-2.2).LineTo(cx+4.5, cy-2.2).LineTo(cx, cy+3).Close()
	treeMirrorX(l, cx, rtl, func() { l.Path(p.Rotated(-float64(1-t)*math.Pi/2, cx, cy), tk.SwitcherColor) })
}

func (w *TreeW) paintNodeIcon(l *paint.List, nd *TreeNode, r geom.Rect, open bool, col theme.Color) {
	// paintIcon mirrors directional icons (FileText) in RTL.
	if nd.Icon != nil {
		w.c.paintIcon(l, nd.Icon, r, col, 0)
		return
	}
	switch {
	case w.hasChildren(nd) && open:
		w.c.paintIcon(l, icon.FolderOpen, r, col, 0)
	case w.hasChildren(nd) || (!nd.IsLeaf && w.loadData != nil):
		w.c.paintIcon(l, icon.Folder, r, col, 0)
	default:
		w.c.paintIcon(l, icon.FileText, r, col, 0)
	}
}

func (w *TreeW) paintTitle(l *paint.List, s string, st text.Style, x float32, r geom.Rect, col theme.Color) {
	th, tk := w.look()
	y := r.Y
	i := -1
	if w.search != "" {
		i = strings.Index(s, w.search)
	}
	if i < 0 {
		treeText(w.c, l, r, x, s, st, r.Right()-x, y, col)
		return
	}
	hi := tk.SearchHighlightColor
	if hi.A == 0 {
		hi = col // a soft mark behind the match keeps the text color
	}
	mark := tk.SearchHighlightBg
	if w.c.IsRTL() {
		var bg func(geom.Rect)
		if mark.A > 0 {
			bg = func(b geom.Rect) {
				l.Fill(geom.Rect{X: b.X, Y: y + (r.H-20)/2, W: b.W, H: 20}, geom.Rad(th.RadiusXS), mark)
			}
		}
		treeMarkedText(l, r, x, s, i, i+len(w.search), st, st, 0, y, col, hi, bg)
		return
	}
	parts := []struct {
		s   string
		col theme.Color
	}{{s[:i], col}, {w.search, hi}, {s[i+len(w.search):], col}}
	for _, p := range parts {
		if p.s == "" {
			continue
		}
		lay := text.Shape(p.s, st, text.Options{NoWrap: true})
		if mark.A > 0 && p.s == w.search {
			l.Fill(geom.Rect{X: x, Y: y + (r.H-20)/2, W: lay.Width, H: 20}, geom.Rad(th.RadiusXS), mark)
		}
		l.Glyphs(geom.Pt(x, y), lay.Glyphs, p.col)
		x += lay.Width
	}
}

// paintLines draws Ant's showLine connectors for one row.
func (w *TreeW) paintLines(l *paint.List, r geom.Rect, nd *TreeNode, depth int, lasts []bool, open bool) {
	rowH, _, indent, sw := w.metrics()
	_, tk := w.look()
	col := tk.LineColor
	colX := func(d int) float32 { return float32(math.Floor(float64(r.X + float32(d)*indent + sw/2))) }
	// The connectors are computed as in a left-to-right row and mirrored
	// in RTL, where the indentation grows from the right.
	rtl := w.c.IsRTL()
	vline := func(x, y, h float32) {
		if rtl {
			x = 2*r.X + r.W - x - 1
		}
		dataVLine(l, x, y, h, col)
	}
	hline := func(x, y, wd float32) {
		if rtl {
			x = 2*r.X + r.W - x - wd
		}
		dataHLine(l, x, y, wd, col)
	}
	if w.shad() {
		// shadcn SidebarMenuSub: a plain border-l guide per ancestor level.
		for d := 0; d < depth; d++ {
			vline(colX(d), r.Y, r.H)
		}
		return
	}
	mid := r.Y + rowH/2
	for d := 0; d < depth; d++ {
		x := colX(d)
		if d == depth-1 {
			// Parent column: ├ or └ towards this node.
			bottom := r.Bottom()
			if lasts[depth] {
				bottom = mid
			}
			vline(x, r.Y, bottom-r.Y)
			if !w.expandable(nd) {
				hline(x, mid, colX(depth)-x+4)
			} else {
				hline(x, mid, colX(depth)-x-7)
			}
			continue
		}
		if !lasts[d+1] {
			vline(x, r.Y, r.H)
		}
	}
	if open && w.hasChildren(nd) {
		x := colX(depth)
		vline(x, mid+5.5, r.Bottom()-mid-5.5)
	}
}

// ---------------------------------------------------------------------------
// Drag and drop

func (w *TreeW) dragSuppress() bool { return w.st.drag.active || w.dropped }

func (w *TreeW) dragBegin() {
	// A disabled tree (Disabled, ComponentDisabled or an enclosing
	// Disabled scope) does not drag.
	if !w.draggable || w.disabled || w.c.disabledDepth > 0 {
		w.st.drag = treeDrag{}
		return
	}
	c, st := w.c, w.st
	d := &st.drag
	if d.active {
		if c.activeID() != d.src {
			// Released (or cancelled).
			if c.released[d.src] && d.over != "" {
				w.dropped = true
				w.dropDrag, w.dropOn, w.dropPos = d.key, d.over, d.pos
				c.touch()
			}
			*d = treeDrag{}
			return
		}
		w.dragOver()
		return
	}
	if c.activeID() == 0 {
		return
	}
	key, ok := st.targets[c.activeID()]
	if !ok {
		return
	}
	if n := w.find(key); n == nil || n.Disabled || (w.allowDrag != nil && !w.allowDrag(key)) {
		return
	}
	dx, dy := c.pointerPos().X-c.pressPos.X, c.pointerPos().Y-c.pressPos.Y
	if dx*dx+dy*dy < 16 {
		return
	}
	*d = treeDrag{key: key, src: c.activeID(), active: true}
	w.dragOver()
}

func (w *TreeW) dragOver() {
	c, st := w.c, w.st
	d := &st.drag
	d.over = ""
	rowH, _, _, _ := w.metrics()
	for k, id := range st.rows {
		r, ok := c.RectOf(id)
		if !ok || !r.Contains(c.pointerPos()) || k == d.key {
			continue
		}
		// Not into its own subtree.
		bad := false
		for p := w.parents[k]; p != ""; p = w.parents[p] {
			if p == d.key {
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		y := c.pointerPos().Y - r.Y
		switch {
		case y < rowH*0.25:
			d.pos = TreeDropBefore
		case y > rowH*0.75:
			d.pos = TreeDropAfter
		default:
			d.pos = TreeDropInside
		}
		if w.allowDrop != nil && !w.allowDrop(d.key, k, d.pos) {
			continue
		}
		d.over = k
	}
	c.touch()
}

func (w *TreeW) paintDrop(l *paint.List, r geom.Rect, key string, title *node, indent float32) {
	d := w.st.drag
	th, tk := w.look()
	if !d.active {
		return
	}
	if key == d.key && title != nil {
		l.Fill(title.abs, geom.Rad(th.RadiusSM), tk.DraggingNodeBg)
	}
	if d.over != key || title == nil {
		return
	}
	rowH, _, _, _ := w.metrics()
	x := title.abs.X
	y := r.Y + rowH
	switch d.pos {
	case TreeDropBefore:
		y = r.Y
	case TreeDropInside:
		x += indent
	}
	col := tk.DropIndicatorColor
	cx := x + 1
	bar := geom.Rect{X: x + 4, Y: y - 1, W: r.Right() - x - 4, H: 2}
	if w.c.IsRTL() {
		// The indicator starts at the title's start edge (its right edge in
		// RTL) and runs to the row's end edge; "inside" indents to the left.
		x = title.abs.Right()
		if d.pos == TreeDropInside {
			x -= indent
		}
		cx = x - 1
		bar = geom.Rect{X: r.X, Y: y - 1, W: x - 4 - r.X, H: 2}
	}
	l.Fill(bar, geom.Radii{}, col)
	l.Path(paint.NewPath().Circle(cx, y, 4), th.BgContainer)
	l.StrokePath(paint.NewPath().Circle(cx, y, 3), paint.StrokeStyle{Width: 2}, col)
}

// ---------------------------------------------------------------------------
// Virtual scrolling (Height)

type treeFlatRow struct {
	nd        *TreeNode
	depth     int
	lasts     []bool
	pos, size int
}

// flatRows lists the visible rows with their depth, connector state and
// position among their siblings.
func (w *TreeW) flatRows(out []treeFlatRow) []treeFlatRow {
	var rec func(ns []TreeNode, depth int, lasts []bool)
	rec = func(ns []TreeNode, depth int, lasts []bool) {
		if len(ns) == 0 {
			return
		}
		// Siblings share the same connector path except for the last row.
		paths := append(make([]bool, 0, 2*len(lasts)+2), lasts...)
		paths = append(paths, false)
		paths = append(paths, lasts...)
		paths = append(paths, true)
		middle, last := paths[:len(lasts)+1], paths[len(lasts)+1:]
		add := func(n *TreeNode, i, size int) {
			l := middle
			if i == size-1 {
				l = last
			}
			out = append(out, treeFlatRow{nd: n, depth: depth, lasts: l, pos: i + 1, size: size})
			if len(n.Children) > 0 && w.isExpanded(n.Key) {
				rec(n.Children, depth+1, l)
			}
		}
		if w.visible == nil {
			for i := range ns {
				add(&ns[i], i, len(ns))
			}
			return
		}
		var shown []*TreeNode
		for i := range ns {
			if w.visible[ns[i].Key] {
				shown = append(shown, &ns[i])
			}
		}
		for i, n := range shown {
			add(n, i, len(shown))
		}
	}
	rec(w.nodes, 0, nil)
	return out
}

type treeRowSpan struct {
	nodes      []TreeNode
	first, end int
	depth      int
	lasts      []bool
}

// rowSpans counts visible rows without copying every sibling into a row
// record. An expanded child list interrupts its parent's sibling span.
func (w *TreeW) rowSpans() ([]treeRowSpan, int) {
	old := w.st.spans
	spans := old[:0]
	count := 0
	hasExpanded := len(w.expanded.Get(w.c)) != 0
	// If all expanded keys occur at the root level, its child slices are
	// complete spans. Keys are unique, so none of those children can be
	// expanded, even when the app replaces them in place.
	rootOnly := false
	if n := len(w.expanded.Get(w.c)); n > 0 && n <= len(w.nodes) {
		matched := 0
		for i := range w.nodes {
			if w.isExpanded(w.nodes[i].Key) {
				matched++
				if matched == n {
					rootOnly = true
					break
				}
			}
		}
	}
	allRoots := rootOnly && len(w.expanded.Get(w.c)) == len(w.nodes)
	var walk func([]TreeNode, int, []bool, bool)
	walk = func(nodes []TreeNode, depth int, lasts []bool, expand bool) {
		count += len(nodes)
		start := 0
		if expand {
			all := depth == 0 && allRoots
			for i := range nodes {
				if children := nodes[i].Children; len(children) != 0 && (all || w.isExpanded(nodes[i].Key)) {
					spans = append(spans, treeRowSpan{nodes, start, i + 1, depth, lasts})
					var path []bool
					if w.showLine {
						path = append(lasts[:len(lasts):len(lasts)], i == len(nodes)-1)
					}
					walk(children, depth+1, path, !rootOnly)
					start = i + 1
				}
			}
		}
		if start < len(nodes) {
			spans = append(spans, treeRowSpan{nodes, start, len(nodes), depth, lasts})
		}
	}
	walk(w.nodes, 0, nil, hasExpanded)
	if len(spans) < len(old) {
		clear(old[len(spans):])
	}
	w.st.spans = spans
	return spans, count
}

// rootRanges handles the case where the expansion list matches the roots
// in order. Rebuild the prefix from the current children so replacing or
// growing a child slice in place affects the very next build.
func (w *TreeW) rootRanges() []int {
	keys := w.expanded.Get(w.c)
	if len(keys) == 0 || len(keys) != len(w.nodes) {
		return nil
	}
	ends := w.st.rootEnds
	if cap(ends) < len(keys) {
		ends = make([]int, len(keys))
	}
	ends = ends[:len(keys)]
	w.st.rootEnds = ends
	count := 0
	for i, key := range keys {
		nd := &w.nodes[i]
		if nd.Key != key {
			return nil
		}
		count += 1 + len(nd.Children)
		ends[i] = count
	}
	return ends
}

func (w *TreeW) renderRootRanges(ends []int, first, end int) {
	group := sort.SearchInts(ends, first+1)
	offset := 0
	if group > 0 {
		offset = ends[group-1]
	}
	for ; offset < end; group++ {
		root := &w.nodes[group]
		lastRoot := group == len(w.nodes)-1
		if offset >= first {
			var lasts []bool
			if w.showLine {
				lasts = []bool{lastRoot}
			}
			w.virtualRow(root, 0, lasts, group+1, len(w.nodes))
		}
		offset++
		for i := max(0, first-offset); i < min(len(root.Children), end-offset); i++ {
			var lasts []bool
			if w.showLine {
				lasts = []bool{lastRoot, i == len(root.Children)-1}
			}
			w.virtualRow(&root.Children[i], 1, lasts, i+1, len(root.Children))
		}
		offset = ends[group]
	}
}

func (w *TreeW) renderSpans(spans []treeRowSpan, first, end int) {
	offset := 0
	for _, s := range spans {
		lo := max(s.first, s.first+first-offset)
		hi := min(s.end, s.first+end-offset)
		for i := lo; i < hi; i++ {
			var lasts []bool
			if w.showLine {
				lasts = append(s.lasts[:len(s.lasts):len(s.lasts)], i == len(s.nodes)-1)
			}
			w.virtualRow(&s.nodes[i], s.depth, lasts, i+1, len(s.nodes))
		}
		offset += s.end - s.first
		if offset >= end {
			break
		}
	}
}

func (w *TreeW) virtualRow(nd *TreeNode, depth int, lasts []bool, pos, size int) {
	keyString(w.c, nd.Key, func() {
		w.built++
		w.row(nd, depth, lasts, pos, size)
	})
}

// virtualBody builds the tree box as a scroll viewport holding only the
// rows in view (plus a few above and below). Rows are laid out from 0 and
// the scroll base is the first built row's position, like VirtualList.
func (w *TreeW) virtualBody() {
	c := w.c
	rowH, gap, _, _ := w.metrics()
	ih := float64(rowH + gap)
	var rows []treeFlatRow
	var spans []treeRowSpan
	var ends []int
	var count int
	if !w.cached() && w.visible == nil && !w.reveal {
		w.indexSpanExpansion()
		ends = w.rootRanges()
		if len(ends) != 0 {
			count = ends[len(ends)-1]
			clear(w.st.spans)
			w.st.spans = w.st.spans[:0]
		} else {
			spans, count = w.rowSpans()
		}
		clear(w.st.flat)
		w.st.flat = w.st.flat[:0]
	} else {
		rows = w.rowsNow()
		count = len(rows)
		clear(w.st.spans)
		w.st.spans = w.st.spans[:0]
	}
	w.sb = c.finishScroll(w.box, func() {
		s := w.box.n.scroll
		s.extent.Y = float64(count) * ih
		view := float64(w.height)
		if s.view.H > 0 {
			view = float64(s.view.H)
		}
		// Keep the keyboard row in view.
		idx := -1
		if w.reveal {
			idx = w.rowIndex(rows, w.st.cursor)
		}
		if i := idx; i >= 0 {
			top := float64(i) * ih
			switch {
			case top < s.off.Y:
				s.off.Y = top
			case top+ih > s.off.Y+view:
				s.off.Y = top + ih - view
			}
		}
		s.off.Y = max(0, min(s.off.Y, s.extent.Y-view))
		const overscan = 3
		first := max(0, int(math.Floor(s.off.Y/ih))-overscan)
		end := min(count, int(math.Ceil((s.off.Y+view)/ih))+overscan)
		s.base.Y = float64(first) * ih
		if len(ends) != 0 {
			w.renderRootRanges(ends, first, end)
			return
		}
		if len(spans) != 0 {
			w.renderSpans(spans, first, end)
			return
		}
		for _, fr := range rows[first:end] {
			w.virtualRow(fr.nd, fr.depth, fr.lasts, fr.pos, fr.size)
		}
	})
	w.expIdx = nil
}

func treeFlatIndex(rows []treeFlatRow, key string) int {
	if key == "" {
		return -1
	}
	for i, r := range rows {
		if r.nd.Key == key {
			return i
		}
	}
	return -1
}

func treeNodeWithChildren(key string, node TreeNode, children []TreeNode) TreeNode {
	node.Key, node.Children = key, children
	return node
}

func (w *TreeW) expandedKeys() []string {
	if w.view == nil {
		return w.expanded.Get(w.c)
	}
	c, source := w.c, w.view.expanded
	keys := make([]string, source.Len(c))
	source.Range(c, 0, len(keys), func(i int, key string, _ struct{}) bool {
		keys[i] = key
		return true
	})
	return keys
}

func (w *TreeW) showView() {
	c, flat := w.c, w.view.flat
	count := flat.Len(c)
	if w.height <= 0 {
		w.box.inline(func() { w.viewRows(0, count) })
		return
	}
	w.box.n.ln.Height = w.height
	w.box.n.ln.ScrollY = true
	w.sb = c.finishScroll(w.box, func() {
		if !w.virtual {
			w.viewRows(0, count)
			return
		}
		rowH, gap, _, _ := w.metrics()
		rh := float64(rowH + gap)
		s := w.box.n.scroll
		height := float64(s.view.H)
		if height <= 0 {
			height = float64(w.height)
		}
		s.extent.Y = float64(count) * rh
		if w.reveal {
			if at := flat.IndexOf(c, w.st.cursor); at >= 0 {
				top := float64(at) * rh
				s.off.Y = min(max(s.off.Y, top+rh-height), top)
			}
		}
		s.off.Y = max(0, min(s.off.Y, s.extent.Y-height))
		first, last := fillSpan(s.off.Y, height, rh, count, 3)
		s.base.Y = float64(first) * rh
		w.viewRows(first, last)
	})
	if w.reveal && !w.virtual {
		c.ScrollIntoView(w.box.n.id, w.rows[w.st.cursor])
	}
}

func (w *TreeW) viewRows(first, last int) {
	c, view := w.c, w.view
	for i := first; i < last; i++ {
		key := view.flat.KeyAt(c, i)
		Scope(c, key, func() {
			row, ok := view.flat.Get(c, key)
			if !ok {
				return
			}
			node := treeNodeWithChildren(key, row.Val, nil)
			var position, size int
			var lasts []bool
			if c.a11yOn || w.showLine {
				siblings := view.siblings(c, key)
				position, size = siblings.IndexOf(c, key)+1, siblings.Len(c)
			}
			if w.showLine {
				lasts = make([]bool, row.Depth+1)
				lasts[row.Depth] = position == size
				ancestor := key
				for depth := row.Depth - 1; depth >= 0; depth-- {
					ancestor, _ = view.parent(c, ancestor)
					siblings := view.siblings(c, ancestor)
					lasts[depth] = siblings.IndexOf(c, ancestor)+1 == siblings.Len(c)
				}
			}
			w.virtualRow(&node, row.Depth, lasts, position, size)
		})
	}
}

func (w *TreeW) handleViewKeys(keys []input.KeyEvent) {
	c, view := w.c, w.view
	count := view.flat.Len(c)
	if count == 0 {
		return
	}
	at := max(0, view.flat.IndexOf(c, w.st.cursor))
	for _, ev := range keys {
		if !ev.Down {
			continue
		}
		row := view.at(c, at)
		n := treeNodeWithChildren(row.Key, row.Val, nil)
		switch treeArrow(c, ev.Key) {
		case input.KeyUp:
			at = max(0, at-1)
		case input.KeyDown:
			at = min(count-1, at+1)
		case input.KeyHome:
			at = 0
		case input.KeyEnd:
			at = count - 1
		case input.KeyRight:
			if !w.isExpanded(n.Key) && w.expandable(&n) {
				w.toggleExpand(&n, true)
			} else if row.HasChildren {
				at = min(count-1, at+1)
			}
		case input.KeyLeft:
			if w.isExpanded(n.Key) {
				w.toggleExpand(&n, false)
			} else if parent, ok := view.parent(c, n.Key); ok {
				at = max(0, view.flat.IndexOf(c, parent))
			}
		case input.KeyEnter:
			w.selectNode(&n)
		case input.KeySpace:
			if w.checkable && treeCheckable(&n) {
				w.checked.Set(treeToggleCheck(w.nodes, w.checked.Get(c), n.Key, !w.full[n.Key], w.strict))
				w.checkCh = true
			} else {
				w.selectNode(&n)
			}
		}
	}
	w.st.cursor, w.reveal = view.flat.KeyAt(c, at), true
}
