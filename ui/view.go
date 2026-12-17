package ui

import "github.com/tangoui/tango/ui/internal/reactive"

// View is an ordered, keyed, read-only collection. Read it on the UI thread.
// Reads made during construction register dependencies on the observed
// length, positions, and keys.
type View[K comparable, V any] interface {
	Len(cx *Context) int
	At(cx *Context, i int) (K, V)
	KeyAt(cx *Context, i int) K
	Get(cx *Context, k K) (V, bool)
	IndexOf(cx *Context, k K) int
	Range(cx *Context, from, to int, fn func(i int, k K, v V) bool)
	viewInput() reactive.ViewInput[K, V]
}

type operatorView[K comparable, V any] struct {
	input reactive.ViewInput[K, V]
}

func (v operatorView[K, V]) viewInput() reactive.ViewInput[K, V] { return v.input }

func (v operatorView[K, V]) Len(cx *Context) int {
	cx.checkThread()
	return reactive.ReadLen(cx.graph, v.input)
}
func (v operatorView[K, V]) At(cx *Context, i int) (K, V) {
	cx.checkThread()
	return reactive.ReadAt(cx.graph, v.input, i)
}
func (v operatorView[K, V]) KeyAt(cx *Context, i int) K {
	cx.checkThread()
	return reactive.ReadKeyAt(cx.graph, v.input, i)
}
func (v operatorView[K, V]) Get(cx *Context, k K) (V, bool) {
	cx.checkThread()
	return reactive.ReadKey(cx.graph, v.input, k)
}
func (v operatorView[K, V]) IndexOf(cx *Context, k K) int {
	cx.checkThread()
	return reactive.ReadIndexOf(cx.graph, v.input, k)
}
func (v operatorView[K, V]) Range(cx *Context, from, to int, fn func(int, K, V) bool) {
	cx.checkThread()
	reactive.ReadRange(cx.graph, v.input, from, to, fn)
}
