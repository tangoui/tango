package reactive

func Filter[K comparable, V any](src ViewInput[K, V], pred func(*Graph, K, V) bool) ViewInput[K, V] {
	return newFilter(src, pred)
}

func Map[K comparable, V, W any](src ViewInput[K, V], fn func(*Graph, K, V) W) ViewInput[K, W] {
	return newMap(src, fn)
}

func Sort[K comparable, V any](src ViewInput[K, V], cmp func(*Graph, K, V, K, V) int) ViewInput[K, V] {
	return newSort(src, func(g *Graph, a, b opEntry[K, V]) int { return cmp(g, a.key, a.val, b.key, b.val) })
}

func GroupBy[K comparable, V any, G comparable, W any](src ViewInput[K, V], key func(K, V) G, cmp func(G, G) int, value func(G, ViewInput[K, V]) W) ViewInput[G, W] {
	return newGroupBy(src, key, cmp, value)
}

type ChildTree[K comparable, V any] = childTree[K, V]

func Children[K comparable, V any](src ViewInput[K, V], parent func(K, V) (K, bool), report func(*Graph)) *ChildTree[K, V] {
	return newChildren(src, parent, report)
}

type FlatRow[K comparable, V any] = flatRow[K, V]

func Flatten[K comparable, V any](tree *ChildTree[K, V], expanded *CollectionSource[K, struct{}]) ViewInput[K, FlatRow[K, V]] {
	return newFlatten(tree, expanded)
}
