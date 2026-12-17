package reactive

import (
	"cmp"
	"slices"
)

type viewOrder[K comparable] interface {
	Len() int
	KeyAt(int) K
	IndexOf(K) int
}

type viewDeps[K comparable] struct {
	graph                  *Graph
	onIdle                 func()
	length, changes, order *node
	keys                   map[K]keyReader
	positions              []positionReader[K]
	indexes                map[K]*node
	ranked                 []rankReader[K]
}

type keyReader struct {
	dep     *node
	present bool
}

type positionReader[K comparable] struct {
	at      int
	key     K
	present bool
	dep     *node
}

type rankReader[K comparable] struct {
	key K
	at  int
}

func (m *viewDeps[K]) empty() bool {
	return m.length == nil && m.changes == nil && m.order == nil && len(m.keys) == 0 && len(m.positions) == 0 && len(m.indexes) == 0
}

func (m *viewDeps[K]) checkIdle() {
	if m.onIdle != nil && m.empty() {
		m.onIdle()
	}
}

func (m *viewDeps[K]) track(view viewOrder[K], kind readKind, k K, at int) {
	if m.graph.trackingDepth() == 0 {
		return
	}
	switch kind {
	case readLength:
		m.trackSingleton(&m.length)
	case readChanges:
		m.trackSingleton(&m.changes)
	case readOrder:
		m.trackSingleton(&m.order)
	case readValue:
		m.trackKey(k, at >= 0)
	case readPosition:
		m.trackPosition(view, at)
	case readIndex:
		m.trackIndex(view, k, at)
	}
}

func (m *viewDeps[K]) refreshPosition(view viewOrder[K], r *positionReader[K], force bool) {
	var key K
	present := r.at < view.Len()
	if present {
		key = view.KeyAt(r.at)
	}
	if force || r.present != present || (present && r.key != key) {
		m.dirty(r.dep)
	}
	r.key, r.present = key, present
}

func (m *viewDeps[K]) trackSingleton(slot **node) {
	if *slot == nil {
		*slot = &node{onUnobserved: func() { *slot = nil; m.checkIdle() }}
	}
	m.graph.track(*slot)
}

func (m *viewDeps[K]) trackKey(k K, present bool) {
	reader, ok := m.keys[k]
	if !ok {
		if m.keys == nil {
			m.keys = make(map[K]keyReader)
		}
		reader = keyReader{present: present, dep: &node{onUnobserved: func() {
			delete(m.keys, k)
			m.checkIdle()
		}}}
		m.keys[k] = reader
	}
	m.graph.track(reader.dep)
}

func (m *viewDeps[K]) positionOffset(at int) int {
	i, _ := slices.BinarySearchFunc(m.positions, at, func(reader positionReader[K], at int) int { return cmp.Compare(reader.at, at) })
	return i
}

func (m *viewDeps[K]) trackPosition(view viewOrder[K], at int) {
	i := m.positionOffset(at)
	if i == len(m.positions) || m.positions[i].at != at {
		dep := &node{onUnobserved: func() { i := m.positionOffset(at); m.positions = slices.Delete(m.positions, i, i+1); m.checkIdle() }}
		m.positions = slices.Insert(m.positions, i, positionReader[K]{at: at, key: view.KeyAt(at), present: true, dep: dep})
	}
	m.graph.track(m.positions[i].dep)
}

func (m *viewDeps[K]) rankOffset(at int) int {
	i, _ := slices.BinarySearchFunc(m.ranked, at, func(reader rankReader[K], at int) int { return cmp.Compare(reader.at, at) })
	return i
}

func (m *viewDeps[K]) trackIndex(view viewOrder[K], k K, at int) {
	dep := m.indexes[k]
	if dep == nil {
		if m.indexes == nil {
			m.indexes = make(map[K]*node)
		}
		dep = &node{onUnobserved: func() {
			delete(m.indexes, k)
			if at := view.IndexOf(k); at >= 0 {
				i := m.rankOffset(at)
				m.ranked = slices.Delete(m.ranked, i, i+1)
			}
			m.checkIdle()
		}}
		m.indexes[k] = dep
		if at >= 0 {
			m.ranked = slices.Insert(m.ranked, m.rankOffset(at), rankReader[K]{k, at})
		}
	}
	m.graph.track(dep)
}

func (m *viewDeps[K]) dirty(dep *node) {
	if dep != nil {
		dep.version++
		m.graph.markChanged(dep)
	}
}

func (m *viewDeps[K]) invalidateAll(view viewOrder[K]) {
	m.dirty(m.length)
	m.dirty(m.order)
	for k, reader := range m.keys {
		reader.present = view.IndexOf(k) >= 0
		m.keys[k] = reader
		m.dirty(reader.dep)
	}
	for i := range m.positions {
		m.refreshPosition(view, &m.positions[i], true)
	}
	clear(m.ranked)
	m.ranked = m.ranked[:0]
	for k, dep := range m.indexes {
		m.dirty(dep)
		if at := view.IndexOf(k); at >= 0 {
			m.ranked = append(m.ranked, rankReader[K]{k, at})
		}
	}
	m.sortRanks()
}

func (m *viewDeps[K]) sortRanks() {
	slices.SortFunc(m.ranked, func(a, b rankReader[K]) int { return cmp.Compare(a.at, b.at) })
}

func (m *viewDeps[K]) invalidateChanges(view viewOrder[K], changes []Change[K], oldContains func(K) bool) {
	const end = int(^uint(0) >> 1)
	lo, hi := end, -1
	for _, c := range changes {
		switch c.Kind {
		case Inserted:
			lo = min(lo, c.To)
			hi = end
		case Removed:
			lo = min(lo, c.From)
			hi = end
		case Moved:
			lo = min(lo, c.From, c.To)
			hi = max(hi, c.From, c.To)
			continue
		}
		if reader, watching := m.keys[c.Key]; watching {
			present := c.Kind != Removed
			if len(changes) != 1 {
				present = view.IndexOf(c.Key) >= 0
			}
			if reader.present || present {
				m.dirty(reader.dep)
			}
			// Update presence after processing all edits, so a key removed
			// then reinserted shares the same starting presence throughout.
			if len(changes) == 1 {
				reader.present = present
				m.keys[c.Key] = reader
			}
		}
	}
	if len(changes) > 1 {
		for _, c := range changes {
			if reader, watching := m.keys[c.Key]; watching && c.Kind != Moved {
				reader.present = view.IndexOf(c.Key) >= 0
				m.keys[c.Key] = reader
			}
		}
	}

	if hi < lo {
		return
	}
	m.dirty(m.order)
	for i := m.positionOffset(lo); i < len(m.positions) && m.positions[i].at <= hi; i++ {
		m.refreshPosition(view, &m.positions[i], false)
	}
	if len(m.indexes) != 0 {
		m.invalidateRanks(view, lo, hi, changes, oldContains)
	}
}

func (m *viewDeps[K]) invalidateRanks(view viewOrder[K], lo, hi int, changes []Change[K], oldContains func(K) bool) {
	start := m.rankOffset(lo)
	stop := start
	for stop < len(m.ranked) && m.ranked[stop].at <= hi {
		stop++
	}
	changed := false
	write := start
	for _, r := range m.ranked[start:stop] {
		at := view.IndexOf(r.key)
		if at != r.at {
			m.dirty(m.indexes[r.key])
			changed = true
		}
		if at >= 0 {
			r.at = at
			m.ranked[write] = r
			write++
		}
	}
	m.ranked = slices.Delete(m.ranked, write, stop)
	for _, change := range changes {
		if change.Kind != Inserted || m.indexes[change.Key] == nil || (oldContains != nil && oldContains(change.Key)) {
			continue
		}
		if at := view.IndexOf(change.Key); at >= 0 {
			// A batch may remove and reinsert the same key before publication.
			if changed {
				slices.SortFunc(m.ranked[start:write], func(a, b rankReader[K]) int { return cmp.Compare(a.at, b.at) })
			}
			i := m.rankOffset(at)
			if i == len(m.ranked) || m.ranked[i].at != at {
				m.dirty(m.indexes[change.Key])
				m.ranked = slices.Insert(m.ranked, i, rankReader[K]{change.Key, at})
			}
			changed = false
		}
	}
	if changed {
		slices.SortFunc(m.ranked[start:write], func(a, b rankReader[K]) int { return cmp.Compare(a.at, b.at) })
	}
}
