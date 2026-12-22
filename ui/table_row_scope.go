package ui

import (
	"reflect"
	"slices"
)

// tableRowValueType recognizes values that can be compared with a retained
// copy. References can change in place, including inside a Request result.
func tableRowValueType(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Array:
		return tableRowValueType(t.Elem())
	case reflect.Struct:
		for i := range t.NumField() {
			if !tableRowValueType(t.Field(i).Type) {
				return false
			}
		}
		return true
	case reflect.Pointer, reflect.UnsafePointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
		return false
	default:
		return true
	}
}

type tableRowScopeState struct {
	owner     any
	value     any
	frame     *tblFrame
	data, pos int
	activeCol int
	activeID  ID
	last      bool
}

func (s *tableRowScopeState) equal(next *tableRowScopeState) bool {
	a, b := s.frame, next.frame
	return s.owner == next.owner && s.data == next.data && s.pos == next.pos &&
		s.activeCol == next.activeCol && s.last == next.last && reflect.DeepEqual(s.value, next.value) &&
		a.th == b.th && a.frameID == b.frameID && a.depth == b.depth && a.rtl == b.rtl &&
		a.totalW == b.totalW && a.viewW == b.viewW && a.sx == b.sx &&
		a.rh == b.rh && a.ph == b.ph && a.fs == b.fs && a.lh == b.lh &&
		slices.EqualFunc(a.leaves, b.leaves, func(a, b tblLeaf) bool {
			a.col, b.col = nil, nil
			return a == b
		})
}

func (f *tblFrame) buildScopedRow(pos int, row tblRow, cells []tblCell) {
	c := f.c
	s := c.childScope(c.newID("table-row", row.key))
	entry := c.scopeEntry()
	active := -1
	if f.st.actOn && f.st.actPos == pos {
		active = f.st.actCol
	}
	next := &tableRowScopeState{
		owner: f.t.rowScopeOwner, value: f.t.rowScopeValue(row), frame: f,
		data: row.data, pos: pos, activeCol: active, last: pos == f.n-1,
	}
	old, _ := s.props.(*tableRowScopeState)
	keep := old != nil && !s.obs.Dirty() && s.entry.equal(entry) && old.equal(next)
	oldHost, oldAt := s.host, 0
	if keep {
		oldAt = s.slot.at
	}
	c.mountScope(s, entry)
	s.body = func() {
		previous := f.tips
		f.tips = nil
		c.assembleInline(func() { f.buildRow(pos, row, cells) })
		if active >= 0 {
			next.activeID = f.actID
		}
		f.flushTips()
		f.tips = previous
	}
	s.props = next
	if keep {
		next.activeID = old.activeID
		s.retainOutput(c, oldHost, s.slot.at-oldAt)
		s.log.replay(c)
		if next.activeID != 0 {
			f.actID = next.activeID
		}
		return
	}
	s.inline = true
	s.obs.Run()
}
