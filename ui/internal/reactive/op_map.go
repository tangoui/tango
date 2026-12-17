package reactive

func newMap[K comparable, V, W any](src ViewInput[K, V], fn func(*Graph, K, V) W) ViewInput[K, W] {
	return newOperator(src, func() transformer[K, V, K, W] {
		var deps keyDependencies[K]
		return transformer[K, V, K, W]{
			clearKeys: deps.clear,
			build: func(g *Graph, in viewReader[K, V], out *opStore[K, W]) {
				rows := make([]opEntry[K, W], in.Len())
				in.Range(0, in.Len(), func(i int, k K, v V) bool {
					rows[i] = opEntry[K, W]{k, evaluateForKey(g, &deps, k, func() W { return fn(g, k, v) })}
					return true
				})
				out.load(rows)
			},
			apply: func(g *Graph, in viewReader[K, V], out *opStore[K, W], edits []Change[K]) {
				value := cacheEditValues(len(edits), func(k K, v V) W {
					return evaluateForKey(g, &deps, k, func() W { return fn(g, k, v) })
				})
				for _, edit := range edits {
					k := edit.Key
					switch edit.Kind {
					case Inserted:
						var mapped W
						// A transient key still occupies a position in the
						// log until the corresponding removal is replayed.
						if v, ok := in.Get(k); ok {
							mapped = value(k, v)
						}
						out.insert(edit.To, k, mapped)
					case Updated:
						if v, ok := in.Get(k); ok {
							out.update(k, value(k, v))
						}
					case Removed:
						if _, ok := in.Get(k); !ok {
							deps.forget(g, k)
						}
						out.remove(k)
					case Moved:
						out.move(k, edit.To)
					}
				}
			},
		}
	})
}

// An edit stream can reference one key repeatedly. Its callback only needs the
// value from the final pinned snapshot, so compute it once for the batch.
func cacheEditValues[K comparable, V, W any](edits int, fn func(K, V) W) func(K, V) W {
	if edits == 1 {
		return fn
	}
	cache := make(map[K]W)
	return func(k K, v V) W {
		if value, ok := cache[k]; ok {
			return value
		}
		value := fn(k, v)
		cache[k] = value
		return value
	}
}
