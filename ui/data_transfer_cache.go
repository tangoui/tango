package ui

import (
	"slices"
	"strings"
)

type tfDataKey struct {
	first      *TransferItem
	n, version int
}

type tfCounts struct {
	total, enabled int
}

func (c tfCounts) add(it TransferItem) tfCounts {
	c.total++
	if !it.Disabled {
		c.enabled++
	}
	return c
}

type tfKeyItems struct {
	first  int
	more   []int
	counts tfCounts
}

type tfFilterCache struct {
	query   string
	items   []TransferItem
	counts  map[string]tfCounts
	enabled int
}

type tfDataCache struct {
	key     tfDataKey
	items   []TransferItem
	keys    map[string]tfKeyItems
	enabled int

	grouped     bool
	order       string
	target      []string
	members     map[string]bool
	groups      [2][]TransferItem
	leftBuf     []TransferItem
	rightCounts map[string]tfCounts
	sideEnabled [2]int
	filtered    [2]tfFilterCache
}

// DataVersion caches the items' key index, duplicate and enabled counts,
// source and target lists, and search matches. An in-place change to Key,
// Title or Disabled takes effect after v changes. A new items slice
// (identity or length) also refreshes the cache. The bound target keys,
// target order, queries, checked keys, widget Disabled and Render are read
// each frame. TreeSource continues to derive its items from the live tree.
// The cache keeps the previous items slice reachable until it is replaced
// or the cached state is dropped.
func (w *TransferW) DataVersion(v int) *TransferW { w.version, w.verSet = v, true; return w }

func (w *TransferW) cached() bool { return w.verSet && w.tree == nil }

func (w *TransferW) syncData() *tfDataCache {
	key := tfDataKey{n: len(w.items), version: w.version}
	if key.n > 0 {
		key.first = &w.items[0]
	}
	if data := w.st.data; data != nil && data.key == key {
		return data
	}
	data := &tfDataCache{key: key, items: slices.Clone(w.items), keys: make(map[string]tfKeyItems, key.n)}
	for i, it := range data.items {
		entry := data.keys[it.Key]
		if entry.counts.total == 0 {
			entry.first = i
		} else {
			entry.more = append(entry.more, i)
		}
		entry.counts = entry.counts.add(it)
		data.keys[it.Key] = entry
		if !it.Disabled {
			data.enabled++
		}
	}
	w.st.data = data
	return data
}

func (w *TransferW) syncGroups() *tfDataCache {
	d := w.syncData()
	target := w.target.Get(w.c)
	if d.grouped && d.order == w.order && slices.Equal(d.target, target) {
		return d
	}
	d.grouped, d.order = true, w.order
	d.target = append(d.target[:0], target...)
	clear(d.members)
	clear(d.rightCounts)
	clear(d.groups[1])
	d.groups[1] = d.groups[1][:0]
	d.filtered = [2]tfFilterCache{}
	d.sideEnabled = [2]int{d.enabled, 0}
	if len(target) == 0 {
		d.groups[0] = d.items
		return d
	}
	if d.members == nil {
		d.members = make(map[string]bool, len(target))
		d.rightCounts = make(map[string]tfCounts, len(target))
	}
	var excluded []int
	for _, key := range target {
		entry, ok := d.keys[key]
		if !ok || d.members[key] {
			continue
		}
		d.members[key] = true
		d.sideEnabled[0] -= entry.counts.enabled
		excluded = append(excluded, entry.first)
		excluded = append(excluded, entry.more...)
		if w.order != "original" {
			d.groups[1] = append(d.groups[1], d.items[entry.first])
		}
	}
	slices.Sort(excluded)
	if w.order == "original" {
		for _, i := range excluded {
			d.groups[1] = append(d.groups[1], d.items[i])
		}
	}
	for _, it := range d.groups[1] {
		d.rightCounts[it.Key] = d.rightCounts[it.Key].add(it)
		if !it.Disabled {
			d.sideEnabled[1]++
		}
	}
	// Trimming a prefix or suffix leaves the source as a view of the snapshot.
	start, end := 0, len(d.items)
	for len(excluded) > 0 && excluded[0] == start {
		start++
		excluded = excluded[1:]
	}
	for len(excluded) > 0 && excluded[len(excluded)-1] == end-1 {
		end--
		excluded = excluded[:len(excluded)-1]
	}
	if len(excluded) == 0 {
		d.groups[0] = d.items[start:end]
		return d
	}
	out := slices.Grow(d.leftBuf[:0], end-start-len(excluded))
	for _, i := range excluded {
		out = append(out, d.items[start:i]...)
		start = i + 1
	}
	out = append(out, d.items[start:end]...)
	if len(out) < len(d.leftBuf) {
		clear(d.leftBuf[len(out):])
	}
	d.leftBuf, d.groups[0] = out, out
	return d
}

func (d *tfDataCache) counts(side int, key string) tfCounts {
	if side == 1 {
		return d.rightCounts[key]
	}
	if d.members[key] {
		return tfCounts{}
	}
	return d.keys[key].counts
}

func (w *TransferW) cachedList(side int, query string) []TransferItem {
	d := w.syncGroups()
	items := d.groups[side]
	if query == "" {
		return items
	}
	f := &d.filtered[side]
	if f.query != query {
		*f = tfFilterCache{query: query, counts: map[string]tfCounts{}}
		for _, it := range items {
			if strings.Contains(strings.ToLower(it.Title), query) {
				f.items = append(f.items, it)
				f.counts[it.Key] = f.counts[it.Key].add(it)
				if !it.Disabled {
					f.enabled++
				}
			}
		}
	}
	return f.items
}

func (w *TransferW) cachedHeader(side int) (checked, total int, enabled, allChecked bool) {
	d := w.st.data // listBox has synced grouping and search for this side
	f := &d.filtered[side]
	filtered := strings.TrimSpace(w.st.query[side]) != ""
	n := d.sideEnabled[side]
	if filtered {
		n = f.enabled
	}
	for key, on := range w.st.checked[side] {
		if !on {
			continue
		}
		counts := d.counts(side, key)
		total += counts.total
		if filtered {
			counts = f.counts[key]
		}
		checked += counts.enabled
	}
	return checked, total, n > 0, checked == n
}
