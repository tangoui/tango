package ui

type widgetSliceReads struct {
	pass    uint64
	bySlice map[widgetSliceKey]widgetSliceVersion
}

type widgetSliceKey struct {
	first any
	n     int
}

type widgetSliceVersion struct {
	source  any
	version uint64
}

func isWidgetSlice(value any) bool {
	switch value.(type) {
	case []TreeNode, []TreeSelectNode, []TransferItem, []Option, []CommandItem, []CascaderOption:
		return true
	}
	return false
}

func widgetSliceOf(value any) widgetSliceKey {
	switch seq := value.(type) {
	case []TreeNode:
		if len(seq) != 0 {
			return widgetSliceKey{&seq[0], len(seq)}
		}
	case []CommandItem:
		if len(seq) != 0 {
			return widgetSliceKey{&seq[0], len(seq)}
		}
	case []CascaderOption:
		if len(seq) != 0 {
			return widgetSliceKey{&seq[0], len(seq)}
		}
	case []Option:
		if len(seq) != 0 {
			return widgetSliceKey{&seq[0], len(seq)}
		}
	case []TransferItem:
		if len(seq) != 0 {
			return widgetSliceKey{&seq[0], len(seq)}
		}
	case []TreeSelectNode:
		if len(seq) != 0 {
			return widgetSliceKey{&seq[0], len(seq)}
		}
	}
	return widgetSliceKey{}
}

func (c *Context) recordWidgetSlice(value, source any, version uint64) {
	key := widgetSliceOf(value)
	if key.n == 0 {
		return
	}
	if c.widgetSlices.pass != c.pass {
		clear(c.widgetSlices.bySlice)
		c.widgetSlices.pass = c.pass
	}
	if c.widgetSlices.bySlice == nil {
		c.widgetSlices.bySlice = make(map[widgetSliceKey]widgetSliceVersion)
	}
	c.widgetSlices.bySlice[key] = widgetSliceVersion{source, version}
}

func (c *Context) widgetSliceVersion(value any) widgetSliceVersion {
	if c.widgetSlices.pass != c.pass {
		return widgetSliceVersion{}
	}
	return c.widgetSlices.bySlice[widgetSliceOf(value)]
}

// optionSliceVersion shares cached scans when a signal supplied the data.
// A bare slice is reconsidered in each construction pass.
func (c *Context) optionSliceVersion(options any) widgetSliceVersion {
	stamp := c.widgetSliceVersion(options)
	if stamp.source == nil {
		stamp.version = c.pass
	}
	return stamp
}
