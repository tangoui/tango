package ui

import (
	"slices"
	"strings"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/internal/reactive"
)

type transferView struct {
	widget                 *TransferW
	itemOrder, targetOrder *reactive.Cursor[string]
	shownDisabled          [2]View[string, TransferItem]
	shownChecked           [2]*Computed[int]
	releaseSearch          [2]func()
	releases               []func()
	render                 func(Option)
	items                  View[string, TransferItem]
	target                 *Collection[string, struct{}]
	sides                  [2]View[string, TransferItem]
	disabled               [2]View[string, TransferItem]
	marked                 [2]*Collection[string, struct{}]
	checked                [2]View[string, TransferItem]
	active                 [2]View[string, TransferItem]
	shown                  [2]View[string, TransferItem]
	query                  [2]*Signal[string]

	count       [2]*Computed[int]
	checkCount  [2]*Computed[int]
	activeCount [2]*Computed[int]
}

func transferMember(view View[string, TransferItem], keys *Collection[string, struct{}], member bool) View[string, TransferItem] {
	return operatorView[string, TransferItem]{reactive.FilterMembership(view.viewInput(), keys.src, member, nil)}
}

func transferCheckedEnabled(view View[string, TransferItem], keys *Collection[string, struct{}]) View[string, TransferItem] {
	return operatorView[string, TransferItem]{reactive.FilterMembership(view.viewInput(), keys.src, true, func(_ *reactive.Graph, _ string, item TransferItem) bool {
		return !item.Disabled
	})}
}

func transferDisabled(_ *Context, _ string, item TransferItem) bool { return item.Disabled }

func widgetFilter[K comparable, V any](view View[K, V], test func(*Context, K, V) bool) View[K, V] {
	return operatorView[K, V]{reactive.Filter(view.viewInput(), func(g *reactive.Graph, key K, value V) bool {
		return test(operatorContext(g), key, value)
	})}
}

func widgetCount[K comparable, V any](view View[K, V]) *Computed[int] {
	return &Computed[int]{value: reactive.Count(view.viewInput())}
}

func (m *transferView) use(c *Context, id ID, items View[string, TransferItem], target *Collection[string, struct{}]) {
	if reactiveEqual(m.items, items) && m.target == target {
		return
	}
	m.release()
	m.items, m.target = items, target
	m.itemOrder = reactive.OpenCursor(c.graph, items.viewInput())
	m.targetOrder = target.src.NewCursor(c.graph)
	for side := range m.sides {
		if m.marked[side] == nil {
			m.marked[side] = NewCollection[string, struct{}]()
		}
		m.query[side] = NewSignal("")
		m.sides[side] = transferMember(items, target, side == 1)
		m.disabled[side] = widgetFilter(m.sides[side], transferDisabled)
		m.checked[side] = transferMember(m.sides[side], m.marked[side], true)
		m.active[side] = transferCheckedEnabled(m.sides[side], m.marked[side])
		query := m.query[side]
		m.shown[side] = widgetFilter(m.sides[side], func(c *Context, _ string, item TransferItem) bool {
			return strings.Contains(strings.ToLower(item.Title), query.Get(c))
		})
		m.shownDisabled[side] = widgetFilter(m.shown[side], transferDisabled)
		m.shownChecked[side] = widgetCount(transferCheckedEnabled(m.shown[side], m.marked[side]))
		m.count[side] = widgetCount(m.sides[side])
		m.checkCount[side] = widgetCount(m.checked[side])
		m.activeCount[side] = widgetCount(m.active[side])
		m.releases = append(m.releases,
			reactive.RetainView(c.graph, m.checked[side].viewInput()),
			reactive.RetainView(c.graph, m.active[side].viewInput()),
			reactive.RetainView(c.graph, m.disabled[side].viewInput()),
		)
	}
	c.states[id].close = m.release
}

func (m *transferView) release() {
	if m.itemOrder != nil {
		m.itemOrder.Close()
		m.targetOrder.Close()
		m.itemOrder, m.targetOrder = nil, nil
	}
	for _, release := range m.releases {
		release()
	}
	m.releases = nil
	for side, release := range m.releaseSearch {
		if release != nil {
			release()
			m.releaseSearch[side] = nil
		}
	}
}

func (m *transferView) purgeUnavailableChecks(c *Context) {
	source, sourceReset := m.itemOrder.NextOrder()
	target, targetReset := m.targetOrder.NextOrder()
	for _, change := range source {
		sourceReset = sourceReset || change.Kind == Reset
		if change.Kind == Removed {
			m.purgeKey(c, change.Key)
		}
	}
	for _, change := range target {
		targetReset = targetReset || change.Kind == Reset
		if change.Kind == Inserted || change.Kind == Removed {
			m.purgeKey(c, change.Key)
		}
	}
	if sourceReset || targetReset {
		for _, marked := range m.marked {
			for _, entry := range marked.Peek() {
				m.purgeKey(c, entry.Key)
			}
		}
	}
}

func (m *transferView) purgeKey(c *Context, key string) {
	_, live := m.items.Get(c, key)
	_, atTarget := m.target.Get(c, key)
	for side, marked := range m.marked {
		if !live || atTarget != (side == 1) {
			if _, checked := marked.Get(c, key); checked {
				marked.Remove(key)
			}
		}
	}
}

func (w *TransferW) viewShown(side int) View[string, TransferItem] {
	q := strings.ToLower(strings.TrimSpace(w.st.query[side]))
	model := w.view
	if q == "" {
		if release := model.releaseSearch[side]; release != nil {
			release()
			model.releaseSearch[side] = nil
		}
		return model.sides[side]
	}
	model.query[side].Set(q)
	if model.releaseSearch[side] == nil {
		model.releaseSearch[side] = reactive.RetainView(w.c.graph, model.shownDisabled[side].viewInput())
	}
	return model.shown[side]
}

func (w *TransferW) viewCheck(side int, key string, checked bool) {
	marked := w.view.marked[side]
	if checked {
		marked.Batch(func(batch *Batch[string, struct{}]) { reactive.InsertMissing(batch, key, struct{}{}) })
	} else {
		marked.Remove(key)
	}
}

func (w *TransferW) viewMove(side int) {
	c, model := w.c, w.view
	active := model.active[side]
	n := active.Len(c)
	if n == 0 {
		return
	}
	keys := make([]string, n)
	for i := range keys {
		keys[i] = active.KeyAt(c, i)
	}
	model.target.Batch(func(batch *Batch[string, struct{}]) {
		if side == 1 {
			for _, key := range keys {
				batch.Remove(key)
			}
			return
		}
		for i, key := range keys {
			at := -1
			if w.order == "unshift" {
				at = i
			}
			reactive.InsertMissingAt(batch, at, key, struct{}{})
		}
	})
	model.marked[side].Batch(func(batch *Batch[string, struct{}]) {
		for _, key := range keys {
			batch.Remove(key)
		}
	})
	w.changed = true
	w.c.touch()
}

type transferRows struct {
	view  View[string, TransferItem]
	items []TransferItem
	from  int
	to    int
}

func (r transferRows) len() int { return r.to - r.from }

func (r transferRows) at(c *Context, i int) TransferItem {
	i += r.from
	if r.view != nil {
		key, item := r.view.At(c, i)
		item.Key = key
		return item
	}
	return r.items[i]
}

func (r transferRows) keyAt(c *Context, i int) string {
	if r.view != nil {
		return r.view.KeyAt(c, i+r.from)
	}
	return r.items[i+r.from].Key
}

func (r transferRows) indexOf(c *Context, key string) int {
	if r.view != nil {
		at := r.view.IndexOf(c, key)
		if at >= r.from && at < r.to {
			return at - r.from
		}
		return -1
	}
	if key == "" {
		return -1
	}
	return slices.IndexFunc(r.items[r.from:r.to], func(item TransferItem) bool { return item.Key == key })
}

type transferRowLayout struct {
	virtual, noTab bool
	pos, size      int
}

type transferViewRow struct {
	model            *transferView
	items            View[string, TransferItem]
	key              string
	side             int
	disabled, oneWay bool
	layout           transferRowLayout
}

func drawTransferViewRow(c *Context, p transferViewRow) {
	item, exists := p.items.Get(c, p.key)
	if !exists {
		return
	}
	item.Key = p.key
	n := p.model.widget.item(p.side, item, p.disabled)
	n.aKbd, n.noTab = p.layout.virtual, p.layout.noTab
	if p.layout.size != 0 {
		n.fill(semFunc(func(a *a11y.Node) { a.PosInSet, a.SetSize = p.layout.pos, p.layout.size }))
	}
}

func (w *TransferW) renderTransferRow(r transferRows, i, side int, disabled bool, layout transferRowLayout, receive func(*node, string)) {
	c := w.c
	if r.view == nil {
		item := r.at(c, i)
		keyString(c, item.Key, func() { receive(w.item(side, item, disabled), item.Key) })
		return
	}
	key := r.keyAt(c, i)
	keyString(c, key, func() {
		parent := c.cur
		at := len(parent.kids)
		Comp(c, drawTransferViewRow, transferViewRow{w.view, r.view, key, side, disabled, w.oneWay, layout})
		if at < len(parent.kids) {
			receive(parent.kids[at], key)
		}
	})
}

type transferRenderProps struct {
	model    *transferView
	title    string
	key      string
	disabled bool
}

func transferRenderContent(_ *Context, props transferRenderProps) {
	props.model.render(Option{Label: props.title, Value: props.key, Disabled: props.disabled})
}
