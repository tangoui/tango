package ui

import (
	"hash/maphash"
	"strconv"

	"github.com/tangoui/tango/ui/internal/reactive"
)

// rowSource separates position reads by a viewport from value reads by its rows.
type rowSource interface {
	len(c *Context) int
	keyAt(c *Context, i int) any
	build(c *Context, i int)
}

type collectionRowSource interface {
	rowSource
	indexOf(c *Context, key any) int
	// scanKeyAt is keyAt for full scans by consumers that hold a cursor.
	scanKeyAt(c *Context, i int) any
	buildKey(c *Context, key any)
	withValue(c *Context, key any, fn func(any))
	input() any
	open(c *Context) rowCursor
}

type collectionRows[K comparable, V any] struct {
	view View[K, V]
	item func(K, V)
}

func viewRows[K comparable, V any](v View[K, V], item func(K, V)) collectionRowSource {
	return &collectionRows[K, V]{v, item}
}

func (r *collectionRows[K, V]) len(c *Context) int { return r.view.Len(c) }

func (r *collectionRows[K, V]) keyAt(c *Context, i int) any { return r.view.KeyAt(c, i) }

func (r *collectionRows[K, V]) scanKeyAt(c *Context, i int) any {
	return reactive.ScanKeyAt(c.graph, r.view.viewInput(), i)
}

type collectionRow[K comparable, V any] struct {
	rows *collectionRows[K, V]
	key  K
}

func drawCollectionRow[K comparable, V any](c *Context, row collectionRow[K, V]) {
	if value, ok := row.rows.view.Get(c, row.key); ok {
		row.rows.item(row.key, value)
	}
}

func (r *collectionRows[K, V]) build(c *Context, i int) {
	r.buildRow(c, r.view.KeyAt(c, i))
}

func (r *collectionRows[K, V]) buildKey(c *Context, key any) {
	var k K
	if key != nil {
		k = key.(K)
	}
	r.buildRow(c, k)
}

func (r *collectionRows[K, V]) buildRow(c *Context, key K) {
	// Comparable also hashes the dynamic type when K is an interface.
	id := ID(maphash.Comparable(seed, key))
	withRowIdentity(c, id, func() {
		Comp(c, drawCollectionRow[K, V], collectionRow[K, V]{r, key})
	})
}

func withRowIdentity(c *Context, id ID, fn func()) {
	old := c.scope
	c.scope = hashID(old, "view-row", id)
	fn()
	c.scope = old
}

func (r *collectionRows[K, V]) indexOf(c *Context, key any) int {
	if key == nil {
		var empty K
		if any(empty) == nil {
			return r.view.IndexOf(c, empty)
		}
	}
	if k, ok := key.(K); ok {
		return r.view.IndexOf(c, k)
	}
	return -1
}

func (r *collectionRows[K, V]) withValue(c *Context, key any, fn func(any)) {
	var k K
	if key != nil {
		k = key.(K)
	}
	if value, ok := r.view.Get(c, k); ok {
		fn(value)
	}
}

func (r *collectionRows[K, V]) input() any { return r.view.viewInput() }

type rowCursor struct {
	next  func(orderOnly bool, apply func(Change[any])) bool
	close func()
}

func (r *collectionRows[K, V]) open(c *Context) rowCursor {
	cursor := reactive.OpenCursor(c.graph, r.view.viewInput())
	return rowCursor{close: cursor.Close, next: func(orderOnly bool, apply func(Change[any])) bool {
		var edits []Change[K]
		var reset bool
		if orderOnly {
			edits, reset = cursor.NextOrder()
		} else {
			edits, reset = cursor.Next()
		}
		for _, edit := range edits {
			if edit.Kind == Reset {
				return true
			}
		}
		if !reset {
			for _, edit := range edits {
				if !orderOnly || edit.Kind != Updated {
					apply(Change[any]{Kind: edit.Kind, Key: edit.Key, From: edit.From, To: edit.To})
				}
			}
		}
		return reset
	}}
}

type rowChanges struct {
	input  any
	cursor rowCursor
}

// update reports whether the consumer should initialize from the current view.
func (r *rowChanges) update(c *Context, id ID, rows collectionRowSource, orderOnly bool, apply func(Change[any])) bool {
	input := rows.input()
	fresh := r.input != input
	if fresh {
		if r.cursor.close != nil {
			r.cursor.close()
		}
		r.input, r.cursor = input, rows.open(c)
		c.states[id].close = r.cursor.close
	}
	return r.cursor.next(orderOnly, apply) || fresh
}

type indexedRows struct {
	n    int
	key  func(int) string
	item func(int)
}

func indexRows(n int, key func(int) string, item func(int)) rowSource {
	return indexedRows{n, key, item}
}

func (r indexedRows) len(*Context) int { return r.n }

func (r indexedRows) keyAt(_ *Context, i int) any {
	if r.key != nil {
		return r.key(i)
	}
	return i
}

func (r indexedRows) build(c *Context, i int) {
	Scope(c, r.keyAt(c, i), func() { r.item(i) })
}

func tableViewKey[K comparable](k K) string {
	if key, ok := any(k).(string); ok {
		return key
	}
	return strconv.FormatUint(maphash.Comparable(seed, k), 16)
}
