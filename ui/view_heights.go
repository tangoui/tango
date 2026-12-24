package ui

type viewHeights struct {
	index    heightIndex
	changes  rowChanges
	measured map[any]float32
	estimate float32
}

func (h *viewHeights) sync(c *Context, id ID, rows collectionRowSource, n int, estimate float32) {
	rebuild := h.changes.update(c, id, rows, true, func(edit Change[any]) {
		switch edit.Kind {
		case Inserted:
			h.index.insert(edit.To, edit.Key, estimate)
		case Removed:
			h.index.remove(edit.From)
			delete(h.measured, edit.Key)
		case Moved:
			height := h.index.valueAt(edit.From)
			h.index.remove(edit.From)
			h.index.insert(edit.To, edit.Key, height)
		}
	})
	if rebuild || estimate != h.estimate {
		previous := h.measured
		h.measured = nil
		h.index.reset(n, func(i int) float32 {
			if len(previous) != 0 {
				key := rows.scanKeyAt(c, i)
				if height, ok := previous[key]; ok {
					if h.measured == nil {
						h.measured = make(map[any]float32)
					}
					h.measured[key] = height
					return height
				}
			}
			return estimate
		})
		h.estimate = estimate
	}
}

func (h *viewHeights) measure(c *Context, rows collectionRowSource, key any, height float32) bool {
	if old, ok := h.measured[key]; ok && old == height {
		return false
	}
	at := rows.indexOf(c, key)
	if at < 0 {
		return false
	}
	if h.measured == nil {
		h.measured = make(map[any]float32)
	}
	h.measured[key] = height
	h.index.set(key, at, height)
	return true
}
