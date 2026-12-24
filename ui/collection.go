package ui

import (
	"slices"

	"github.com/tangoui/tango/ui/internal/reactive"
)

// Entry pairs a collection key with its value.
type Entry[K comparable, V any] struct {
	Key K
	Val V
}

// ChangeKind identifies the kind of an ordered collection edit.
type ChangeKind = reactive.ChangeKind

const (
	Inserted = reactive.Inserted
	Updated  = reactive.Updated
	Removed  = reactive.Removed
	Moved    = reactive.Moved
	Reset    = reactive.Reset
)

// Change describes an edit relative to earlier changes in the same stream.
type Change[K comparable] = reactive.Change[K]

// Batch provides edits during Collection.Batch. It is valid only for the
// duration of the callback, on the goroutine that invoked it.
type Batch[K comparable, V any] = reactive.CollectionBatch[K, V]

// Collection holds ordered, uniquely keyed reactive state. Writes are safe
// from any goroutine. Reads other than Peek use the window's current version
// and must run on its UI thread. Use NewCollection to construct a collection.
type Collection[K comparable, V any] struct {
	src *reactive.CollectionSource[K, V]
}

// NewCollection creates a collection with the given entries in order.
func NewCollection[K comparable, V any](items ...Entry[K, V]) *Collection[K, V] {
	return newCollectionFromOwnedEntries(slices.Clone(items))
}

// newCollectionFromOwnedEntries takes ownership of the entries' backing array.
func newCollectionFromOwnedEntries[K comparable, V any](items []Entry[K, V]) *Collection[K, V] {
	return &Collection[K, V]{src: reactive.NewCollectionFromSlice(len(items), func(i int) (K, V) {
		item := items[i]
		return item.Key, item.Val
	})}
}

// Insert adds a new key at at. Use -1 to append. A duplicate key panics.
func (c *Collection[K, V]) Insert(at int, k K, v V) { c.src.Insert(at, k, v) }

// Update replaces the value at an existing key. A missing key panics.
func (c *Collection[K, V]) Update(k K, v V) { c.src.Update(k, v) }

// Patch derives a new value for an existing key from its latest value.
// The callback runs under the collection lock and must not access sources.
func (c *Collection[K, V]) Patch(k K, f func(V) V) { c.src.Patch(k, f) }

// Remove deletes a key if it exists.
func (c *Collection[K, V]) Remove(k K) { c.src.Remove(k) }

// Move relocates an existing key to its final position to.
func (c *Collection[K, V]) Move(k K, to int) { c.src.Move(k, to) }

// Reset replaces the whole collection with the given entries in order.
func (c *Collection[K, V]) Reset(items []Entry[K, V]) {
	items = slices.Clone(items)
	c.src.ResetFromSlice(len(items), func(i int) (K, V) {
		item := items[i]
		return item.Key, item.Val
	})
}

// Batch publishes the callback's edits as one version. The callback runs
// under the collection lock and must not access other sources.
func (c *Collection[K, V]) Batch(f func(*Batch[K, V])) { c.src.Batch(f) }

// Peek copies the latest entries in order. Values are copied shallowly.
func (c *Collection[K, V]) Peek() []Entry[K, V] {
	snapshot := c.src.Latest()
	entries := make([]Entry[K, V], snapshot.Len())
	snapshot.Range(0, len(entries), func(i int, k K, v V) bool { entries[i] = Entry[K, V]{k, v}; return true })
	return entries
}

// Len reads the number of entries and tracks it during construction.
func (c *Collection[K, V]) Len(cx *Context) int {
	cx.checkThread()
	if cx.running || cx.graph.InOperatorCallback() {
		return c.src.ReadLen(cx.graph)
	}
	return c.src.View(cx.graph).Len()
}

// At reads the entry at i and tracks its position and value during construction.
func (c *Collection[K, V]) At(cx *Context, i int) (K, V) {
	cx.checkThread()
	if cx.running || cx.graph.InOperatorCallback() {
		return c.src.ReadAt(cx.graph, i)
	}
	return c.src.View(cx.graph).At(i)
}

// KeyAt reads the key at i and tracks its position during construction.
func (c *Collection[K, V]) KeyAt(cx *Context, i int) K {
	cx.checkThread()
	if cx.running || cx.graph.InOperatorCallback() {
		return c.src.ReadKeyAt(cx.graph, i)
	}
	return c.src.View(cx.graph).KeyAt(i)
}

// Get reads a key's value and tracks its value and presence during construction.
func (c *Collection[K, V]) Get(cx *Context, k K) (V, bool) {
	cx.checkThread()
	if cx.running || cx.graph.InOperatorCallback() {
		return c.src.ReadKey(cx.graph, k)
	}
	return c.src.View(cx.graph).Get(k)
}

// IndexOf reads a key's position, or -1 if absent, and tracks it during construction.
func (c *Collection[K, V]) IndexOf(cx *Context, k K) int {
	cx.checkThread()
	if cx.running || cx.graph.InOperatorCallback() {
		return c.src.ReadIndexOf(cx.graph, k)
	}
	return c.src.View(cx.graph).IndexOf(k)
}

// Range visits [from, to) in order until fn returns false. Each visited entry
// is tracked like At during construction.
func (c *Collection[K, V]) Range(cx *Context, from, to int, fn func(int, K, V) bool) {
	cx.checkThread()
	if cx.running || cx.graph.InOperatorCallback() {
		c.src.ReadRange(cx.graph, from, to, fn)
		return
	}
	c.src.View(cx.graph).Range(from, to, fn)
}

func (c *Collection[K, V]) viewInput() reactive.ViewInput[K, V] { return c.src }
