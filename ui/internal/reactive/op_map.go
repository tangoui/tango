package reactive

func newMap[K comparable, V, W any](src ViewInput[K, V], fn func(*Graph, K, V) W) ViewInput[K, W] {
	if source, ok := src.(*CollectionSource[K, V]); ok {
		return newMapProjection(source, fn)
	}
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

// mapProjection shares the source's pinned order. Only mapped values are
// window-local. The key cache also permits constant-time value edits.
type mapProjection[K comparable, V, W any] struct {
	in     Snapshot[K, V]
	values map[K]W
}

func (v *mapProjection[K, V, W]) Len() int        { return v.in.Len() }
func (v *mapProjection[K, V, W]) KeyAt(at int) K  { return v.in.KeyAt(at) }
func (v *mapProjection[K, V, W]) IndexOf(k K) int { return v.in.IndexOf(k) }
func (v *mapProjection[K, V, W]) At(at int) (K, W) {
	k := v.in.KeyAt(at)
	return k, v.values[k]
}
func (v *mapProjection[K, V, W]) Get(k K) (W, bool) {
	val, ok := v.values[k]
	return val, ok
}
func (v *mapProjection[K, V, W]) Range(from, to int, fn func(int, K, W) bool) {
	v.in.Range(from, to, func(i int, k K, _ V) bool {
		return fn(i, k, v.values[k])
	})
}

func newMapProjection[K comparable, V, W any](src *CollectionSource[K, V], fn func(*Graph, K, V) W) ViewInput[K, W] {
	return newOperator(src, func() transformer[K, V, K, W] {
		view := &mapProjection[K, V, W]{}
		var deps keyDependencies[K]
		value := func(g *Graph, k K, v V) W {
			return evaluateForKey(g, &deps, k, func() W { return fn(g, k, v) })
		}
		return transformer[K, V, K, W]{
			clearKeys: deps.clear,
			build: func(g *Graph, _ viewReader[K, V], out *opStore[K, W]) {
				in := src.View(g)
				view.values = make(map[K]W, in.Len())
				in.Range(0, in.Len(), func(_ int, k K, v V) bool {
					view.values[k] = value(g, k, v)
					return true
				})
				view.in = in
				out.projection = view
			},
			apply: func(g *Graph, _ viewReader[K, V], out *opStore[K, W], edits []Change[K]) {
				in := src.View(g)
				mapped := cacheEditValues(len(edits), func(k K, v V) W { return value(g, k, v) })
				for _, edit := range edits {
					k := edit.Key
					switch edit.Kind {
					case Inserted:
						var val W
						if v, ok := in.Get(k); ok {
							val = mapped(k, v)
						}
						view.values[k] = val
					case Updated:
						if v, ok := in.Get(k); ok {
							view.values[k] = mapped(k, v)
						} else {
							continue
						}
					case Removed:
						if _, ok := in.Get(k); !ok {
							deps.forget(g, k)
						}
						delete(view.values, k)
					}
					out.record(edit)
				}
				view.in = in
			},
		}
	})
}
