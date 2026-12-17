package ui

import "hash/maphash"

// rowSource separates position reads by a viewport from value reads by its rows.
type rowSource interface {
	len(c *Context) int
	keyAt(c *Context, i int) any
	build(c *Context, i int)
}

type collectionRows[K comparable, V any] struct {
	view View[K, V]
	item func(K, V)
}

func viewRows[K comparable, V any](v View[K, V], item func(K, V)) rowSource {
	return collectionRows[K, V]{v, item}
}

func (r collectionRows[K, V]) len(c *Context) int { return r.view.Len(c) }

func (r collectionRows[K, V]) keyAt(c *Context, i int) any { return r.view.KeyAt(c, i) }

func (r collectionRows[K, V]) build(c *Context, i int) {
	key := r.view.KeyAt(c, i)
	// Comparable hashes the key itself, including its type when K is an
	// interface. A string representation can conflate distinct keys.
	Scope(c, ID(maphash.Comparable(seed, key)), func() {
		if value, ok := r.view.Get(c, key); ok {
			r.item(key, value)
		}
	})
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
