package ui

import (
	"github.com/tangoui/tango/ui/internal/reactive"
	"slices"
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

// TransferItem is an entry of a Transfer.
type TransferItem struct {
	_ [0]func()

	Key, Title string
	Disabled   bool
}

type tfState struct {
	view    transferView
	checked [2]map[string]bool
	query   [2]string
	inited  bool

	// p2b_transfer.go: pages, tree source, virtual keyboard focus.
	page      [2]int
	treeExp   *Signal[[]string]
	treeKeys  *Signal[[]string]
	treeInit  bool
	focusKey  [2]string // virtual lists: keyboard item of each side
	focusID   [2]ID     // its row node at the last build
	focusPend [2]bool   // move focus to it once built
	data      *tfDataCache
}

// TransferW is a two-list shuttle: items move between the source (left)
// and the target (right) list.
type TransferW struct {
	_ [0]func()

	c        *Context
	th       *theme.Theme         // ThemeFor(CompTransfer)
	tk       *theme.TransferToken // &th.Components.Transfer
	n        *node
	items    []TransferItem
	target   *Signal[[]string]
	st       *tfState
	view     *transferView
	titles   [2]string
	ops      [2]string
	listW    float32
	listH    float32
	search   bool
	disabled bool
	status   string
	changed  bool
	z        *lazy

	render   func(o Option) // custom row content (Render)
	pageSize int
	oneWay   bool
	tree     []TreeNode
	virtual  int // 0 auto (long lists), 1 always, -1 never

	order       string // target order: "unshift" (default), "push", "original"
	noSelectAll bool   // hide the select-all checkboxes (ShowSelectAll(false))
	dataVersion widgetSliceVersion
}

// Transfer adds a transfer bound to the keys of the right-hand list.
func Transfer(c *Context, items []TransferItem, target *Signal[[]string]) *TransferW {
	w := &TransferW{c: c, items: items, target: target, dataVersion: c.widgetSliceVersion(items), status: c.itemStatus, titles: [2]string{c.Locale().Transfer.Source, c.Locale().Transfer.Target}}
	w.th = c.ThemeFor(theme.CompTransfer)
	w.tk = &w.th.Components.Transfer
	w.n = c.add("transfer", "")
	w.n.ln.Dir = layout.Row
	w.n.ln.Align = layout.AlignCenter
	w.n.ln.NoStretch = true
	w.st = state(c, w.n.id, func() tfState {
		return tfState{checked: [2]map[string]bool{{}, {}}, treeKeys: NewSignal[[]string](nil), treeExp: NewSignal[[]string](nil)}
	})
	w.order = Prop(c, "Transfer", "targetOrder", "unshift")
	w.noSelectAll = !Prop(c, "Transfer", "showSelectAll", true)
	w.transferDefaults()
	w.z = c.lazy(w.n, w.build)
	return w
}

// TransferOf shuttles keyed items with a collection of target keys.
func TransferOf(c *Context, items View[string, TransferItem], target *Collection[string, struct{}]) *TransferW {
	w := Transfer(c, nil, nil)
	w.st.view.use(c, w.n.id, items, target)
	w.view = &w.st.view
	return w
}

// Titles sets the list titles.
func (w *TransferW) Titles(left, right string) *TransferW {
	w.titles = [2]string{left, right}
	return w
}

// Actions labels the move buttons (Ant 6 actions, Element button-texts;
// default: icons only).
func (w *TransferW) Actions(toRight, toLeft string) *TransferW {
	w.ops = [2]string{toRight, toLeft}
	return w
}

// Operations labels the move buttons.
//
// Deprecated: use Actions (Ant 6 renamed operations to actions).
func (w *TransferW) Operations(toRight, toLeft string) *TransferW { return w.Actions(toRight, toLeft) }

// TargetOrder sets where moved keys go in the bound target slice and the
// order of the right list (Element target-order): "unshift" (default, as
// Ant: new keys first, the list follows the slice), "push" (new keys
// last, the list follows the slice) or "original" (the slice and the
// list follow the item order). ConfigProvider.Defaults("Transfer",
// "targetOrder") sets it for a subtree.
func (w *TransferW) TargetOrder(s string) *TransferW { w.order = s; return w }

// ShowSelectAll shows or hides the select-all checkbox in the list headers
// (Ant showSelectAll, default true).
func (w *TransferW) ShowSelectAll(on bool) *TransferW { w.noSelectAll = !on; return w }

// ListSize sets the size of each list box.
func (w *TransferW) ListSize(wd, ht float32) *TransferW { w.listW, w.listH = wd, ht; return w }

// Searchable adds a filter input to each list.
func (w *TransferW) Searchable() *TransferW { w.search = true; return w }

// Status sets the validation status ("error", "warning").
func (w *TransferW) Status(s string) *TransferW { w.status = s; return w }

// Disabled disables the whole transfer.
func (w *TransferW) Disabled(on bool) *TransferW {
	if on {
		w.disabled = true
	}
	return w
}

// DefaultChecked checks keys when the widget is first shown.
func (w *TransferW) DefaultChecked(keys ...string) *TransferW {
	if !w.st.inited {
		for _, k := range keys {
			side := 0
			if w.view != nil {
				if _, member := w.view.target.Get(w.c, k); member {
					side = 1
				}
				w.viewCheck(side, k, true)
			} else {
				if contains(w.target.Get(w.c), k) {
					side = 1
				}
				w.st.checked[side][k] = true
			}
		}
	}
	return w
}

// Changed reports items moved this frame.
func (w *TransferW) Changed() bool { w.z.run(); return w.changed }

// Checked returns the checked keys of a side (0 left, 1 right).
func (w *TransferW) Checked(side int) []string {
	if w.view != nil {
		view := w.view.checked[side]
		n := view.Len(w.c)
		keys := make([]string, n)
		for i := range keys {
			keys[i] = view.KeyAt(w.c, i)
		}
		return keys
	}
	var out []string
	items := w.items
	if w.cached() {
		items = w.syncData().items
	}
	for _, it := range items {
		if w.st.checked[side][it.Key] {
			out = append(out, it.Key)
		}
	}
	return out
}

func (w *TransferW) side(it TransferItem) int {
	if contains(w.target.Get(w.c), it.Key) {
		return 1
	}
	return 0
}

type tfLiveList struct {
	items               []TransferItem
	key                 string
	checked, nChecked   int
	total               int
	enabled, allChecked bool
}

func (l *tfLiveList) countChecked(it *TransferItem) {
	l.total++
	if !it.Disabled {
		l.nChecked++
	}
}

func (l *tfLiveList) finish(checked map[string]bool) {
	if l.total == 0 {
		delete(checked, l.key)
	} else {
		l.checked = 1
	}
	l.enabled = l.nChecked > 0
	l.allChecked = true
	for i := range l.items {
		it := &l.items[i]
		if !it.Disabled && (l.checked == 0 || it.Key != l.key) {
			l.enabled, l.allChecked = true, false
			break
		}
	}
}

// liveLists combines membership, check pruning and duplicate counts for
// unfiltered lists with at most one target and one checked key per side.
// The views are local to the build and no application callback uses them.
func (w *TransferW) liveLists() ([2]tfLiveList, bool) {
	var lists [2]tfLiveList
	left, right := &lists[0], &lists[1]
	target := w.target.Get(w.c)
	checks := w.st.checked
	if w.cached() || w.render != nil || w.tree != nil || len(target) > 1 ||
		len(checks[0]) > 1 || len(checks[1]) > 1 ||
		strings.TrimSpace(w.st.query[0]) != "" || strings.TrimSpace(w.st.query[1]) != "" {
		return lists, false
	}
	var checkLeft, checkRight bool
	for left.key, checkLeft = range checks[0] {
	}
	for right.key, checkRight = range checks[1] {
	}
	items := w.items
	if len(target) == 0 {
		left.items = items
		if checkLeft {
			for i := range items {
				it := &items[i]
				if it.Key == left.key {
					left.countChecked(it)
				}
			}
		}
	} else {
		key := target[0]
		checkLeft = checkLeft && left.key != key
		checkRight = checkRight && right.key == key
		start, end := 0, len(items)
		original := w.order == "original"
		// Peel off excluded prefixes and suffixes so the common contiguous
		// source can borrow the input slice. Copy only when it has a hole.
		addTarget := func(i int) {
			if original {
				right.items = append(right.items, items[i])
			} else if len(right.items) == 0 {
				right.items = items[i : i+1]
			}
		}
		for start < end && items[start].Key == key {
			addTarget(start)
			start++
		}
		suffix := end
		for suffix > start && items[suffix-1].Key == key {
			suffix--
		}
		run := start
		exclude := func(i int) {
			addTarget(i)
			if left.items == nil {
				left.items = make([]TransferItem, 0, suffix-start-1)
			}
			left.items = append(left.items, items[run:i]...)
			run = i + 1
		}
		if checkLeft {
			for i := start; i < suffix; i++ {
				it := &items[i]
				if it.Key == key {
					exclude(i)
				} else if it.Key == left.key {
					left.countChecked(it)
				}
			}
		} else {
			for i := start; i < suffix; i++ {
				if items[i].Key == key {
					exclude(i)
				}
			}
		}
		if left.items == nil {
			left.items = items[start:suffix]
		} else {
			left.items = append(left.items, items[run:suffix]...)
		}
		for i := suffix; i < end && (original || len(right.items) == 0); i++ {
			addTarget(i)
		}
		if checkRight {
			for i := range right.items {
				right.countChecked(&right.items[i])
			}
		}
	}
	left.finish(checks[0])
	right.finish(checks[1])
	return lists, true
}

// list returns the (filtered) items of a side. The source list follows
// the item order; the target list follows the bound slice unless
// TargetOrder is "original" (Ant orders it by targetKeys).
func (w *TransferW) list(side int, filtered bool) []TransferItem {
	q := ""
	if filtered {
		q = strings.ToLower(strings.TrimSpace(w.st.query[side]))
	}
	if w.cached() {
		return w.cachedList(side, q)
	}
	keep := func(it TransferItem) bool {
		return q == "" || strings.Contains(strings.ToLower(it.Title), q)
	}
	target := w.target.Get(w.c)
	if len(target) == 0 && side == 1 {
		return nil
	}
	if len(target) == 0 && q == "" {
		if w.render != nil {
			return slices.Clone(w.items) // keep a snapshot across custom row callbacks
		}
		return w.items
	}
	var out []TransferItem
	if side == 1 && w.order != "original" {
		if len(target) == 1 {
			for _, it := range w.items {
				if it.Key == target[0] {
					if keep(it) {
						return []TransferItem{it}
					}
					break // filter the first occurrence only, as with several target keys
				}
			}
			return nil
		}
		idx := make(map[string]int, len(target))
		for _, k := range target {
			idx[k] = -1
		}
		remaining := len(idx)
		for i, it := range w.items {
			if first, ok := idx[it.Key]; ok && first < 0 {
				idx[it.Key] = i
				remaining--
				if remaining == 0 {
					break
				}
			}
		}
		for _, k := range target {
			if i, ok := idx[k]; ok && i >= 0 && keep(w.items[i]) {
				delete(idx, k) // a repeated key shows once (antd useData.js)
				out = append(out, w.items[i])
			}
		}
		return out
	}
	if q == "" && side == 0 && len(target) == 1 && w.render == nil {
		// Keep contiguous source rows as a slice of items. If excluded rows
		// split the source, copy each retained run once.
		start, end := 0, len(w.items)
		k := target[0]
		items := w.items
		for start < end && w.items[start].Key == k {
			start++
		}
		for end > start && w.items[end-1].Key == k {
			end--
		}
		run := start
		for i := start; i < end; i++ {
			if items[i].Key == k {
				if out == nil {
					out = make([]TransferItem, 0, end-start-1)
				}
				out = append(out, items[run:i]...)
				run = i + 1
			}
		}
		if out == nil {
			return items[start:end]
		}
		return append(out, items[run:end]...)
	}
	members := func() selIndex { v := w.target.Get(w.c); return newSelIndex(&v) }()
	for _, it := range w.items {
		if members.has(it.Key) != (side == 1) || !keep(it) {
			continue
		}
		out = append(out, it)
	}
	return out
}

func (w *TransferW) move(from int) {
	if w.view != nil {
		w.viewMove(from)
		return
	}
	w.moveItems(from, w.list(from, false))
}

func (w *TransferW) moveItems(from int, items []TransferItem) {
	var keys []string
	checked := w.st.checked[from]
	for _, it := range items {
		if checked[it.Key] && !it.Disabled {
			keys = append(keys, it.Key)
			delete(checked, it.Key)
			if len(checked) == 0 {
				break
			}
		}
	}
	if len(keys) == 0 {
		return
	}
	if from == 0 {
		switch w.order {
		case "push":
			w.target.Set(append(slices.Clone(append([]string(nil), w.target.Get(w.c)...)), keys...))
		case "original":
			t := append(append([]string(nil), w.target.Get(w.c)...), keys...)
			out := make([]string, 0, len(t))
			items := w.items
			if w.cached() {
				items = w.syncData().items
			}
			for _, it := range items {
				if contains(t, it.Key) && !contains(out, it.Key) {
					out = append(out, it.Key)
				}
			}
			w.target.Set(out)
		default: // "unshift": Ant newMoveKeys.concat(targetKeys)
			w.target.Set(append(slices.Clone(append([]string(nil), keys...)), w.target.Get(w.c)...))
		}
	} else {
		for _, k := range keys {
			w.target.Set(remove(w.target.Get(w.c), k))
		}
	}
	w.changed = true
	w.c.touch()
}

func (w *TransferW) build() {
	c := w.c
	w.st.inited = true
	w.syncTreeItems()
	if !w.cached() {
		w.st.data = nil
	}
	Disabled(c, w.disabled, func() {
		dis := w.disabled || w.n.disabled
		if w.view != nil {
			w.view.render, w.view.widget = w.render, w
			w.view.purgeUnavailableChecks(c)
			w.listBox(0, dis, nil)
			w.buttons(dis, nil)
			w.listBox(1, dis, nil)
			return
		}
		if lists, ok := w.liveLists(); ok {
			w.listBox(0, dis, &lists[0])
			w.buttons(dis, &lists)
			if w.changed {
				// The move button sits between the lists. The right list
				// must see the keys it just moved, even in this build.
				w.listBox(1, dis, nil)
			} else {
				w.listBox(1, dis, &lists[1])
			}
			return
		}
		// Drop checks of items that moved or vanished.
		for side := 0; side < 2; side++ {
			for k := range w.st.checked[side] {
				if contains(w.target.Get(w.c), k) != (side == 1) {
					delete(w.st.checked[side], k)
					continue
				}
				found := false
				if w.cached() {
					_, found = w.syncData().keys[k]
				} else {
					for _, it := range w.items {
						if it.Key == k {
							found = true
							break
						}
					}
				}
				if !found {
					delete(w.st.checked[side], k)
				}
			}
		}
		w.listBox(0, dis, nil)
		w.buttons(dis, nil)
		w.listBox(1, dis, nil)
	})
}

func (w *TransferW) buttons(dis bool, lists *[2]tfLiveList) {
	c := w.c
	el := w.th.Flavor == theme.Element
	has := [2]bool{}
	for side := 0; side < 2; side++ {
		if w.view != nil {
			has[side] = w.view.activeCount[side].Get(c) > 0
			continue
		}
		if lists != nil {
			list := &lists[side]
			if len(w.st.checked[side]) == list.checked && (list.checked == 0 || w.st.checked[side][list.key]) {
				has[side] = list.nChecked != 0
				continue
			}
		}
		if w.cached() {
			cache := w.syncGroups()
			for key, on := range w.st.checked[side] {
				if on && cache.counts(side, key).enabled > 0 {
					has[side] = true
					break
				}
			}
			continue
		}
		if len(w.st.checked[side]) == 0 {
			continue
		}
		items := w.items
		if lists != nil {
			items = lists[side].items
		} else if side == 1 && w.order != "original" {
			items = w.list(side, false)
		}
		for _, it := range items {
			if w.st.checked[side][it.Key] && !it.Disabled {
				if lists != nil || w.side(it) == side {
					has[side] = true
					break
				}
			}
		}
	}
	m := float32(8)
	if el {
		m = 30
	}
	inlineColumn(c, func() {
		btn := func(side int) {
			ic := icon.Right
			if side == 1 {
				ic = icon.Left
			}
			b := Button(c, w.ops[side]).Disabled(dis || !has[side])
			if w.th.Flavor != theme.StyleShadcn {
				b.Primary() // shadcn: outline icon buttons (size-8)
			}
			if w.ops[side] == "" {
				b.Icon(ic)
				loc := c.Locale()
				if side == 0 {
					b.A11yLabel(loc.A11y.MoveToTarget)
				} else {
					b.A11yLabel(loc.A11y.MoveToSource)
				}
			} else if side == 0 {
				b.IconRight(ic)
			} else {
				b.Icon(ic)
			}
			if !el {
				b.Small()
			}
			if b.Clicked() {
				if lists != nil && !w.changed {
					w.moveItems(side, lists[side].items)
				} else {
					w.move(side)
				}
			}
		}
		switch {
		case w.oneWay:
			btn(0)
		case el:
			btn(1)
			btn(0)
		default:
			btn(0)
			btn(1)
		}
	}, layout.Gap(4), layout.Margin(geom.Insets{Left: m, Right: m}), layout.Middle())
}

func (w *TransferW) listBox(side int, dis bool, live *tfLiveList) {
	c := w.c
	th, tk := w.th, w.tk
	el := th.Flavor == theme.Element
	lw, lh := w.listW, w.listH
	if lw == 0 {
		lw = tk.ListWidth
	}
	if lh == 0 {
		lh = tk.ListHeight
	}
	shad := th.Flavor == theme.StyleShadcn
	var all, shown []TransferItem
	var fromView View[string, TransferItem]
	filtered := strings.TrimSpace(w.st.query[side]) != ""
	var allCount, shownCount int
	if w.view != nil {
		fromView = w.viewShown(side)
		allCount, shownCount = w.view.count[side].Get(c), fromView.Len(c)
	} else {
		if live != nil {
			all = live.items
		} else {
			all = w.list(side, false)
		}
		shown = all
		if filtered {
			shown = w.list(side, true)
		}
		allCount, shownCount = len(all), len(shown)
	}
	checked := w.st.checked[side]
	border := tk.BorderColor
	rad := tk.ListBorderRadius
	switch w.status {
	case "error":
		border = th.Error.Base
	case "warning":
		border = th.Warning.Base
	}
	box := inlineColumn(c, func() {
		// Header.
		nChecked := 0
		total := 0
		enabled := false
		allChecked := true
		switch {
		case fromView != nil:
			total, nChecked = w.view.checkCount[side].Get(c), w.view.activeCount[side].Get(c)
			enabledCount := allCount - w.view.disabled[side].Len(c)
			enabled, allChecked = enabledCount > 0, nChecked == enabledCount
			if filtered {
				count := shownCount - w.view.shownDisabled[side].Len(c)
				nChecked = w.view.shownChecked[side].Get(c)
				enabled, allChecked = count > 0, nChecked == count
			}
		case live != nil:
			nChecked, total, enabled, allChecked = live.nChecked, live.total, live.enabled, live.allChecked
		case w.cached():
			nChecked, total, enabled, allChecked = w.cachedHeader(side)
		case len(checked) == 0:
			for _, it := range shown {
				if !it.Disabled {
					enabled = true
					break
				}
			}
			allChecked = false
		case len(checked) == 1:
			var key string
			var on bool
			for key, on = range checked {
				break
			}
			for i := range shown {
				it := &shown[i]
				if on && it.Key == key {
					total++
					if !it.Disabled {
						enabled = true
						nChecked++
					}
				} else if allChecked && !it.Disabled {
					enabled, allChecked = true, false
				}
			}
		default:
			for _, it := range shown {
				on := checked[it.Key]
				if on {
					total++
				}
				if it.Disabled {
					continue
				}
				enabled = true
				if on {
					nChecked++
					continue
				}
				allChecked = false
			}
		}
		if fromView == nil && !w.cached() && filtered && len(checked) != 0 {
			total = 0
			for _, it := range all {
				if checked[it.Key] {
					total++
				}
			}
		}
		hdr := inlineRow(c, func() {
			on := enabled && allChecked
			if (w.oneWay && side == 1) || w.noSelectAll {
				// One-way target: no checks, items have remove buttons;
				// ShowSelectAll(false): items are checked one by one.
			} else if cb := checkbox(c, "", on).Indeterminate(nChecked > 0 && !on).Disabled(dis || !enabled).A11yLabel(c.Locale().SelectAll); cb.Changed() {
				if fromView != nil {
					keys := make([]string, 0, shownCount)
					fromView.Range(c, 0, shownCount, func(_ int, key string, item TransferItem) bool {
						if !item.Disabled {
							keys = append(keys, key)
						}
						return true
					})
					w.view.marked[side].Batch(func(batch *Batch[string, struct{}]) {
						for _, key := range keys {
							if cb.checked {
								reactive.InsertMissing(batch, key, struct{}{})
							} else {
								batch.Remove(key)
							}
						}
					})
				}
				for _, it := range shown {
					if !it.Disabled {
						if cb.checked {
							checked[it.Key] = true
						} else {
							delete(checked, it.Key)
						}
					}
				}
			}
			cnt := c.Locale().Items(allCount)
			if total > 0 {
				cnt = itoaEnt(total) + "/" + cnt
			}
			switch {
			case el:
				Text(c, w.titles[side]).Size(16).NoWrap().Color(th.Text).Layout(layout.Margin(geom.Insets{Left: 8}))
				Spacer(c)
				Text(c, itoaEnt(total)+"/"+itoaEnt(allCount)).Size(12).NoWrap().Color(th.TextTertiary)
			case shad:
				// shadcn: title text-sm font-medium, count muted-foreground.
				Text(c, w.titles[side]).NoWrap().Weight(text.Medium).Color(th.Text).Layout(layout.Margin(geom.Insets{Left: 8}))
				Spacer(c)
				Text(c, cnt).NoWrap().Color(th.TextTertiary)
			default:
				Text(c, cnt).NoWrap().Layout(layout.Margin(geom.Insets{Left: 8}))
				Spacer(c)
				Text(c, w.titles[side]).NoWrap()
			}
		}, layout.H(tk.HeaderHeight), layout.PadVH(0, 12), layout.Middle())
		if tk.HeaderBg.A > 0 {
			hdr.Bg(tk.HeaderBg).Radii(geom.Radii{TL: rad, TR: rad})
		}
		if el {
			hdr.n.ln.Padding.Left, hdr.n.ln.Padding.Right = 15, 15
		}
		hdr.Paint(func(l *paint.List, r geom.Rect) {
			l.Fill(geom.Rect{X: r.X, Y: r.Bottom() - 1, W: r.W, H: 1}, geom.Radii{}, tk.DividerColor)
		})
		if w.search {
			Div(c, layout.Padding(geom.All(12))).inline(func() {
				in := draftInput(c, &w.st.query[side]).Placeholder(c.Locale().Transfer.SearchPlaceholder).Prefix(icon.Search).AllowClear()
				if el {
					in.Size(Small)
				}
			})
		}
		if side == 0 && w.tree != nil {
			w.treeBody(dis)
			return
		}
		if shownCount == 0 {
			inlineColumn(c, func() { Empty(c).Simple().Description(c.Locale().NoData) }, layout.Grow(1), layout.Center())
			return
		}
		rows := transferRows{view: fromView, items: shown, to: shownCount}
		if w.pageSize > 0 {
			pages := max(1, (shownCount+w.pageSize-1)/w.pageSize)
			w.st.page[side] = max(1, min(w.st.page[side], pages))
			rows.from = (w.st.page[side] - 1) * w.pageSize
			rows.to = min(shownCount, rows.from+w.pageSize)
		}
		if w.virtualOn(rows.len()) {
			w.virtualBody(side, rows, dis)
			w.pager(side, dis)
			return
		}
		nodes := make([]*node, 0, rows.len())
		sb := Scroll(c, func() {
			for i := range rows.len() {
				w.renderTransferRow(rows, i, side, dis, transferRowLayout{}, func(n *node, _ string) { nodes = append(nodes, n) })
			}
		}, layout.Grow(1), layout.Padding(geom.Insets{Top: 4, Bottom: 4}))
		// A multi-selectable listbox of checkable options: one Tab stop,
		// arrow keys move, Space / Enter toggle the focused item.
		sb.n.setRole(a11y.RoleListbox).setName(w.titles[side]).setState(a11y.Multiselectable)
		cur := -1
		ids := make([]ID, len(nodes))
		for i, n := range nodes {
			ids[i] = n.id
			if c.nodeState(nodeFocus, n.id) {
				cur = i
			}
		}
		rovingTabStop(nodes, cur)
		if to := rovingStep(c, ids, func(i int) bool { return !nodes[i].disabled }, rovingVertical); to >= 0 {
			navFocus(c, ids[to])
			c.ScrollIntoView(sb.n.id, ids[to])
		}
		w.pager(side, dis)
	}, layout.Size(lw, lh))
	if len(tk.ListShadow) > 0 {
		box.Shadow(tk.ListShadow) // shadcn: shadow-xs on the rounded-lg list card
	}
	box.Radius(rad).Bg(tk.ListBg).Clip().PaintOver(func(l *paint.List, r geom.Rect) {
		l.Stroke(r, geom.Rad(rad), 1, border)
	})
}

func (w *TransferW) item(side int, it TransferItem, dis bool) *node {
	c := w.c
	th, tk := w.th, w.tk
	n := c.add("tf-item", it.Title)
	h := tk.ItemHeight
	n.ln.Height = h
	shad := th.Flavor == theme.StyleShadcn
	if shad {
		n.ln.Margin = geom.Insets{Left: 4, Right: 4} // items inset in p-1, rounded-sm
	}
	off := it.Disabled || dis
	if off {
		n.disabled = true
	}
	cur := input.CursorPointer
	if off {
		cur = input.CursorNotAllowed
	}
	ia := c.interact(n, !off, cur)
	checked := w.st.checked[side]
	if w.oneWay && side == 1 {
		return w.oneWayItem(n, it, ia, off, h)
	}
	if w.render != nil {
		w.renderItem(n, it)
	}
	if w.view != nil {
		_, on := w.view.marked[side].Get(c, it.Key)
		if ia.Clicked && !off {
			w.viewCheck(side, it.Key, !on)
		}
	}
	if w.view == nil && ia.Clicked && !off {
		if checked[it.Key] {
			delete(checked, it.Key)
		} else {
			checked[it.Key] = true
		}
		c.touch()
	}
	on := checked[it.Key]
	if w.view != nil {
		_, on = w.view.marked[side].Get(c, it.Key)
	}
	n.setRole(a11y.RoleOption).setState(a11y.Selectable|a11y.Checkable).stateIf(on, a11y.Selected|a11y.Checked)
	n.registerScrollPainter("TransferW.item.func1", func(l *paint.List, r geom.Rect) {
		col := tk.ItemColor
		x := r.X + tk.ItemPaddingInline
		if ia.Hovered() && !off && tk.ItemHoverColor.A > 0 {
			col = tk.ItemHoverColor
		}
		rr := geom.Rad(tk.ItemBorderRadius)
		switch {
		case on && !off:
			bg := tk.ItemSelectedBg
			if ia.Hovered() {
				bg = tk.ItemSelectedHoverBg
			}
			if bg.A > 0 {
				l.Fill(r, rr, bg)
			}
		case ia.Hovered() && !off && tk.ItemHoverBg.A > 0:
			l.Fill(r, rr, tk.ItemHoverBg)
		}
		if off {
			col = th.TextDisabled
		}
		// Checkbox and title are placed as in a left-to-right row and
		// mirrored in RTL.
		bs := c.boxSize()
		drawCheckbox(c, l, treeMirror(geom.Rect{X: x, Y: r.Y + (r.H-bs)/2, W: bs, H: bs}, r, c.IsRTL()), checkLook{checked: on, disabled: off, hovered: ia.Hovered() && !off, t: 1})
		x += bs + 8
		if w.render == nil {
			treeText(c, l, r, x, it.Title, c.style(th.FontSize, text.Regular), r.Right()-x-12, treeMid, col)
		}
		if c.visibleFocusOn(n.id) {
			entFocusRing(c, l, r.Inset(geom.All(3)), th.RadiusSM)
		}
	})
	return n
}
