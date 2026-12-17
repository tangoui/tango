package ui

import (
	"cmp"
	"weak"

	"github.com/tangoui/tango/ui/internal/reactive"
)

func operatorContext(g *reactive.Graph) *Context {
	cx, _ := graphContexts.Load(weak.Make(g))
	return cx.(weak.Pointer[Context]).Value()
}

// Filter retains the rows for which pred returns true, in source order.
// Create it outside construction. Signal dependencies read by pred
// invalidate the whole result when they change.
func Filter[K comparable, V any](src View[K, V], pred func(cx *Context, k K, v V) bool) View[K, V] {
	checkOperatorConstruction("Filter")
	return operatorView[K, V]{reactive.Filter(src.viewInput(), func(g *reactive.Graph, k K, v V) bool {
		return pred(operatorContext(g), k, v)
	})}
}

// Map caches fn's result for each key, preserving source order.
// Create it outside construction. Signal dependencies read by fn
// invalidate the whole result when they change.
func Map[K comparable, V, W any](src View[K, V], fn func(cx *Context, k K, v V) W) View[K, W] {
	checkOperatorConstruction("Map")
	return operatorView[K, W]{reactive.Map(src.viewInput(), func(g *reactive.Graph, k K, v V) W {
		return fn(operatorContext(g), k, v)
	})}
}

// Sort orders rows using compare. Ties preserve source order.
// Create it outside construction. Signal dependencies read by compare
// trigger a full sort when they change.
func Sort[K comparable, V any](src View[K, V], compare func(cx *Context, a, b Entry[K, V]) int) View[K, V] {
	checkOperatorConstruction("Sort")
	return operatorView[K, V]{reactive.Sort(src.viewInput(), func(g *reactive.Graph, ak K, av V, bk K, bv V) int {
		return compare(operatorContext(g), Entry[K, V]{ak, av}, Entry[K, V]{bk, bv})
	})}
}

// Group holds a group key and its members in source order.
type Group[G comparable, K comparable, V any] struct {
	Key   G
	Items View[K, V]
}

// GroupBy groups the source by key and orders groups using compare. Groups
// with equal comparison results follow the order of their first source rows.
// Create it outside construction.
func GroupBy[K comparable, V any, G comparable](src View[K, V], key func(k K, v V) G, compare func(a, b G) int) View[G, Group[G, K, V]] {
	checkOperatorConstruction("GroupBy")
	return groupBy(src, key, compare)
}

// GroupByOrdered groups the source by key and orders groups by ascending key.
// Create it outside construction.
func GroupByOrdered[K comparable, V any, G cmp.Ordered](src View[K, V], key func(k K, v V) G) View[G, Group[G, K, V]] {
	checkOperatorConstruction("GroupByOrdered")
	return groupBy(src, key, cmp.Compare[G])
}

func groupBy[K comparable, V any, G comparable](src View[K, V], key func(K, V) G, compare func(G, G) int) View[G, Group[G, K, V]] {
	return operatorView[G, Group[G, K, V]]{reactive.GroupBy(src.viewInput(), key, compare, func(k G, items reactive.ViewInput[K, V]) Group[G, K, V] {
		return Group[G, K, V]{Key: k, Items: operatorView[K, V]{items}}
	})}
}

// TreeView exposes the roots and ordered child views of a keyed tree.
type TreeView[K comparable, V any] interface {
	Roots() View[K, V]
	ChildrenOf(k K) View[K, V]
}

type operatorTree[K comparable, V any] struct {
	tree   *reactive.ChildTree[K, V]
	source View[K, V]
}

func (t operatorTree[K, V]) Roots() View[K, V] {
	return operatorView[K, V]{t.tree.Roots()}
}

func (t operatorTree[K, V]) ChildrenOf(k K) View[K, V] {
	return operatorView[K, V]{t.tree.ChildrenOf(k)}
}

// Children derives a tree from the given parent keys. A false result, a
// missing parent or a cycle makes the affected node a root. Create it
// outside construction.
func Children[K comparable, V any](src View[K, V], parent func(k K, v V) (K, bool)) TreeView[K, V] {
	checkOperatorConstruction("Children")
	return childrenView(src, parent)
}

func childrenView[K comparable, V any](src View[K, V], parent func(K, V) (K, bool)) operatorTree[K, V] {
	return operatorTree[K, V]{reactive.Children(src.viewInput(), parent, reportOperatorCycle), src}
}

// FlatRow is a visible tree row. Roots have depth zero.
type FlatRow[K comparable, V any] = reactive.FlatRow[K, V]

// Flatten lists visible rows in depth-first order. A row is visible when
// every ancestor is in expanded. Trees returned by Children support
// incremental updates. Create the view outside construction.
func Flatten[K comparable, V any](tree TreeView[K, V], expanded *Collection[K, struct{}]) View[K, FlatRow[K, V]] {
	checkOperatorConstruction("Flatten")
	return flattenView(tree, expanded)
}

func flattenView[K comparable, V any](tree TreeView[K, V], expanded *Collection[K, struct{}]) View[K, FlatRow[K, V]] {
	if t, ok := tree.(operatorTree[K, V]); ok {
		return operatorView[K, FlatRow[K, V]]{reactive.Flatten(t.tree, expanded.src)}
	}
	return operatorView[K, FlatRow[K, V]]{reactive.FlattenViews(
		tree.Roots().viewInput(),
		func(k K) reactive.ViewInput[K, V] {
			if children := tree.ChildrenOf(k); children != nil {
				return children.viewInput()
			}
			return nil
		},
		expanded.src,
	)}
}

// Count returns the number of rows in src. Create it outside construction.
func Count[K comparable, V any](src View[K, V]) *Computed[int] {
	checkOperatorConstruction("Count")
	return &Computed[int]{value: reactive.Count(src.viewInput())}
}

// Sum returns the sum of f's results over src. Create it outside construction.
func Sum[K comparable, V any, N int | int64 | float64](src View[K, V], f func(k K, v V) N) *Computed[N] {
	checkOperatorConstruction("Sum")
	return &Computed[N]{value: reactive.Sum(src.viewInput(), f)}
}
